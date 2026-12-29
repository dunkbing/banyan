// Package testdb gives tests a fresh, migrated database.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"banyan/server/internal/platform/db"
)

// EachBackend runs test on a fresh database, as the subtest "sqlite".
func EachBackend(t *testing.T, test func(t *testing.T, database *db.Database)) {
	t.Run("sqlite", func(t *testing.T) { test(t, Sqlite(t)) })
}

var (
	templateOnce  sync.Once
	templateBytes []byte
	templateErr   error
)

// Sqlite is a migrated SQLite database in t.TempDir(), copied from one migrated template per test process.
func Sqlite(t *testing.T) *db.Database {
	t.Helper()
	templateOnce.Do(func() { templateBytes, templateErr = migratedSqlite() })
	if templateErr != nil {
		t.Fatal(templateErr)
	}
	path := filepath.Join(t.TempDir(), "banyan.sqlite")
	if err := os.WriteFile(path, templateBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	database, err := db.Open(context.Background(), db.NewConfig(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func migratedSqlite() ([]byte, error) {
	dir, err := os.MkdirTemp("", "banyan-testdb")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "banyan.sqlite")
	database, err := db.Open(context.Background(), db.NewConfig(path))
	if err != nil {
		return nil, err
	}
	if err := migrate(database); err != nil {
		database.Close()
		return nil, err
	}
	if _, err := database.Pool().Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		database.Close()
		return nil, err
	}
	database.Close()
	return os.ReadFile(path)
}

func migrate(database *db.Database) error {
	runner, err := db.Embedded("test")
	if err != nil {
		return err
	}
	return runner.Run(context.Background(), database)
}
