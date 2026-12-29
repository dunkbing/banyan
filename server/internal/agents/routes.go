package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"banyan/server/internal/access"
	"banyan/server/internal/httpx"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
	"banyan/server/internal/policy"
	"banyan/server/internal/session"
)

const (
	maxQuestionChars = 2000
	logPageSize      = 50
)

type routes struct {
	auth    *session.Authenticator
	gateway *Gateway
}

// Register adds the agent and library routes.
func Register(r *httpx.Router, auth *session.Authenticator, gateway *Gateway) {
	h := &routes{auth: auth, gateway: gateway}
	const ws = "/api/v1/workspaces/{workspace_id}"
	r.Handle("GET "+ws+"/agents", h.list)
	r.Handle("POST "+ws+"/agents", h.create)
	r.Handle("GET "+ws+"/agents/log", h.log)
	r.Handle("POST "+ws+"/agents/{agent_id}/ask", h.ask)
	r.Handle("GET "+ws+"/library", h.documents)
	r.Handle("GET "+ws+"/library/leave", h.leave)
	r.Handle("GET "+ws+"/library/{document_id}", h.document)
}

func problem(err error) error {
	var known *httpx.Error
	switch {
	case errors.As(err, &known):
		return known
	case errors.Is(err, access.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		return httpx.NewError(http.StatusNotFound, "not_found", "Not found", "This is not available to you.")
	case errors.Is(err, access.ErrForbidden):
		return httpx.NewError(http.StatusForbidden, "forbidden", "Action forbidden", "You may not manage agents.")
	}
	return httpx.Internal(err)
}

// enter is the workspace of the path and the caller as its member; guests are no members here.
func (h *routes) enter(c *httpx.Ctx) (id.ID, *policy.Actor, error) {
	s, err := h.auth.Require(c)
	if err != nil {
		return id.ID{}, nil, err
	}
	workspaceID, err := id.Parse(c.Path("workspace_id"))
	if err != nil {
		return id.ID{}, nil, problem(access.ErrNotFound)
	}
	actor, err := access.Require(c.Context(), h.gateway.db.Pool(), workspaceID, s.User.ID)
	if err != nil {
		return id.ID{}, nil, problem(err)
	}
	return workspaceID, actor, nil
}

func (h *routes) list(c *httpx.Ctx) error {
	workspaceID, _, err := h.enter(c)
	if err != nil {
		return err
	}
	return c.OK(h.gateway.agentsOf(workspaceID))
}

// NewAgent describes an agent to add.
type NewAgent struct {
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	OwnerID     string   `json:"owner_id"`
	Audiences   []string `json:"audiences"`
}

func (h *routes) create(c *httpx.Ctx) error {
	var body NewAgent
	if err := c.DecodeJSON(&body); err != nil {
		return err
	}
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	if !actor.Can(policy.MembersManage) {
		return problem(access.ErrForbidden)
	}
	created, err := h.gateway.Add(c.Context(), workspaceID, body)
	if err != nil {
		return problem(err)
	}
	return c.Created(created)
}

type askBody struct {
	Question string `json:"question"`
	// The conversation whose readers would see the answer; null for the caller alone.
	ConversationID *string `json:"conversation_id"`
}

// ask answers without posting: the caller gets the answer, its sources and who may see it.
func (h *routes) ask(c *httpx.Ctx) error {
	var body askBody
	if err := c.DecodeJSON(&body); err != nil {
		return err
	}
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	agentID, err := id.Parse(c.Path("agent_id"))
	if err != nil {
		return problem(access.ErrNotFound)
	}
	agent := h.gateway.agent(agentID)
	if agent == nil || agent.workspaceID != workspaceID {
		return problem(access.ErrNotFound)
	}
	question := strings.TrimSpace(body.Question)
	if question == "" || len([]rune(question)) > maxQuestionChars {
		return httpx.Validation("question")
	}
	var conversation *id.ID
	if body.ConversationID != nil {
		parsed, err := id.Parse(*body.ConversationID)
		if err != nil {
			return httpx.Validation("conversation_id")
		}
		if err := h.gateway.requireReader(c.Context(), workspaceID, parsed, actor.UserID); err != nil {
			return problem(err)
		}
		conversation = &parsed
	}
	started := time.Now()
	logID := id.New()
	if _, err := h.gateway.db.Pool().ExecContext(c.Context(), "INSERT INTO agent_log (id, workspace_id, agent_id, "+
		"asker_id, conversation_id, question, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)", logID, workspaceID,
		agentID, actor.UserID, conversation, question, timestamp.Now()); err != nil {
		return problem(err)
	}
	answer, err := h.gateway.ask(c.Context(), agent, actor.UserID, conversation, question)
	if err != nil {
		answer = Answer{Outcome: Failed, Visibility: Private, Text: words.Failed, Sources: []Source{}}
		c.Log().Error("agent answer", "error", err.Error())
	}
	if err := h.gateway.finish(context.WithoutCancel(c.Context()), logID, answer, time.Since(started)); err != nil {
		return problem(err)
	}
	return c.OK(answer)
}

// requireReader is access.ErrNotFound when userID cannot open the conversation.
func (g *Gateway) requireReader(ctx context.Context, workspaceID, conversationID, userID id.ID) error {
	var one int64
	return g.db.Pool().QueryRowContext(ctx, "SELECT 1 FROM chat_conversations c WHERE c.id = $1 AND c.workspace_id = $2 "+
		"AND (c.kind = 'public' OR EXISTS (SELECT 1 FROM chat_members WHERE conversation_id = c.id AND user_id = $3))",
		conversationID, workspaceID, userID).Scan(&one)
}

// LogEntry is one question of the log.
type LogEntry struct {
	ID         id.ID            `json:"id"`
	AgentID    id.ID            `json:"agent_id"`
	AgentName  string           `json:"agent_name"`
	AskerID    id.ID            `json:"asker_id"`
	AskerName  string           `json:"asker_name"`
	Question   string           `json:"question"`
	Outcome    string           `json:"outcome"`
	Visibility *string          `json:"visibility"`
	Sources    []Source         `json:"sources"`
	DurationMS *int64           `json:"duration_ms"`
	CreatedAt  timestamp.Millis `json:"created_at"`
}

type logQuery struct {
	Before *string `json:"before"`
}

// log is the newest questions: all of them for who may read the audit log, else the caller's own and those to the
// agents the caller owns.
func (h *routes) log(c *httpx.Ctx) error {
	var query logQuery
	if err := c.DecodeQuery(&query); err != nil {
		return err
	}
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	before := "~"
	if query.Before != nil {
		before = *query.Before
	}
	rows, err := h.gateway.db.Pool().QueryContext(c.Context(), "SELECT l.id, l.agent_id, a.display_name, l.asker_id, "+
		"u.display_name, l.question, l.outcome, l.visibility, l.sources, l.duration_ms, l.created_at FROM agent_log l "+
		"JOIN users a ON a.id = l.agent_id JOIN users u ON u.id = l.asker_id JOIN agents ON agents.user_id = l.agent_id "+
		"WHERE l.workspace_id = $1 AND l.id < $2 AND ($3 OR l.asker_id = $4 OR agents.owner_id = $4) "+
		"ORDER BY l.id DESC LIMIT $5", workspaceID, before, actor.Can(policy.AuditView), actor.UserID, logPageSize)
	if err != nil {
		return problem(err)
	}
	defer rows.Close()
	entries := []LogEntry{}
	for rows.Next() {
		var (
			e       LogEntry
			sources string
		)
		if err := rows.Scan(&e.ID, &e.AgentID, &e.AgentName, &e.AskerID, &e.AskerName, &e.Question, &e.Outcome,
			&e.Visibility, &sources, &e.DurationMS, &e.CreatedAt); err != nil {
			return problem(err)
		}
		if err := json.Unmarshal([]byte(sources), &e.Sources); err != nil {
			return problem(err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return problem(err)
	}
	for i, e := range entries {
		for _, match := range mention.FindAllStringSubmatch(e.Question, -1) {
			var name string
			if err := h.gateway.db.Pool().QueryRowContext(c.Context(), "SELECT display_name FROM users JOIN memberships "+
				"ON user_id = users.id WHERE users.id = $1 AND workspace_id = $2", match[1], workspaceID).Scan(&name); err == nil {
				entries[i].Question = strings.ReplaceAll(entries[i].Question, match[0], "@"+name)
			}
		}
	}
	return c.OK(entries)
}

// Document is a document of the library.
type Document struct {
	ID        id.ID            `json:"id"`
	Title     string           `json:"title"`
	Audience  string           `json:"audience"`
	UpdatedAt timestamp.Millis `json:"updated_at"`
}

// Section is a part of a text document. Anchor is what a source's path names.
type Section struct {
	Anchor  string `json:"anchor"`
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

// Cell is a value of a spreadsheet.
type Cell struct {
	Sheet  string `json:"sheet"`
	Ref    string `json:"ref"`
	Row    string `json:"row"`
	Column string `json:"column"`
	Value  string `json:"value"`
}

type openDocument struct {
	Document
	Sections []Section `json:"sections"`
	Cells    []Cell    `json:"cells"`
}

func (h *routes) documents(c *httpx.Ctx) error {
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	mayRead, err := h.gateway.readable(c.Context(), workspaceID, actor.UserID)
	if err != nil {
		return problem(err)
	}
	rows, err := h.gateway.db.Pool().QueryContext(c.Context(), "SELECT id, title, audience, updated_at "+
		"FROM agent_documents WHERE workspace_id = $1 ORDER BY title", workspaceID)
	if err != nil {
		return problem(err)
	}
	defer rows.Close()
	list := []Document{}
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.Title, &d.Audience, &d.UpdatedAt); err != nil {
			return problem(err)
		}
		if mayRead[d.Audience] {
			list = append(list, d)
		}
	}
	if err := rows.Err(); err != nil {
		return problem(err)
	}
	slices.SortStableFunc(list, func(a, b Document) int {
		return slices.Index(audiences, a.Audience) - slices.Index(audiences, b.Audience)
	})
	return c.OK(list)
}

// document is one document. One that the caller may not read answers as if it did not exist.
func (h *routes) document(c *httpx.Ctx) error {
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	ctx, pool := c.Context(), h.gateway.db.Pool()
	d := openDocument{Sections: []Section{}, Cells: []Cell{}}
	if err := pool.QueryRowContext(ctx, "SELECT id, title, audience, updated_at FROM agent_documents "+
		"WHERE workspace_id = $1 AND id = $2", workspaceID, c.Path("document_id")).Scan(&d.ID, &d.Title, &d.Audience,
		&d.UpdatedAt); err != nil {
		return problem(err)
	}
	mayRead, err := h.gateway.readable(ctx, workspaceID, actor.UserID)
	if err != nil {
		return problem(err)
	}
	if !mayRead[d.Audience] {
		return problem(access.ErrNotFound)
	}
	sections, err := pool.QueryContext(ctx, "SELECT heading, body FROM agent_passages WHERE document_id = $1 "+
		"ORDER BY position", d.ID)
	if err != nil {
		return problem(err)
	}
	defer sections.Close()
	for sections.Next() {
		var s Section
		if err := sections.Scan(&s.Heading, &s.Body); err != nil {
			return problem(err)
		}
		s.Anchor = anchor(s.Heading)
		d.Sections = append(d.Sections, s)
	}
	if err := sections.Err(); err != nil {
		return problem(err)
	}
	cells, err := pool.QueryContext(ctx, "SELECT sheet, ref, row_label, column_label, value FROM agent_cells "+
		"WHERE document_id = $1 ORDER BY sheet, row_index, column_index", d.ID)
	if err != nil {
		return problem(err)
	}
	defer cells.Close()
	for cells.Next() {
		var v Cell
		if err := cells.Scan(&v.Sheet, &v.Ref, &v.Row, &v.Column, &v.Value); err != nil {
			return problem(err)
		}
		v.Value = grouped(v.Value)
		d.Cells = append(d.Cells, v)
	}
	if err := cells.Err(); err != nil {
		return problem(err)
	}
	return c.OK(d)
}

func (h *routes) leave(c *httpx.Ctx) error {
	workspaceID, actor, err := h.enter(c)
	if err != nil {
		return err
	}
	list, err := h.gateway.visibleLeave(c.Context(), workspaceID, actor.UserID)
	if err != nil {
		return problem(err)
	}
	return c.OK(list)
}
