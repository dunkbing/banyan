// Package db opens Banyan's SQLite database: the pragmas, pool size, ownership lock, write transactions and
// migration catalog.
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"modernc.org/sqlite"

	"banyan/server/internal/platform/config"
)

// ErrOwned is the error of an open while another Banyan process owns the database.
var ErrOwned = errors.New("database is already owned by another Banyan process")

type Config struct {
	Path           string
	MaxConnections int
	BusyTimeout    time.Duration
}

func NewConfig(path string) Config {
	return Config{Path: path, MaxConnections: 5, BusyTimeout: 5 * time.Second}
}

// ForData is the database of config.DataConfig.
func ForData(data config.DataConfig) Config {
	c := NewConfig(data.Database)
	if data.MaxConnections != nil {
		c.MaxConnections = int(*data.MaxConnections)
	}
	return c
}

// Database is an open database with its pool.
type Database struct {
	pool *sql.DB
	path string
	// The <database>.lock file, held with flock.
	lockFile *os.File
}

// Open opens the SQLite database at c.Path.
func Open(ctx context.Context, c Config) (*Database, error) {
	if parent := filepath.Dir(c.Path); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return nil, fmt.Errorf("failed to create database directory %s: %w", parent, unwrapPathError(err))
		}
	}
	return openSqlite(ctx, c)
}

func openSqlite(ctx context.Context, c Config) (*Database, error) {
	lockFile, err := LockDatabaseOwnership(c.Path)
	if err != nil {
		return nil, err
	}
	openError := func(err error) error {
		lockFile.Close()
		return fmt.Errorf("failed to open SQLite database %s: %w", c.Path, sqliteOpenError(err))
	}
	absolute, err := canonicalize(c.Path)
	if err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("failed to open database ownership lock %s: %w", c.Path, unwrapPathError(err))
	}
	// _txlock=immediate: a write transaction (BeginTx without ReadOnly) starts with BEGIN IMMEDIATE, and
	// Transaction asks for ReadOnly to get a plain deferred BEGIN. See Database.Transaction.
	dsn := fmt.Sprintf("file:%s?mode=rwc&_pragma=foreign_keys(1)&_pragma=busy_timeout(%d)&_txlock=immediate",
		percentEncodePath(absolute), c.BusyTimeout.Milliseconds())
	connector, err := newSqliteConnector(dsn)
	if err != nil {
		return nil, openError(err)
	}
	pool := sql.OpenDB(connector)
	configurePool(pool, c.MaxConnections)
	// WAL is a persistent mode of the file: set it once, on the first connection.
	if _, err := pool.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		pool.Close()
		return nil, openError(err)
	}
	return &Database{pool: pool, path: c.Path, lockFile: lockFile}, nil
}

// configurePool sets the pool limits: max connections, idle timeout 10 min, max lifetime 30 min.
func configurePool(pool *sql.DB, max int) {
	pool.SetMaxOpenConns(max)
	pool.SetMaxIdleConns(max)
	pool.SetConnMaxIdleTime(10 * time.Minute)
	pool.SetConnMaxLifetime(30 * time.Minute)
}

// LockDatabaseOwnership takes the lock that makes this process the only owner of the database at path, creating
// an empty database file if none exists. The lock is a separate <database>.lock file next to the resolved
// database path, held with flock, which older servers (Banyan 0.5.1) also take, so they are excluded too. Symlink
// aliases resolve to the same lock file; hard links are refused, because SQLite does not support them.
func LockDatabaseOwnership(path string) (*os.File, error) {
	openError := func(err error) error {
		return fmt.Errorf("failed to open database ownership lock %s: %w", path, unwrapPathError(err))
	}
	// An existing file is not opened: closing a file descriptor drops this process's fcntl locks on that file,
	// including the locks of SQLite connections that are open on it.
	databasePath, err := canonicalize(path)
	if errors.Is(err, os.ErrNotExist) {
		file, createErr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
		if createErr != nil {
			return nil, openError(createErr)
		}
		file.Close()
		databasePath, err = canonicalize(path)
	}
	if err != nil {
		return nil, openError(err)
	}
	info, err := os.Stat(databasePath)
	if err != nil {
		return nil, openError(err)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Nlink > 1 {
		return nil, fmt.Errorf("database file has more than one hard link, which SQLite does not support: %s", path)
	}
	lockPath := databasePath + ".lock"
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open database ownership lock %s: %w", lockPath, unwrapPathError(err))
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("%w: %s", ErrOwned, path)
	}
	return lockFile, nil
}

func canonicalize(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

func unwrapPathError(err error) error {
	var pathError *os.PathError
	if errors.As(err, &pathError) {
		return pathError.Err
	}
	return err
}

// percentEncodePath encodes a path for a file: URI; SQLite decodes it again (spaces, ?, #, % and non-ASCII
// characters survive).
func percentEncodePath(path string) string {
	var b strings.Builder
	for _, c := range []byte(path) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("/-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// Pool is the connection pool; queries use $1, $2, … placeholders, which SQLite gets as ? (see positionalSQL).
func (d *Database) Pool() *sql.DB { return d.pool }

// Path is the database path; files such as app.key live next to it.
func (d *Database) Path() string { return d.path }

// Close closes the pool and releases the ownership lock.
func (d *Database) Close() error {
	err := d.pool.Close()
	if d.lockFile != nil {
		d.lockFile.Close()
	}
	return err
}

// Transaction begins a plain transaction (BEGIN, deferred on SQLite). On SQLite the pool turns a BeginTx into
// BEGIN IMMEDIATE (_txlock=immediate); only a ReadOnly one starts with a plain BEGIN, and modernc's ReadOnly does
// nothing else, so the transaction can still write. A test guards this.
func (d *Database) Transaction(ctx context.Context) (*sql.Tx, error) {
	return d.beginTx(ctx, &sql.TxOptions{ReadOnly: true})

}

// PoolTimeout is how long an operation waits for a free connection of the pool.
const PoolTimeout = 30 * time.Second

// poolTimeout is PoolTimeout; tests shorten it.
var poolTimeout = PoolTimeout

// ErrPoolTimeout is a wait for a free connection that took longer than PoolTimeout.
var ErrPoolTimeout = errors.New("pool timed out while waiting for an open connection")

// Conn takes a connection of the pool, waiting at most PoolTimeout for a free one; close it to give it back.
// database/sql itself waits as long as ctx allows, so code that must not queue forever behind a busy pool
// (transactions, background loops) takes its connection here.
func (d *Database) Conn(ctx context.Context) (*sql.Conn, error) {
	wait, cancel := context.WithTimeout(ctx, poolTimeout)
	defer cancel()
	conn, err := d.pool.Conn(wait)
	if err != nil && ctx.Err() == nil && errors.Is(wait.Err(), context.DeadlineExceeded) {
		return nil, ErrPoolTimeout
	}
	return conn, err
}

// beginTx begins a transaction on a connection from Conn. The *sql.Conn is closed at once: database/sql makes
// that Close wait until the transaction ends, and then the connection goes back to the pool.
func (d *Database) beginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	for attempt := 0; ; attempt++ {
		conn, err := d.Conn(ctx)
		if err != nil {
			return nil, err
		}
		tx, err := conn.BeginTx(ctx, opts)
		if err != nil {
			conn.Close()
			// database/sql's own BeginTx tries two more connections when one turns out to be broken.
			if errors.Is(err, driver.ErrBadConn) && attempt < 2 {
				continue
			}
			return nil, err
		}
		go conn.Close()
		return tx, nil
	}
}

// IsTransientLockError reports whether err only means that the database is busy: SQLite's SQLITE_BUSY /
// SQLITE_LOCKED after the busy timeout, or a wait for a pool connection longer than PoolTimeout. The same
// statement can succeed later, so a background loop retries it on its next round.
func IsTransientLockError(err error) bool {
	if errors.Is(err, ErrPoolTimeout) {
		return true
	}
	var sqliteError *sqlite.Error
	if errors.As(err, &sqliteError) {
		code := sqliteError.Code() & 0xff
		return code == 5 || code == 6
	}
	return false
}

var sqliteCodeSuffix = regexp.MustCompile(`^(.*) \((\d+)\)$`)

// sqliteOpenError words a SQLite error as "error returned from database: (code: 26) file is not a
// database" (modernc writes "file is not a database (26)").
func sqliteOpenError(err error) error {
	match := sqliteCodeSuffix.FindStringSubmatch(err.Error())
	if match == nil {
		return err
	}
	message := strings.TrimSuffix(match[1], ": out of memory")
	return fmt.Errorf("error returned from database: (code: %s) %s", match[2], message)
}
