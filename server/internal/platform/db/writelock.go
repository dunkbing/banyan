package db

import (
	"context"
	"database/sql"
)

// SQLite has one writer for the whole file, so every write transaction is BEGIN IMMEDIATE (_txlock=immediate in
// the DSN). The names say what a transaction touches.

// ImmediateTransaction is a write transaction that may touch any row.
func (d *Database) ImmediateTransaction(ctx context.Context) (*sql.Tx, error) {
	return d.beginTx(ctx, nil)
}

// WorkspaceTransaction is a write transaction on the rows of one workspace.
func (d *Database) WorkspaceTransaction(ctx context.Context, _ string) (*sql.Tx, error) {
	return d.beginTx(ctx, nil)
}

// JobsTransaction is a write transaction of the job store.
func (d *Database) JobsTransaction(ctx context.Context) (*sql.Tx, error) {
	return d.beginTx(ctx, nil)
}
