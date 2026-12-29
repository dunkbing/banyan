// Package searchindex holds what every searchable kind shares: the full-text indexes of migration
// 20261202205014, the SQL that matches and ranks in them (FTS5, the workspace ANDed into
// the match), the ranked results a source
// returns, and the filters of ⌘K. Each domain's store keeps its own search and access rules; the
// search package asks them all and merges the results by tier.
//
// A search takes the newest CAP matches of its workspace that the caller may see, ranks those with
// BM25, and keeps the best few: ranking every match of a common word is what makes a
// search slow, so the cap bounds it. The server then scores the kept rows in tiers
// (searchtext.Rank) with their text.
package searchindex

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/searchtext"
)

// Index is one full-text index: its tables, text columns and rank weights.
type Index struct {
	// Source is its row in search_fill.
	Source string
	// Table is the name of the FTS5 table.
	Table string
	// Columns are the text columns, in table order after ws.
	Columns []string
	// BM25 are the bm25() weights: ws first (0), then each text column.
	BM25 string
}

var (
	Tasks = Index{Source: "tasks", Table: "search_tasks", Columns: []string{"title", "body"},
		BM25: "0.0, 10.0, 1.0"}
	TaskComments = Index{Source: "task_comments", Table: "search_task_comments", Columns: []string{"body"},
		BM25: "0.0, 1.0"}
	Pages = Index{Source: "pages", Table: "search_pages", Columns: []string{"title", "body", "props"},
		BM25: "0.0, 10.0, 1.0, 2.0"}
	PageComments = Index{Source: "page_comments", Table: "search_page_comments", Columns: []string{"body"},
		BM25: "0.0, 1.0"}
	Chat = Index{Source: "chat", Table: "search_chat", Columns: []string{"body"},
		BM25: "0.0, 1.0"}
	Mail = Index{Source: "mail", Table: "search_mail", Columns: []string{"subject", "people", "body"},
		BM25: "0.0, 10.0, 5.0, 1.0"}
)

// CAP is how many matches a source ranks at most: the newest this many matches of the workspace that the
// caller may see. More are counted as "more than".
const CAP = 1000

// Expression is the match expression of query for or false without words.
func (x Index) Expression(query searchtext.Query, mode searchtext.Mode) (string, bool) {
	return searchtext.FTS5(query, mode, x.Columns)
}

// PushMatch appends the condition that a row of this index (referred to by its table name) matches
// expression in workspaceID.
func (x Index) PushMatch(sql *db.SqlBuilder, workspaceID id.ID, expression string) {
	sql.Push(x.Table + " MATCH ").PushBind(searchtext.FTS5InWorkspace(workspaceID.String(), expression))
}

// PushRank appends the rank of the matched row: lower is better.
func (x Index) PushRank(sql *db.SqlBuilder) {
	sql.Push("bm25(" + x.Table + ", " + x.BM25 + ")")
}

// Filled says whether the background job has indexed every older item of source; until then a search reads
// the older index.
func Filled(ctx context.Context, q db.Querier, source string) (bool, error) {
	var done int64
	err := q.QueryRowContext(ctx, "SELECT done FROM search_fill WHERE source = $1", source).Scan(&done)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return done == 1, err
}

// PushWordsLike appends a name match for small lists (people, projects, channels) that have no full-text
// index: each word of query (any case) inside one of columns, every word (ModeAll) or any (ModeAny). It
// appends `1 = 0` for a query without words.
func PushWordsLike(sql *db.SqlBuilder, columns []string, query searchtext.Query, mode searchtext.Mode) {
	var parts []string
	for _, term := range query.Terms {
		parts = append(parts, term.Parts...)
	}
	if len(parts) == 0 || len(columns) == 0 {
		sql.Push("1 = 0")
		return
	}
	sql.Push("(")
	for index, part := range parts {
		if index > 0 {
			if mode == searchtext.ModeAll {
				sql.Push(" AND ")
			} else {
				sql.Push(" OR ")
			}
		}
		pattern := "%" + EscapeLike(part) + "%"
		sql.Push("(")
		for columnIndex, column := range columns {
			if columnIndex > 0 {
				sql.Push(" OR ")
			}
			sql.Push("lower(" + column + ") LIKE ").PushBind(pattern).Push(` ESCAPE '\'`)
		}
		sql.Push(")")
	}
	sql.Push(")")
}

// EscapeLike escapes the LIKE wildcards of value for `ESCAPE '\'`.
func EscapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
