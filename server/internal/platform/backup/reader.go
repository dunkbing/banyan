package backup

// Reads rows out of a verified snapshot without restoring it: an SQLite database.sqlite
// opened read-only. Columns are picked by name and every value comes
// back as text, so callers do not depend on the column order or the types of the snapshot's schema version. Rows
// stream through a filter; only the kept rows are held. An encrypted snapshot is read with its data key
// (Service.SnapshotReader): the SQLite file is decrypted into a temporary directory that goes with the reader,
// and COPY files and attachments are decrypted as they are read.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"banyan/server/internal/platform/files"
)

// SnapshotRow is one row of a snapshot table: the selected columns, by name.
type SnapshotRow struct {
	columns []string
	values  []*string
}

// Get is the text of column; false for SQL NULL or a column that was not selected.
func (r SnapshotRow) Get(column string) (string, bool) {
	for i, name := range r.columns {
		if name == column && r.values[i] != nil {
			return *r.values[i], true
		}
	}
	return "", false
}

type SnapshotReader struct {
	// sqlite is the SQLite file.
	sqlite string
	// The snapshot directory, for its attachments/.
	root string
	key  *dataKey
	// The directory of the decrypted SQLite file of an encrypted snapshot; removed by Close.
	decrypted string
}

// SnapshotReader is a reader of the verified snapshot, encrypted or not. Close it when done.
func (s *Service) SnapshotReader(snapshot BackupSnapshot) (*SnapshotReader, error) {
	key, err := s.dataKey(snapshot.Manifest)
	if err != nil {
		return nil, err
	}
	reader := &SnapshotReader{root: snapshot.Path, key: key}
	reader.sqlite = filepath.Join(snapshot.Path, databaseFile)
	if key != nil {
		scratch := filepath.Join(s.backupRoot, ".reading")
		if err := mkdirAll(scratch); err != nil {
			return nil, err
		}
		if reader.decrypted, err = os.MkdirTemp(scratch, ""); err != nil {
			return nil, ioError(scratch, err)
		}
		reader.sqlite = filepath.Join(reader.decrypted, databaseFile)
		if err := decryptFile(filepath.Join(snapshot.Path, databaseFile), reader.sqlite, *key, databaseFile); err != nil {
			reader.Close()
			return nil, err
		}
	}
	if !isFile(reader.sqlite) {
		reader.Close()
		return nil, invalidSnapshot("the snapshot has no SQLite database")
	}
	return reader, nil
}

// Close removes the decrypted SQLite file of an encrypted snapshot.
func (r *SnapshotReader) Close() {
	if r.decrypted != "" {
		_ = os.RemoveAll(r.decrypted)
		r.decrypted = ""
	}
}

// Attachment is the bytes of the snapshot's blob storageKey (decrypted); false when the snapshot does not have
// it.
func (r *SnapshotReader) Attachment(storageKey string) ([]byte, bool, error) {
	path, err := files.NewLocalBlobStore(filepath.Join(r.root, "attachments")).Path(storageKey)
	if err != nil {
		return nil, false, nil
	}
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, ioError(path, err)
	}
	if r.key == nil {
		return contents, true, nil
	}
	relative, err := filepath.Rel(r.root, path)
	if err != nil || strings.HasPrefix(relative, "..") {
		return nil, false, invalidSnapshot("attachment path")
	}
	plain, err := r.key.openBytes(filepath.ToSlash(relative), contents)
	return plain, err == nil, err
}

// openSqlite is a read-only connection that never writes to the file (no journal, no WAL recovery).
func (r *SnapshotReader) openSqlite() (*sql.DB, error) {
	database, err := sql.Open("sqlite", "file:"+percentEncodePath(r.sqlite)+"?mode=ro&immutable=1")
	if err != nil {
		return nil, snapshotReadError(err)
	}
	database.SetMaxOpenConns(1)
	return database, nil
}

// Columns is the columns of table; nil when the snapshot has no such table.
func (r *SnapshotReader) Columns(ctx context.Context, table string) ([]string, error) {
	database, err := r.openSqlite()
	if err != nil {
		return nil, err
	}
	defer database.Close()
	rows, err := database.QueryContext(ctx, "SELECT name FROM pragma_table_info($1) ORDER BY cid", table)
	if err != nil {
		return nil, snapshotReadError(err)
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, snapshotReadError(err)
		}
		columns = append(columns, name)
	}
	if err := rows.Err(); err != nil {
		return nil, snapshotReadError(err)
	}
	return columns, nil
}

// Rows is the rows of table that keep accepts, with columns selected by name. A table or column the snapshot
// does not have is an invalid snapshot; check optional columns with Columns first.
func (r *SnapshotReader) Rows(ctx context.Context, table string, columns []string, keep func(SnapshotRow) bool) ([]SnapshotRow, error) {
	available, err := r.Columns(ctx, table)
	if err != nil {
		return nil, err
	}
	if available == nil {
		return nil, invalidSnapshot("the snapshot has no table %s", table)
	}
	indexes := make([]int, len(columns))
	for i, column := range columns {
		indexes[i] = -1
		for j, name := range available {
			if name == column {
				indexes[i] = j
				break
			}
		}
		if indexes[i] < 0 {
			return nil, invalidSnapshot("table %s of the snapshot has no column %s", table, column)
		}
	}
	names := append([]string(nil), columns...)
	var kept []SnapshotRow
	database, err := r.openSqlite()
	if err != nil {
		return nil, err
	}
	defer database.Close()
	selected := make([]string, len(columns))
	for i, column := range columns {
		selected[i] = fmt.Sprintf("CAST(%s AS TEXT)", quote(column))
	}
	rows, err := database.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %s", strings.Join(selected, ", "), quote(table)))
	if err != nil {
		return nil, snapshotReadError(err)
	}
	defer rows.Close()
	for rows.Next() {
		scanned := make([]sql.NullString, len(columns))
		pointers := make([]any, len(columns))
		for i := range scanned {
			pointers[i] = &scanned[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, snapshotReadError(err)
		}
		row := SnapshotRow{columns: names, values: make([]*string, len(columns))}
		for i, value := range scanned {
			if value.Valid {
				text := value.String
				row.values[i] = &text
			}
		}
		if keep(row) {
			kept = append(kept, row)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, snapshotReadError(err)
	}
	return kept, nil
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
