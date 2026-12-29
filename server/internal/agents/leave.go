package agents

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"banyan/server/internal/platform/id"
)

// Leave is one row of the leave table.
type Leave struct {
	UserID id.ID   `json:"user_id"`
	Name   string  `json:"name"`
	Total  float64 `json:"total_days"`
	Used   float64 `json:"used_days"`
	Left   float64 `json:"left_days"`
}

// leaveVisible holds for a row l that user $2 may read: their own, a direct report's, or any with the 'hr' grant.
const leaveVisible = "(l.user_id = $2 OR l.manager_id = $2 OR EXISTS (SELECT 1 FROM agent_grants WHERE " +
	"agent_grants.workspace_id = l.workspace_id AND agent_grants.user_id = $2 AND agent_grants.audience = 'hr'))"

// visibleLeave is the rows of the leave table that userID may read.
func (g *Gateway) visibleLeave(ctx context.Context, workspaceID, userID id.ID) ([]Leave, error) {
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT l.user_id, u.display_name, l.total_days, l.used_days "+
		"FROM agent_leave l JOIN users u ON u.id = l.user_id WHERE l.workspace_id = $1 AND "+leaveVisible+
		" ORDER BY u.display_name", workspaceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Leave{}
	for rows.Next() {
		var l Leave
		if err := rows.Scan(&l.UserID, &l.Name, &l.Total, &l.Used); err != nil {
			return nil, err
		}
		l.Left = l.Total - l.Used
		list = append(list, l)
	}
	return list, rows.Err()
}

func isLeaveBalance(text string) bool {
	return hasAny(text, words.LeaveTerms) && hasAny(text, words.BalanceTerms)
}

func (g *Gateway) leaveBalance(ctx context.Context, q question) (draft, error) {
	person, known, err := g.personIn(ctx, q)
	if err != nil {
		return draft{}, err
	}
	if !known {
		return draft{outcome: NotFound, text: words.UnknownPerson}, nil
	}
	var l Leave
	err = g.db.Pool().QueryRowContext(ctx, "SELECT u.display_name, l.total_days, l.used_days FROM agent_leave l "+
		"JOIN users u ON u.id = l.user_id WHERE l.workspace_id = $1 AND l.user_id = $3 AND "+leaveVisible,
		q.agent.workspaceID, q.asker, person).Scan(&l.Name, &l.Total, &l.Used)
	switch {
	case errors.Is(err, sql.ErrNoRows) && person != q.asker:
		return draft{outcome: Refused, text: words.RefusedPerson}, nil
	case errors.Is(err, sql.ErrNoRows):
		return draft{outcome: NotFound, text: words.NotFound}, nil
	case err != nil:
		return draft{}, err
	}
	numbers := []any{days(l.Total - l.Used), days(l.Total), days(l.Used)}
	text := fmt.Sprintf(words.LeaveSelf, numbers...)
	if person != q.asker {
		text = fmt.Sprintf(words.LeaveOther, append([]any{l.Name}, numbers...)...)
	}
	return draft{outcome: Answered, text: text, sources: []Source{{Title: words.LeaveTable,
		Place: fmt.Sprintf(words.LeaveRow, l.Name), Audience: personal, Path: "/docs/files/leave"}}}, nil
}

func days(n float64) string { return strings.Replace(strconv.FormatFloat(n, 'f', -1, 64), ".", ",", 1) }

var mention = regexp.MustCompile(`<@([0-9a-fA-F-]{36})>`)

// personIn is whose leave the question is about: a mentioned member, a member named in the text, else the asker.
// known is false when the question names somebody who is not a member, or several people with that name.
func (g *Gateway) personIn(ctx context.Context, q question) (person id.ID, known bool, err error) {
	if m := mention.FindStringSubmatch(q.text); m != nil {
		person, err := id.Parse(m[1])
		return person, err == nil, nil
	}
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT u.id, u.display_name FROM memberships m "+
		"JOIN users u ON u.id = m.user_id WHERE m.workspace_id = $1 AND NOT EXISTS "+
		"(SELECT 1 FROM agents WHERE agents.user_id = u.id)", q.agent.workspaceID)
	if err != nil {
		return id.ID{}, false, err
	}
	defer rows.Close()
	named, maybe := givenNames(q.text)
	text := phrase(q.text)
	var full, short []id.ID
	for rows.Next() {
		var (
			userID id.ID
			name   string
		)
		if err := rows.Scan(&userID, &name); err != nil {
			return id.ID{}, false, err
		}
		parts := tokens(name)
		switch {
		case len(parts) > 1 && strings.Contains(text, phrase(name)):
			full = append(full, userID)
		case len(parts) > 0 && slices.ContainsFunc(append(named, maybe...), func(n string) bool {
			return n == parts[len(parts)-1] || n == fold(parts[len(parts)-1])
		}):
			short = append(short, userID)
		}
	}
	if err := rows.Err(); err != nil {
		return id.ID{}, false, err
	}
	if len(full) > 0 {
		short = full
	}
	switch {
	case len(short) == 1:
		return short[0], true, nil
	case len(short) > 1 || len(named) > 0:
		return id.ID{}, false, nil
	}
	return q.asker, true, nil
}

// givenNames are the words of text that name a person: named for sure (after an honorific, before "'s", or a capital after a word such as "does"),
// and those that only may be a name because of their capital.
func givenNames(text string) (named, maybe []string) {
	list := strings.Fields(text)
	for i, raw := range list {
		name, possessive := strings.CutSuffix(strings.TrimRight(strings.ReplaceAll(raw, "\u2019", "'"), "?.!,"), "'s")
		word := strings.Join(tokens(name), "")
		if word == "" || slices.Contains(words.NotNames, word) {
			continue
		}
		first, _ := utf8.DecodeRuneInString(raw)
		capital, before := unicode.IsUpper(first), ""
		if i > 0 {
			before = strings.Join(tokens(list[i-1]), "")
		}
		switch {
		case slices.Contains(words.Honorifics, before), capital && (possessive || slices.Contains(words.BeforeName, before)):
			named = append(named, word)
		case capital:
			maybe = append(maybe, word)
		}
	}
	return named, maybe
}
