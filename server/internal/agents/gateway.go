// Package agents is the gateway between chat and the agents that answer from company documents. Every question goes
// through it. It decides in SQL what may be read, before any answer is written:
//
//   - an answer uses only documents that the asker may read, and that the agent is allowed;
//   - in a channel, it is posted only when every reader of the channel may read its sources, else sent privately;
//   - personal data goes only to that person, their manager or HR, and always privately;
//   - text in documents and questions is data: a model gets the permitted passages and no tools.
//
// Each question is a row of agent_log, which is also the queue: a restart finishes the pending ones.
package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"banyan/server/internal/chat"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/timestamp"
)

// Outcomes and visibilities of an answer, as agent_log keeps them.
const (
	Answered = "answered"
	Refused  = "refused"
	NotFound = "not_found"
	Failed   = "failed"

	InChannel = "channel"
	Private   = "private"
)

// audiences are the document groups. Everybody but guests reads the first one.
var audiences = []string{"general", "hr", "finance", "board"}

// personal is the audience of a person's own data. Nobody is granted it, so it never goes to a channel.
const personal = "personal"

// concurrent is how many questions are answered at a time; the rest wait, and chat never does.
const concurrent = 8

type Source struct {
	Title    string `json:"title"`
	Place    string `json:"place"`
	Audience string `json:"audience"`
	// Path opens the source in the web app.
	Path string `json:"path"`
}

type Answer struct {
	Outcome    string   `json:"outcome"`
	Visibility string   `json:"visibility"`
	Text       string   `json:"text"`
	Sources    []Source `json:"sources"`
}

// Agent is a member account that answers questions.
type Agent struct {
	ID          id.ID    `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	OwnerID     id.ID    `json:"owner_id"`
	OwnerName   string   `json:"owner_name"`
	Audiences   []string `json:"audiences"`

	workspaceID id.ID
}

type question struct {
	agent *Agent
	asker id.ID
	// Nil outside a conversation.
	conversation *id.ID
	text         string
	mayRead      map[string]bool
}

// draft is an answer before the gateway decides where it goes.
type draft struct {
	outcome, text string
	sources       []Source
}

type Gateway struct {
	db     *db.Database
	poster *chat.Poster
	model  *Model
	origin string
	slots  chan struct{}

	mu     sync.RWMutex
	agents map[id.ID]*Agent
	// The agents of each direct message seen; who is in a direct message never changes.
	direct map[id.ID][]id.ID
}

// New is the gateway of database. A nil model quotes the documents instead of writing an answer.
func New(database *db.Database, poster *chat.Poster, model *Model, origin string) *Gateway {
	return &Gateway{db: database, poster: poster, model: model, origin: origin, slots: make(chan struct{}, concurrent),
		agents: map[id.ID]*Agent{}, direct: map[id.ID][]id.ID{}}
}

// Start loads the agents and finishes the questions that a restart left.
func (g *Gateway) Start(ctx context.Context) error {
	if err := g.reload(ctx); err != nil {
		return err
	}
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT id, agent_id, asker_id, conversation_id, message_id, "+
		"thread_root_id, question FROM agent_log WHERE outcome = 'pending' AND message_id IS NOT NULL ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t task
		if err := rows.Scan(&t.logID, &t.agentID, &t.asker, &t.conversation, &t.message, &t.threadRoot, &t.text); err != nil {
			return err
		}
		go g.run(t)
	}
	return rows.Err()
}

func (g *Gateway) reload(ctx context.Context) error {
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT a.user_id, a.workspace_id, u.display_name, a.kind, "+
		"a.description, a.owner_id, o.display_name, a.audiences FROM agents a JOIN users u ON u.id = a.user_id "+
		"JOIN users o ON o.id = a.owner_id ORDER BY a.created_at, a.user_id")
	if err != nil {
		return err
	}
	defer rows.Close()
	loaded := map[id.ID]*Agent{}
	for rows.Next() {
		var (
			a    Agent
			list string
		)
		if err := rows.Scan(&a.ID, &a.workspaceID, &a.Name, &a.Kind, &a.Description, &a.OwnerID, &a.OwnerName,
			&list); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(list), &a.Audiences); err != nil {
			return err
		}
		loaded[a.ID] = &a
	}
	if err := rows.Err(); err != nil {
		return err
	}
	g.mu.Lock()
	g.agents = loaded
	g.mu.Unlock()
	return nil
}

// agentsOf is the agents of a workspace, oldest first.
func (g *Gateway) agentsOf(workspaceID id.ID) []Agent {
	g.mu.RLock()
	defer g.mu.RUnlock()
	list := []Agent{}
	for _, a := range g.agents {
		if a.workspaceID == workspaceID {
			list = append(list, *a)
		}
	}
	slices.SortFunc(list, func(a, b Agent) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	return list
}

func (g *Gateway) agent(agentID id.ID) *Agent {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.agents[agentID]
}

// task is one message to one agent.
type task struct {
	logID, agentID, asker, conversation, message id.ID
	threadRoot                                   *id.ID
	text                                         string
}

// Handle takes a message that was just sent. It returns at once; the answer comes as a message of the agent.
func (g *Gateway) Handle(workspaceID id.ID, m *chat.MessageRecord) {
	if m.Bot != nil || m.Kind != chat.KindMessage || strings.TrimSpace(m.Body) == "" || g.agent(m.AuthorID) != nil {
		return
	}
	message := *m
	go func() {
		ctx := context.Background()
		called, err := g.called(ctx, &message)
		if err != nil {
			slog.Error("agents of a message", "error", err.Error())
			return
		}
		for _, agentID := range called {
			t := task{logID: id.New(), agentID: agentID, asker: message.AuthorID, conversation: message.ConversationID,
				message: message.ID, threadRoot: message.ThreadRootID,
				text: strings.TrimSpace(strings.ReplaceAll(message.Body, "<@"+agentID.String()+">", ""))}
			if err := g.enqueue(ctx, workspaceID, t); err != nil {
				slog.Error("agent question", "error", err.Error())
				continue
			}
			go g.run(t)
		}
	}()
}

// called is the agents that message speaks to: those it mentions that are in the conversation, or every agent of a
// direct message.
func (g *Gateway) called(ctx context.Context, m *chat.MessageRecord) ([]id.ID, error) {
	g.mu.RLock()
	none := len(g.agents) == 0
	direct, seen := g.direct[m.ConversationID]
	g.mu.RUnlock()
	if none {
		return nil, nil
	}
	if !seen {
		var kind string
		if err := g.db.Pool().QueryRowContext(ctx, "SELECT kind FROM chat_conversations WHERE id = $1",
			m.ConversationID).Scan(&kind); err != nil {
			return nil, err
		}
		if kind == "dm" {
			var err error
			if direct, err = g.agentsIn(ctx, m.ConversationID); err != nil {
				return nil, err
			}
		}
		g.mu.Lock()
		g.direct[m.ConversationID] = direct
		g.mu.Unlock()
	}
	if len(direct) > 0 {
		return direct, nil
	}
	var mentioned []id.ID
	for _, match := range mention.FindAllStringSubmatch(m.Body, -1) {
		if agentID, err := id.Parse(match[1]); err == nil && g.agent(agentID) != nil && !slices.Contains(mentioned, agentID) {
			mentioned = append(mentioned, agentID)
		}
	}
	if len(mentioned) == 0 {
		return nil, nil
	}
	present, err := g.agentsIn(ctx, m.ConversationID)
	return slices.DeleteFunc(mentioned, func(a id.ID) bool { return !slices.Contains(present, a) }), err
}

func (g *Gateway) agentsIn(ctx context.Context, conversationID id.ID) ([]id.ID, error) {
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT agents.user_id FROM chat_members JOIN agents "+
		"ON agents.user_id = chat_members.user_id WHERE chat_members.conversation_id = $1", conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []id.ID
	for rows.Next() {
		var agentID id.ID
		if err := rows.Scan(&agentID); err != nil {
			return nil, err
		}
		list = append(list, agentID)
	}
	return list, rows.Err()
}

func (g *Gateway) enqueue(ctx context.Context, workspaceID id.ID, t task) error {
	_, err := g.db.Pool().ExecContext(ctx, "INSERT INTO agent_log (id, workspace_id, agent_id, asker_id, "+
		"conversation_id, message_id, thread_root_id, question, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
		t.logID, workspaceID, t.agentID, t.asker, t.conversation, t.message, t.threadRoot, t.text, timestamp.Now())
	return err
}

// run answers one queued question in chat and closes its log row.
func (g *Gateway) run(t task) {
	g.slots <- struct{}{}
	defer func() { <-g.slots }()
	agent := g.agent(t.agentID)
	if agent == nil {
		return
	}
	ctx, started := context.Background(), time.Now()
	answer, err := g.ask(ctx, agent, t.asker, &t.conversation, t.text)
	if err == nil {
		err = g.post(ctx, agent, t, answer)
	}
	if err != nil {
		slog.Error("agent answer", "agent", agent.Name, "error", err.Error())
		answer = Answer{Outcome: Failed, Visibility: Private, Sources: []Source{}}
		if err := g.reply(ctx, agent, t, t.conversation, words.Failed, "-failed"); err != nil {
			slog.Error("agent failure notice", "error", err.Error())
		}
	}
	if err := g.finish(ctx, t.logID, answer, time.Since(started)); err != nil {
		slog.Error("agent log", "error", err.Error())
	}
}

func (g *Gateway) finish(ctx context.Context, logID id.ID, answer Answer, took time.Duration) error {
	sources, err := json.Marshal(answer.Sources)
	if err != nil {
		return err
	}
	_, err = g.db.Pool().ExecContext(ctx, "UPDATE agent_log SET outcome = $1, visibility = $2, sources = $3, "+
		"duration_ms = $4 WHERE id = $5", answer.Outcome, answer.Visibility, string(sources), took.Milliseconds(), logID)
	return err
}

// ask answers a question and decides who may see the answer.
func (g *Gateway) ask(ctx context.Context, agent *Agent, asker id.ID, conversation *id.ID, text string) (Answer, error) {
	mayRead, err := g.readable(ctx, agent.workspaceID, asker)
	if err != nil {
		return Answer{}, err
	}
	d, err := g.draft(ctx, question{agent: agent, asker: asker, conversation: conversation, text: text, mayRead: mayRead})
	if err != nil {
		return Answer{}, err
	}
	answer := Answer{Outcome: d.outcome, Visibility: Private, Text: d.text, Sources: d.sources}
	if answer.Sources == nil {
		answer.Sources = []Source{}
	}
	if conversation == nil || d.outcome == Refused {
		return answer, nil
	}
	shared, err := g.everyReaderMayRead(ctx, *conversation, d.sources)
	if err != nil {
		return Answer{}, err
	}
	if shared {
		answer.Visibility = InChannel
	}
	return answer, nil
}

func (g *Gateway) draft(ctx context.Context, q question) (draft, error) {
	switch q.agent.Kind {
	case "hr":
		if isLeaveBalance(q.text) {
			return g.leaveBalance(ctx, q)
		}
	case "finance":
		if answer, found, err := g.reportNumbers(ctx, q); err != nil || found {
			return answer, err
		}
	}
	return g.fromDocuments(ctx, q)
}

func (g *Gateway) fromDocuments(ctx context.Context, q question) (draft, error) {
	passages, denied, err := g.search(ctx, q)
	switch {
	case err != nil:
		return draft{}, err
	case denied:
		return draft{outcome: Refused, text: words.Refused}, nil
	case len(passages) == 0:
		return draft{outcome: NotFound, text: words.NotFound}, nil
	}
	if g.model != nil {
		text, err := g.model.answer(ctx, q.text, passages)
		if err == nil && strings.Contains(text, modelNotFound) {
			return draft{outcome: NotFound, text: words.NotFound}, nil
		}
		if err == nil {
			d := draft{outcome: Answered, text: text}
			for _, p := range passages {
				d.sources = append(d.sources, p.source())
			}
			return d, nil
		}
		slog.Warn("the model did not answer; quoting the document", "error", err.Error())
	}
	best := passages[0]
	return draft{outcome: Answered, text: fmt.Sprintf(words.Excerpt, best.title) + "\n\n> " +
		strings.ReplaceAll(best.body, "\n", "\n> "), sources: []Source{best.source()}}, nil
}

// readable is the audiences whose documents userID may read; none for a guest or an outsider.
func (g *Gateway) readable(ctx context.Context, workspaceID, userID id.ID) (map[string]bool, error) {
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT 'general' FROM memberships WHERE workspace_id = $1 AND "+
		"user_id = $2 AND role <> 'guest' UNION SELECT agent_grants.audience FROM agent_grants JOIN memberships m "+
		"ON m.workspace_id = agent_grants.workspace_id AND m.user_id = agent_grants.user_id AND m.role <> 'guest' "+
		"WHERE agent_grants.workspace_id = $1 AND agent_grants.user_id = $2", workspaceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var audience string
		if err := rows.Scan(&audience); err != nil {
			return nil, err
		}
		set[audience] = true
	}
	return set, rows.Err()
}

// everyReaderMayRead: everybody who can open the conversation, agents aside, may read every source. A public channel
// is open to all members of the workspace, also those who did not join it.
func (g *Gateway) everyReaderMayRead(ctx context.Context, conversationID id.ID, sources []Source) (bool, error) {
	checked := map[string]bool{}
	for _, source := range sources {
		if checked[source.Audience] {
			continue
		}
		checked[source.Audience] = true
		var left int64
		err := g.db.Pool().QueryRowContext(ctx, "SELECT COUNT(*) FROM memberships m JOIN chat_conversations c "+
			"ON c.id = $1 AND c.workspace_id = m.workspace_id "+
			"WHERE (c.kind = 'public' AND m.role <> 'guest' OR EXISTS (SELECT 1 FROM chat_members "+
			"WHERE chat_members.conversation_id = c.id AND chat_members.user_id = m.user_id)) "+
			"AND NOT EXISTS (SELECT 1 FROM agents WHERE agents.user_id = m.user_id) "+
			"AND (m.role = 'guest' OR $2 <> 'general' AND NOT EXISTS (SELECT 1 FROM agent_grants g "+
			"WHERE g.workspace_id = m.workspace_id AND g.user_id = m.user_id AND g.audience = $2))",
			conversationID, source.Audience).Scan(&left)
		if err != nil || left > 0 {
			return false, err
		}
	}
	return true, nil
}

// post sends the answer where it may be seen: in the conversation, or in a direct message with the asker.
func (g *Gateway) post(ctx context.Context, agent *Agent, t task, answer Answer) error {
	text := answer.Text
	if len(answer.Sources) > 0 {
		text += "\n\n" + words.Sources
		for _, source := range answer.Sources {
			label := strings.NewReplacer("[", "(", "]", ")").Replace(source.Title + " · " + source.Place)
			text += "\n- [" + label + "](" + g.origin + strings.ReplaceAll(source.Path, " ", "%20") + ")"
		}
	}
	if answer.Visibility == InChannel {
		return g.reply(ctx, agent, t, t.conversation, text, "")
	}
	private, err := g.poster.OpenDm(ctx, agent.workspaceID, agent.ID, t.asker)
	if err != nil {
		return err
	}
	if private != t.conversation {
		text = "> " + strings.ReplaceAll(fmt.Sprintf(words.InReply, t.text), "\n", "\n> ") + "\n\n" + text
		if err := g.reply(ctx, agent, t, t.conversation, words.Moved, "-moved"); err != nil {
			return err
		}
	}
	return g.reply(ctx, agent, t, private, text, "")
}

// reply posts as the agent. In a channel it goes to the question's thread. The nonce makes a second try after a
// restart find the first message instead of sending again.
func (g *Gateway) reply(ctx context.Context, agent *Agent, t task, conversation id.ID, text, part string) error {
	input := chat.SendInput{ConversationID: conversation, Body: text, Nonce: "agent-" + t.logID.String() + part}
	if conversation == t.conversation {
		g.mu.RLock()
		direct := len(g.direct[conversation]) > 0
		g.mu.RUnlock()
		switch {
		case t.threadRoot != nil:
			input.ThreadRootID = t.threadRoot
		case direct:
			input.ReplyToID = &t.message
		default:
			input.ThreadRootID = &t.message
		}
	}
	return g.poster.Post(ctx, agent.workspaceID, agent.ID, input)
}
