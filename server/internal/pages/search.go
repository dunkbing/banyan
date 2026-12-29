package pages

import (
	"context"
	"strings"
	"unicode/utf16"

	"banyan/server/internal/access"
	"banyan/server/internal/databases"
	"banyan/server/internal/platform/fts"
	"banyan/server/internal/platform/id"
)

// searchLegacy is the search of `page_search` (FTS5; migrations 0027 and 0090),
// until the unified index is filled (see search_ranked.go): every word must match (the last one as a prefix);
// case and diacritics are ignored. Ranked by BM25 with title matches weighted 10x and property values 2x body
// matches.
func (s *Store) searchLegacy(ctx context.Context, workspaceID, actorID id.ID, query string) (Search, error) {
	if _, err := access.Require(ctx, s.db.Pool(), workspaceID, actorID); err != nil {
		return Search{}, err
	}
	expression, ok := fts.Query(query, "")

	if !ok {
		return Search{Items: []SearchResult{}}, nil
	}
	var sqlText string
	sqlText = "SELECT pages.id AS id, pages.parent_id AS parent_id, pages.teamspace_id AS teamspace_id, " +
		"pages.title AS title, pages.icon AS icon, " +
		"highlight(page_search, 0, char(2), char(3)) AS marked_title, " +
		"snippet(page_search, 1, char(2), char(3), '…', $1) AS marked_snippet, " +
		"'' AS body, " +
		"highlight(page_search, 2, char(2), char(3)) AS marked_props, " +
		"parent.title AS database_title " +
		"FROM page_search " +
		"JOIN page_search_rows ON page_search_rows.id = page_search.rowid " +
		"JOIN pages ON pages.id = page_search_rows.page_id " +
		"LEFT JOIN pages AS parent ON parent.id = pages.parent_id AND parent.kind = 'database' " +
		"WHERE page_search MATCH $2 AND pages.workspace_id = $3 AND pages.deleted_at IS NULL " +
		"AND " + Visible(4) + " AND " + NotTemplate + " " +
		"ORDER BY bm25(page_search, 10.0, 1.0, 2.0), pages.updated_at DESC, pages.id DESC LIMIT $5"

	rows, err := s.db.Pool().QueryContext(ctx, sqlText, int64(snippetTokens), expression, workspaceID, actorID,
		int64(searchLimit))
	if err != nil {
		return Search{}, err
	}
	type hit struct {
		id                               id.ID
		parentID, teamspaceID            *id.ID
		title                            string
		icon, databaseTitle              *string
		markedTitle, markedSnippet, body string
		markedProps                      *string
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.id, &h.parentID, &h.teamspaceID, &h.title, &h.icon, &h.markedTitle, &h.markedSnippet,
			&h.body, &h.markedProps, &h.databaseTitle); err != nil {
			rows.Close()
			return Search{}, err
		}
		hits = append(hits, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Search{}, err
	}
	// A row found by a value and not by its body shows that value, named by its property.
	var propertyHits []id.ID
	for _, h := range hits {
		props := ""
		if h.markedProps != nil {
			props = *h.markedProps
		}
		if !strings.ContainsRune(h.markedSnippet, markOpen) && strings.ContainsRune(props, markOpen) {
			propertyHits = append(propertyHits, h.id)
		}
	}
	propertyLines, err := databases.RowSearchLines(ctx, s.db, workspaceID, actorID, propertyHits)
	if err != nil {
		return Search{}, ErrCorrupt
	}
	items := make([]SearchResult, 0, len(hits))
	for _, h := range hits {
		markedTitle, titleHighlights := SplitMarks(h.markedTitle)
		markedSnippet := h.markedSnippet

		snippet, snippetHighlights := SplitMarks(markedSnippet)
		if lines, ok := propertyLines[h.id]; ok {
			props := ""
			if h.markedProps != nil {
				props = *h.markedProps
			}
			if value, ranges, ok := propertySnippet(props, lines); ok {
				snippet, snippetHighlights = value, ranges
			}
		}
		// The index copy drops the marker characters; its ranges only fit an equal title.
		if markedTitle != h.title {
			titleHighlights = []TextRange{}
		}
		items = append(items, SearchResult{ID: h.id, ParentID: h.parentID, TeamspaceID: h.teamspaceID,
			Private: h.teamspaceID == nil, Title: h.title, Icon: h.icon, Snippet: snippet,
			SnippetHighlights: snippetHighlights, TitleHighlights: titleHighlights, DatabaseTitle: h.databaseTitle})
	}
	return Search{Items: items}, nil
}

// propertySnippet is the first property value with a match in a row's marked props index text, as
// "Name: value" with the matched words' ranges.
func propertySnippet(markedProps string, lines []databases.SearchLine) (string, []TextRange, bool) {
	marked := ""
	found := false
	for _, line := range rustLines(markedProps) {
		if strings.ContainsRune(line, markOpen) {
			marked, found = line, true
			break
		}
	}
	if !found {
		return "", nil, false
	}
	value, ranges := SplitMarks(marked)
	for _, line := range lines {
		if line.Text != value {
			continue
		}
		prefix := line.Name + ": "
		shift := uint32(len(utf16.Encode([]rune(prefix))))
		shifted := make([]TextRange, len(ranges))
		for i, r := range ranges {
			shifted[i] = TextRange{Start: r.Start + shift, End: r.End + shift}
		}
		return prefix + value, shifted, true
	}
	return "", nil, false
}

// rustLines splits at \n, a trailing \r of a line dropped, no empty last line.
func rustLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// SplitMarks removes the highlight markers from FTS output and returns the plain text with the marked spans as
// UTF-16 ranges (split_marks).
func SplitMarks(marked string) (string, []TextRange) {
	var text strings.Builder
	ranges := []TextRange{}
	offset := uint32(0)
	var open *uint32
	for _, c := range marked {
		switch c {
		case markOpen:
			start := offset
			open = &start
		case markClose:
			if open != nil && offset > *open {
				ranges = append(ranges, TextRange{Start: *open, End: offset})
			}
			open = nil
		default:
			text.WriteRune(c)
			if c >= 0x10000 {
				offset += 2
			} else {
				offset++
			}
		}
	}
	return text.String(), ranges
}
