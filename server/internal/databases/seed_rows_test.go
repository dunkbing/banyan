package databases

import (
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// benchSeedRows inserts n live rows with values (property id → value JSON), 100 rows per statement.
func benchSeedRows(t *testing.T, f *fixture, database id.ID, n int, values func(int) map[string]string) []id.ID {
	ids := make([]id.ID, n)
	now := timestamp.Now()
	for start := 0; start < n; start += 100 {
		end := min(start+100, n)
		var pages, vals strings.Builder
		var pageArgs, valArgs []any
		pages.WriteString("INSERT INTO pages (id, workspace_id, parent_id, teamspace_id, title, content_json, " +
			"content_text, position, creator_id, updated_by, version, created_at, updated_at, kind, property_text) VALUES ")
		vals.WriteString("INSERT INTO page_property_values (page_id, property_id, workspace_id, value_json, updated_by, updated_at) VALUES ")
		for i := start; i < end; i++ {
			ids[i] = id.New()
			if i > start {
				pages.WriteString(", ")
			}
			p := len(pageArgs)
			fmt.Fprintf(&pages, "($%d, $%d, $%d, $%d, $%d, '[]', '', $%d, $%d, $%d, 0, $%d, $%d, 'page', '')",
				p+1, p+2, p+3, p+4, p+5, p+6, p+7, p+8, p+9, p+10)
			pageArgs = append(pageArgs, ids[i], f.workspace, database, f.teamspace, fmt.Sprintf("Row %d", i), i,
				f.owner, f.owner, now, now)
			keys := make([]string, 0)
			row := values(i)
			for k := range row {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if len(valArgs) > 0 {
					vals.WriteString(", ")
				}
				v := len(valArgs)
				fmt.Fprintf(&vals, "($%d, $%d, $%d, $%d, $%d, $%d)", v+1, v+2, v+3, v+4, v+5, v+6)
				valArgs = append(valArgs, ids[i], k, f.workspace, row[k], f.owner, now)
			}
		}
		f.exec(t, pages.String(), pageArgs...)
		f.exec(t, vals.String(), valArgs...)
	}
	return ids
}
