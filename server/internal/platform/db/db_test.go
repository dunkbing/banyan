package db

import (
	"context"
	"testing"
	"time"
)

// Transaction relies on modernc's _txlock=immediate skipping IMMEDIATE for a ReadOnly BeginTx: a plain
// transaction must not take the write lock, and must still write.
func TestSqliteWriteTransactionsTakeTheWriteLockAndPlainOnesDoNot(t *testing.T) {
	ctx := context.Background()
	database := openTestSqlite(t)
	if _, err := database.Pool().Exec("CREATE TABLE t (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	writer, err := database.ImmediateTransaction(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := database.Transaction(ctx)
	if err != nil {
		t.Fatalf("a plain transaction waits for the writer: %v", err)
	}
	var count int
	if err := plain.QueryRow("SELECT COUNT(*) FROM t").Scan(&count); err != nil {
		t.Fatal(err)
	}
	plain.Rollback()

	shortCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if second, err := database.WorkspaceTransaction(shortCtx, "018f4e4a-0000-7000-8000-000000000001"); err == nil {
		second.Rollback()
		t.Fatal("a second write transaction began while the first held the write lock")
	}
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}

	plain, err = database.Transaction(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Exec("INSERT INTO t (id) VALUES ($1)", 1); err != nil {
		t.Fatalf("a plain transaction cannot write: %v", err)
	}
	if err := plain.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestSqlBuilderNumbersPlaceholdersInOrder(t *testing.T) {
	query := NewSqlBuilder("SELECT id FROM tasks WHERE workspace_id = ")
	query.PushBind("workspace").Push(" AND id IN (")
	ids := query.Separated(", ")
	ids.PushUnseparated("")
	for _, id := range []string{"a", "b", "c"} {
		ids.PushBind(id)
	}
	query.Push(") LIMIT ").PushBind(int64(10))
	if got, want := query.SQL(), "SELECT id FROM tasks WHERE workspace_id = $1 AND id IN ($2, $3, $4) LIMIT $5"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(query.Args()) != 5 {
		t.Fatal(query.Args())
	}

	// SQLite binds $n by number, also when a number repeats or comes out of order.
	database := openTestSqlite(t)
	var answer int64
	var label string
	var flag Flag
	if err := database.Pool().QueryRow("SELECT $2 - $1, $3, $1 = $1", int64(2), int64(44), "text").
		Scan(&answer, &label, &flag); err != nil || answer != 42 || label != "text" || !flag {
		t.Fatalf("%d %q %v %v", answer, label, flag, err)
	}
}
