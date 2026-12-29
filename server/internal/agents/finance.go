package agents

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"banyan/server/internal/platform/id"
)

// maxCells is how many numbers one answer gives when the question names a line of a report but no column.
const maxCells = 8

type foundCell struct {
	cell
	document id.ID
	title    string
	audience string
}

func (c foundCell) source() Source {
	return Source{Title: c.title, Place: c.sheet + "!" + c.ref, Audience: c.audience,
		Path: "/docs/files/" + c.document.String() + "?at=" + c.sheet + "!" + c.ref}
}

// reportNumbers answers with cells of a spreadsheet, copied as they are: no model writes a number. found is false
// when no line of a report is named in the question.
func (g *Gateway) reportNumbers(ctx context.Context, q question) (answer draft, found bool, err error) {
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT d.id, d.title, d.audience, c.sheet, c.ref, c.row_index, "+
		"c.column_index, c.row_label, c.column_label, c.value FROM agent_cells c "+
		"JOIN agent_documents d ON d.id = c.document_id WHERE d.workspace_id = $1 "+
		"ORDER BY d.updated_at DESC, d.id, c.sheet, c.row_index, c.column_index", q.agent.workspaceID)
	if err != nil {
		return draft{}, false, err
	}
	defer rows.Close()
	text := writtenQuarter.ReplaceAllString(phrase(q.text), " q$1 ")
	var best []foundCell
	longest := 0
	for rows.Next() {
		var c foundCell
		if err := rows.Scan(&c.document, &c.title, &c.audience, &c.sheet, &c.ref, &c.row, &c.column, &c.rowLabel,
			&c.columnName, &c.value); err != nil {
			return draft{}, false, err
		}
		label := phrase(c.rowLabel)
		if !slices.Contains(q.agent.Audiences, c.audience) || !strings.Contains(text, label) || len(label) < longest {
			continue
		}
		if len(label) > longest {
			longest, best = len(label), nil
		}
		best = append(best, c)
	}
	if err := rows.Err(); err != nil || len(best) == 0 {
		return draft{}, false, err
	}
	readable := slices.DeleteFunc(slices.Clone(best), func(c foundCell) bool { return !q.mayRead[c.audience] })
	if len(readable) == 0 {
		return draft{outcome: Refused, text: words.Refused}, true, nil
	}
	readable = namedColumns(text, readable)
	if len(readable) == 0 {
		return draft{outcome: NotFound, text: words.NotFound}, true, nil
	}
	answer.outcome = Answered
	lines := make([]string, 0, maxCells)
	for _, c := range readable[:min(len(readable), maxCells)] {
		lines = append(lines, fmt.Sprintf(words.Cell, c.rowLabel, c.columnName, grouped(c.value)))
		answer.sources = append(answer.sources, c.source())
	}
	answer.text = strings.Join(lines, "\n")
	return answer, true, nil
}

var year = regexp.MustCompile(` (20\d\d) `)

// namedColumns keeps the cells whose column the question names by the start of its label ("Q3" for "Q3 2026"); all of them when it names none. A question about another year than the report has keeps nothing.
func namedColumns(text string, cells []foundCell) []foundCell {
	if asked := year.FindStringSubmatch(text); asked != nil {
		cells = slices.DeleteFunc(cells, func(c foundCell) bool {
			has := year.FindStringSubmatch(phrase(c.columnName))
			return has != nil && has[1] != asked[1]
		})
	}
	match := func(c foundCell) int {
		label := strings.Fields(phrase(c.columnName))
		for n := len(label); n > 0; n-- {
			if strings.Contains(text, " "+strings.Join(label[:n], " ")+" ") {
				return n
			}
		}
		return 0
	}
	if len(cells) == 0 {
		return nil
	}
	most := match(slices.MaxFunc(cells, func(a, b foundCell) int { return cmp.Compare(match(a), match(b)) }))
	if most == 0 && period.MatchString(text) {
		return nil
	}
	return slices.DeleteFunc(cells, func(c foundCell) bool { return match(c) != most })
}

// A quarter in a folded question, written out or as reports label it.
var (
	writtenQuarter = regexp.MustCompile(` quarter (\d) `)
	period         = regexp.MustCompile(` q\d `)
)

// grouped is a whole number with commas between thousands; other values stay as the file has them.
func grouped(value string) string {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n != float64(int64(n)) {
		return value
	}
	digits := strconv.FormatInt(int64(n), 10)
	sign := ""
	if digits[0] == '-' {
		sign, digits = "-", digits[1:]
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return sign + digits
}
