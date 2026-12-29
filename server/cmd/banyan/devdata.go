package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"banyan/server/internal/audit"
	"banyan/server/internal/platform/backup"
	"banyan/server/internal/platform/config"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/files"
	"banyan/server/internal/platform/imagecompression"
	"banyan/server/internal/platform/objectstorage"
	"banyan/server/internal/platform/timestamp"
)

// The operations commands: config check/show, attachments compress/forget-bucket,
// db-reset, seed, db, and migrate run --reset/--seed.

// runDataCommand runs path and prints the output on stdout, a failure with its recovery hint on
// stderr and exit code 1.
func runDataCommand(path string, c *cli) int {
	ctx := context.Background()
	output, err := dataCommand(ctx, path, c)
	if err != nil {
		fmt.Fprintln(os.Stderr, failureMessage(err.Error()))
		return 1
	}
	if output != "" {
		fmt.Println(output)
	}
	return 0
}

func dataCommand(ctx context.Context, path string, c *cli) (string, error) {
	cfg, err := effectiveConfig(c)
	if err != nil {
		return "", err
	}
	switch path {
	case "config check":
		lines := []string{"configuration is valid"}
		for _, warning := range cfg.Warnings() {
			lines = append(lines, "warning: "+warning)
		}
		return strings.Join(lines, "\n"), nil
	case "config show":
		return redactedConfig(cfg), nil
	case "attachments compress", "attachments forget-bucket":
		return attachments(ctx, cfg, path, c.flags)
	case "db-reset":
		if !c.flags["--yes"] {
			return "", errors.New("db-reset requires --yes because it destroys all current data")
		}
		if err := requireDevelopment(cfg); err != nil {
			return "", err
		}
		if err := resetData(ctx, cfg); err != nil {
			return "", err
		}
		database, err := openDatabase(ctx, cfg.Data)
		if err != nil {
			return "", err
		}
		defer database.Close()
		if err := migrateImplicitly(ctx, cfg, database); err != nil {
			return "", err
		}
		return "database reset complete", nil
	case "seed":
		if err := requireDevelopment(cfg); err != nil {
			return "", err
		}
		database, err := openDatabase(ctx, cfg.Data)
		if err != nil {
			return "", err
		}
		defer database.Close()
		if err := migrateImplicitly(ctx, cfg, database); err != nil {
			return "", err
		}
		return installSeedData(ctx, database, cfg)
	case "db":
		return "", databaseShell(cfg.Data)
	case "migrate run":
		return migrateRun(ctx, c, cfg)
	}
	return "", fmt.Errorf("unknown command %s", path)
}

// migrateRun is `migrate run` with --reset or --seed.
func migrateRun(ctx context.Context, c *cli, cfg config.Config) (string, error) {
	reset, seed := c.flags["--reset"], c.flags["--seed"]
	if err := requireDevelopment(cfg); err != nil {
		return "", err
	}
	if reset && !c.flags["--yes"] {
		return "", errors.New("migrate run --reset requires --yes because it destroys all current data")
	}
	if reset {
		if err := resetData(ctx, cfg); err != nil {
			return "", err
		}
	}
	output, err := migrate(ctx, c, false)
	if err != nil || !seed {
		return output, err
	}
	database, err := openDatabase(ctx, cfg.Data)
	if err != nil {
		return "", err
	}
	defer database.Close()
	installed, err := installSeedData(ctx, database, cfg)
	if err != nil {
		return "", err
	}
	return output + "\n" + installed, nil
}

func requireDevelopment(cfg config.Config) error {
	if cfg.Environment != config.EnvironmentDevelopment {
		return errors.New("this destructive data command is available only in development mode")
	}
	return nil
}

func migrateImplicitly(ctx context.Context, cfg config.Config, database *db.Database) error {
	runner, err := db.Embedded(version)
	if err != nil {
		return err
	}
	_, err = db.RunGuarded(ctx, database, runner.WithPreMigrationBackup(backup.PreMigrationBackup(cfg, version)))
	return err
}

func attachments(ctx context.Context, cfg config.Config, path string, flags map[string]bool) (string, error) {
	if path == "attachments forget-bucket" && !flags["--yes"] {
		return "", errors.New("forget-bucket requires --yes: attachment files still in the bucket are not used again")
	}
	database, err := openDatabase(ctx, cfg.Data)
	if errors.Is(err, db.ErrOwned) {
		return "", errors.New("Banyan is running: stop it first (to compress images while it runs, use Admin → " +
			"Storage → Compress images)")
	}
	if err != nil {
		return "", err
	}
	defer database.Close()
	if err := migrateImplicitly(ctx, cfg, database); err != nil {
		return "", err
	}
	if path == "attachments forget-bucket" {
		location, err := forgetFilesBucket(ctx, database, "cli", timestamp.Now())
		if err != nil {
			return "", err
		}
		if location == nil {
			return "no bucket of attachment files is recorded", nil
		}
		return fmt.Sprintf("forgot the %s: Banyan starts with another bucket, and does not read the files in this one again",
			location), nil
	}
	// Offline, only the local attachment directory is readable; blobs in S3 are skipped.
	uploads := files.NewUploadService(database, files.NewLocalBlobStore(cfg.Data.Attachments),
		files.NewAttachmentMutationCoordinator(), files.DefaultUploadLimits())
	dryRun := flags["--dry-run"]
	summary, err := imagecompression.CompressImages(ctx, database, uploads, dryRun, func(imagecompression.CompressSummary) {})
	if err != nil {
		return "", err
	}
	return summary.Report(dryRun), nil
}

// forgetFilesBucket is InstanceSettingsRepository::forget_files_bucket.
func forgetFilesBucket(ctx context.Context, database *db.Database, requestID string,
	now timestamp.Millis) (*objectstorage.BucketLocation, error) {
	var endpoint, bucket, prefix sql.NullString
	if err := database.Pool().QueryRowContext(ctx, "SELECT files_s3_endpoint, files_s3_bucket, files_s3_prefix FROM "+
		"instance_settings WHERE id = 1").Scan(&endpoint, &bucket, &prefix); err != nil {
		return nil, err
	}
	if !endpoint.Valid || !bucket.Valid {
		return nil, nil
	}
	location := objectstorage.BucketLocation{Endpoint: endpoint.String, Bucket: bucket.String, Prefix: prefix.String}
	tx, err := database.ImmediateTransaction(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE instance_settings SET files_s3_endpoint = NULL, files_s3_bucket = NULL, "+
		"files_s3_prefix = NULL WHERE id = 1"); err != nil {
		return nil, err
	}
	if err := audit.RecordGlobal(ctx, tx, audit.Entry{Action: "instance.files_bucket_forgotten", Outcome: audit.Success,
		ResourceType: "installation", RequestID: requestID, Now: now, Metadata: map[string]any{
			"endpoint": location.Endpoint, "bucket": location.Bucket, "prefix": location.Prefix}}); err != nil {
		return nil, err
	}
	return &location, tx.Commit()
}

// resetData is reset_data: empties the database file, and deletes the attachments.
func resetData(ctx context.Context, cfg config.Config) error {
	if err := validateResetPaths(cfg); err != nil {
		return err
	}
	if err := resetSQLiteFile(cfg.Data.Database); err != nil {
		return err
	}
	if err := os.RemoveAll(cfg.Data.Attachments); err != nil {
		return err
	}
	return nil
}

func resetSQLiteFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	lock, err := db.LockDatabaseOwnership(path)
	if errors.Is(err, db.ErrOwned) {
		return fmt.Errorf("database is owned by a serving Banyan process: %s", path)
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.Truncate(0); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// validateResetPaths refuses a reset that would delete the database, the backups or the working directory with
// the attachments.
func validateResetPaths(cfg config.Config) error {
	unsafe := fmt.Errorf("unsafe attachment path for reset: %s", cfg.Data.Attachments)
	database, err := canonicalizeFuturePath(cfg.Data.Database)
	if err != nil {
		return err
	}
	attachments, err := canonicalizeFuturePath(cfg.Data.Attachments)
	if err != nil {
		return err
	}
	backups, err := canonicalizeFuturePath(cfg.Data.Backups)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if cwd, err = filepath.EvalSymlinks(cwd); err != nil {
		return err
	}
	if attachments == "/" || within(cwd, attachments) || within(database, attachments) || attachments == backups ||
		within(attachments, backups) || within(backups, attachments) {
		return unsafe
	}
	return nil
}

// within is Path::starts_with: path is base or below it.
func within(path, base string) bool {
	return path == base || strings.HasPrefix(path, strings.TrimSuffix(base, "/")+"/")
}

// canonicalizeFuturePath resolves path like canonicalize_future_path: the existing part through its symlinks,
// the missing rest as written. A ".." above the root is unsafe.
func canonicalizeFuturePath(path string) (string, error) {
	unsafe := fmt.Errorf("unsafe attachment path for reset: %s", path)
	absolute := path
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		absolute = cwd + "/" + path
	}
	var parts []string
	for _, part := range strings.Split(absolute, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", unsafe
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	var missing []string
	for {
		existing := "/" + strings.Join(parts, "/")
		if _, err := os.Lstat(existing); err == nil {
			resolved, err := filepath.EvalSymlinks(existing)
			if err != nil {
				return "", err
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return resolved, nil
		}
		if len(parts) == 0 {
			return "", unsafe
		}
		missing = append(missing, parts[len(parts)-1])
		parts = parts[:len(parts)-1]
	}
}

// databaseShell replaces this process with sqlite3, so Ctrl+C reaches only the shell.
func databaseShell(data config.DataConfig) error {
	program, args, env := "sqlite3", []string{"sqlite3", data.Database}, os.Environ()

	failed := func(err error) error {
		return fmt.Errorf("could not start %s: %s. Is it installed?", program, err)
	}
	binary, err := exec.LookPath(program)
	if err != nil {
		return failed(errors.New("No such file or directory (os error 2)"))
	}
	err = syscall.Exec(binary, args, env)
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return failed(fmt.Errorf("%s (os error %d)", osErrorText(errno), int(errno)))
	}
	return failed(err)
}

// osErrorText is the error text for errno: the C strerror text with a capital first letter.
func osErrorText(errno syscall.Errno) string {
	text := errno.Error()
	if text == "" {
		return "errno " + strconv.Itoa(int(errno))
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

func redactedConfig(cfg config.Config) string {
	proxies := make([]string, len(cfg.HTTP.TrustedProxies))
	for i, proxy := range cfg.HTTP.TrustedProxies {
		proxies[i] = proxy.String()
	}
	lines := []string{
		"BANYAN_ENV=" + cfg.Environment.String(),
		"BANYAN_BIND=" + cfg.HTTP.Bind.String(),
		fmt.Sprintf("BANYAN_PORT=%d", cfg.HTTP.Port),
		"BANYAN_PUBLIC_ORIGIN=" + cfg.HTTP.PublicOrigin,
		"BANYAN_TRUSTED_PROXIES=" + strings.Join(proxies, ","),
		fmt.Sprintf("BANYAN_SHUTDOWN_DELAY_SECONDS=%d", cfg.HTTP.ShutdownDelaySeconds),
		"BANYAN_DATABASE_PATH=" + cfg.Data.Database,
	}

	r := cfg.RateLimits
	lines = append(lines,
		"BANYAN_ATTACHMENTS_PATH="+cfg.Data.Attachments,
		"BANYAN_BACKUPS_PATH="+cfg.Data.Backups,
		fmt.Sprintf("BANYAN_JOBS_CONCURRENCY=%d", cfg.Jobs.Concurrency),
		fmt.Sprintf("BANYAN_UPLOAD_MAX_FILE_BYTES=%d", cfg.Uploads.MaxFileBytes),
		fmt.Sprintf("BANYAN_UPLOAD_MAX_REQUEST_BYTES=%d", cfg.Uploads.MaxRequestBytes),
		fmt.Sprintf("BANYAN_RATE_LIMIT_AUTHENTICATION_PER_MINUTE=%d", r.AuthenticationPerMinute),
		fmt.Sprintf("BANYAN_RATE_LIMIT_RECOVERY_PER_MINUTE=%d", r.RecoveryPerMinute),
		fmt.Sprintf("BANYAN_RATE_LIMIT_INVITATION_PER_MINUTE=%d", r.InvitationPerMinute),
		fmt.Sprintf("BANYAN_RATE_LIMIT_UPLOAD_PER_MINUTE=%d", r.UploadPerMinute),
		fmt.Sprintf("BANYAN_RATE_LIMIT_GENERAL_PER_MINUTE=%d", r.GeneralPerMinute),
		fmt.Sprintf("BANYAN_RATE_LIMIT_WORKSPACE_MULTIPLIER=%d", r.WorkspaceMultiplier),
		fmt.Sprintf("BANYAN_RATE_LIMIT_ACCOUNT_EMAIL_COOLDOWN_SECONDS=%d", r.AccountEmailCooldownSeconds),
		fmt.Sprintf("BANYAN_RATE_LIMIT_ACCOUNT_EMAILS_PER_DAY=%d", r.AccountEmailsPerDay),
		fmt.Sprintf("BANYAN_RATE_LIMIT_INVITATION_EMAILS_PER_WORKSPACE_PER_DAY=%d", r.InvitationEmailsPerWorkspacePerDay),
		fmt.Sprintf("BANYAN_RATE_LIMIT_INVITATION_EMAILS_PER_INVITER_PER_DAY=%d", r.InvitationEmailsPerInviterPerDay),
	)
	if cfg.Metrics.Listen.IsValid() {
		lines = append(lines, "BANYAN_METRICS_LISTEN="+cfg.Metrics.Listen.String())
	} else {
		lines = append(lines, "# BANYAN_METRICS_LISTEN is not set: metrics are disabled")
	}
	lines = append(lines, redactedMailConfig(cfg.Mail)...)
	if cfg.AppKey != nil {
		lines = append(lines, "BANYAN_APP_KEY=[REDACTED]")
	}
	if b := cfg.Billing; b != nil {
		prices := make([]string, len(b.Plans))
		for i, plan := range b.Plans {
			prices[i] = plan.Key + ":" + plan.PriceID
		}
		lines = append(lines, "BANYAN_CLOUD=true", "BANYAN_STRIPE_SECRET_KEY=[REDACTED]",
			"BANYAN_STRIPE_WEBHOOK_SECRET=[REDACTED]", "BANYAN_STRIPE_PRICES="+strings.Join(prices, ","),
			fmt.Sprintf("BANYAN_TRIAL_DAYS=%d", b.Trial.Days), fmt.Sprintf("BANYAN_TRIAL_TASKS=%d", b.Trial.Tasks),
			fmt.Sprintf("BANYAN_TRIAL_PAGES=%d", b.Trial.Pages), fmt.Sprintf("BANYAN_TRIAL_MEMBERS=%d", b.Trial.Members))
	} else {
		lines = append(lines, "BANYAN_CLOUD=false")
	}
	if cfg.PushRelayURL != "" {
		lines = append(lines, "BANYAN_PUSH_RELAY_URL="+cfg.PushRelayURL)
	} else {
		lines = append(lines, "BANYAN_PUSH_RELAY_URL=off")
	}
	if cfg.FCM != nil {
		lines = append(lines, "BANYAN_FCM_SERVICE_ACCOUNT=[REDACTED]")
	} else {
		lines = append(lines, "# BANYAN_FCM_SERVICE_ACCOUNT is not set: no native Android pushes")
	}
	instance := cfg.Instance.RedactedLines()
	if len(instance) == 0 {
		lines = append(lines, "# No instance settings are set by variables: Admin saves them")
	}
	return strings.Join(append(lines, instance...), "\n")
}

func redactedMailConfig(mail config.MailConfig) []string {
	cidrs := func(list []netip.Prefix) string {
		texts := make([]string, len(list))
		for i, prefix := range list {
			texts[i] = prefix.String()
		}
		return strings.Join(texts, ",")
	}
	lines := []string{
		"BANYAN_MAIL_ENABLED=" + strconv.FormatBool(mail.Enabled),
		"BANYAN_MAIL_SMTP_BIND=" + mail.SMTPBind.String(),
		fmt.Sprintf("BANYAN_MAIL_SMTP_PORT=%d", mail.SMTPPort),
		"BANYAN_MAIL_MODE=" + mail.Mode.String(),
		"BANYAN_MAIL_RELAY_CIDRS=" + cidrs(mail.RelayCIDRs),
		"BANYAN_MAIL_PROXY_CIDRS=" + cidrs(mail.ProxyCIDRs),
		fmt.Sprintf("BANYAN_MAIL_MAX_MESSAGE_BYTES=%d", mail.MaxMessageBytes),
		"BANYAN_MAIL_ACME_DIRECTORY=" + mail.ACMEDirectory,
	}
	optional := func(key string, value *string) {
		if value != nil {
			lines = append(lines, key+"="+*value)
		}
	}
	text := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	optional("BANYAN_MAIL_HOSTNAME", text(mail.Hostname))
	optional("BANYAN_MAIL_RELAY_AUTHSERV_ID", mail.RelayAuthservID)
	optional("BANYAN_MAIL_TLS_CERT", mail.TLSCert)
	optional("BANYAN_MAIL_TLS_KEY", mail.TLSKey)
	if mail.DNSResolver.IsValid() {
		optional("BANYAN_MAIL_DNS_RESOLVER", text(mail.DNSResolver.String()))
	}
	optional("BANYAN_MAIL_CONTENT_ORIGIN", mail.ContentOrigin)
	optional("BANYAN_MAIL_ACME_ROOT_CA", text(mail.ACMERootCA))
	return lines
}
