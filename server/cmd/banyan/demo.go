package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"banyan/demo"
	"banyan/server/internal/agents"
	"banyan/server/internal/identity"
	"banyan/server/internal/platform/config"
	"banyan/server/internal/platform/timestamp"
)

// prepareDemo makes `banyan demo` work without any setting: development mode, a key of its own next to the database,
// and the sample company on the first run.
func prepareDemo(c *cli) error {
	if os.Getenv("BANYAN_ENV") == "" {
		if err := os.Setenv("BANYAN_ENV", "development"); err != nil {
			return err
		}
	}
	if os.Getenv("BANYAN_APP_KEY") == "" && os.Getenv("BANYAN_APP_KEY_FILE") == "" {
		database := config.Default().Data.Database
		if c.database != nil {
			database = *c.database
		}
		key, err := demoKey(filepath.Join(filepath.Dir(database), "app.key"))
		if err != nil {
			return err
		}
		if err := os.Setenv("BANYAN_APP_KEY", key); err != nil {
			return err
		}
	}
	if c.listen != nil && c.origin == nil {
		// the links to an answer's sources need the address people open
		origin := "http://" + *c.listen
		c.origin = &origin
	}
	cfg, err := effectiveConfig(c)
	if err != nil {
		return err
	}
	if err := requireDevelopment(cfg); err != nil {
		return err
	}
	ctx := context.Background()
	database, err := openDatabase(ctx, cfg.Data)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := migrateImplicitly(ctx, cfg, database); err != nil {
		return err
	}
	people := identity.NewStore(database)
	done, err := people.SetupComplete(ctx)
	if err != nil {
		return err
	}
	company, err := agents.ReadCompany(demo.Company())
	if err != nil {
		return err
	}
	if !done {
		owner := company.People[0]
		ownerID, workspaceID, _, err := completeSetup(ctx, people, owner.Email, owner.Name, company.Name, timestamp.Now())
		if err != nil {
			return err
		}
		if err := agents.ImportCompany(ctx, database, workspaceID, ownerID, company, demo.Company(),
			seedPasswordHash); err != nil {
			return fmt.Errorf("sample company: %w (delete %s to start again)", err, filepath.Dir(cfg.Data.Database))
		}
	}
	fmt.Println("Sample accounts, all with the password \"password\":")
	for _, p := range company.People {
		fmt.Printf("  %-26s %s\n", p.Email, p.Name)
	}
	return nil
}

// demoKey reads the key file, or writes a new random key to it.
func demoKey(path string) (string, error) {
	key, err := os.ReadFile(path)
	if err == nil {
		return string(key), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	text := base64.StdEncoding.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return text, os.WriteFile(path, []byte(text), 0o600)
}
