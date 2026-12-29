package maildns

import (
	"context"
	"errors"
	"testing"

	"banyan/server/internal/mailstore"
	"banyan/server/internal/platform/config"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/jobs"
	"banyan/server/internal/platform/timestamp"
	"banyan/server/internal/testdb"
)

// The job checks a domain, verifies it on its TXT record and activates its first DKIM key once published.
func TestDnsCheckJobVerifiesAndActivatesDkim(t *testing.T) {
	testdb.EachBackend(t, func(t *testing.T, database *db.Database) {
		ctx := context.Background()
		owner := testdb.User(t, database, "owner@example.com")
		workspace := testdb.Workspace(t, database, owner, "Acme")
		domainID := id.New()
		now := timestamp.Now()
		exec := func(query string, args ...any) {
			t.Helper()
			if _, err := database.Pool().ExecContext(ctx, query, args...); err != nil {
				t.Fatal(err)
			}
		}
		exec("INSERT INTO mail_domains (id, workspace_id, name, status, verify_token, created_at, updated_at) "+
			"VALUES ($1, $2, 'example.com', 'pending', 'tok', $3, $3)", domainID, workspace, now)
		exec("INSERT INTO mail_dkim_keys (id, domain_id, selector, public_key, private_sealed, status, "+
			"created_at, updated_at) VALUES ($1, $2, 'o2026', 'KEY', $3, 'pending', $4, $4)",
			id.New(), domainID, []byte{1}, now)

		dns := NewFakeDns()
		dns.SetNs("example.com", "ns1.example.net")
		dns.SetTxt("_banyan-verify.example.com", "banyan-verify=tok")
		dns.SetTxt("o2026._domainkey.example.com", "v=DKIM1; k=rsa; p=KEY")
		dns.SetMx("example.com", Mx{10, "MX.banyan.test."})
		store := mailstore.NewStore(database, nil, [32]byte{})
		checker := NewDnsChecker(store, dns, FixedHostname("mx.banyan.test"), config.MailModeDirect)

		if err := checker.Run(ctx, []byte(`{"domain_id":"`+domainID.String()+`"}`)); err != nil {
			t.Fatal(err)
		}
		var status, report, keyStatus string
		if err := database.Pool().QueryRowContext(ctx, "SELECT d.status, d.dns_report, k.status FROM mail_domains d "+
			"JOIN mail_dkim_keys k ON k.domain_id = d.id WHERE d.id = $1", domainID).
			Scan(&status, &report, &keyStatus); err != nil {
			t.Fatal(err)
		}
		wantReport := `{"verify":{"status":"ok"},"mx":{"status":"ok"},"dkim":{"status":"ok"},` +
			`"spf":{"status":"missing"},"dmarc":{"status":"missing"},"dmarc_policy":null,` +
			`"zone":"example.com","nameservers":["ns1.example.net"]}`
		if status != "verified" || keyStatus != "active" || report != wantReport {
			t.Fatalf("status %s, key %s, report %s", status, keyStatus, report)
		}

		// The sweep finds nothing due: the domain was just checked.
		if got, err := checker.CheckDue(ctx, now); err != nil || got != 0 {
			t.Fatalf("due %d %v", got, err)
		}
		if err := checker.Run(ctx, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
		for _, payload := range []string{`{"domain_id":7}`, `{"domain_id":"nope"}`} {
			var jobError *jobs.JobError
			if err := checker.Run(ctx, []byte(payload)); !errors.As(err, &jobError) || !jobError.Permanent ||
				jobError.Message != "invalid mail.dns_check payload" {
				t.Fatalf("%s: %v", payload, err)
			}
		}
	})
}
