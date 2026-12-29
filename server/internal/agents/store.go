package agents

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"banyan/server/internal/chat"
	"banyan/server/internal/collab/doc"
	"banyan/server/internal/httpx"
	"banyan/server/internal/pages"
	"banyan/server/internal/platform/db"
	"banyan/server/internal/platform/id"
	"banyan/server/internal/platform/password"
	"banyan/server/internal/platform/timestamp"
)

// Add creates an agent with its member account. Nobody can sign in with that account.
func (g *Gateway) Add(ctx context.Context, workspaceID id.ID, input NewAgent) (*Agent, error) {
	agentID, err := addAgent(ctx, g.db, workspaceID, input)
	if err != nil {
		return nil, err
	}
	if err := g.reload(ctx); err != nil {
		return nil, err
	}
	return g.agent(agentID), nil
}

func addAgent(ctx context.Context, database *db.Database, workspaceID id.ID, input NewAgent) (id.ID, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 80 {
		return id.ID{}, httpx.Validation("name")
	}
	if !slices.Contains([]string{"knowledge", "hr", "finance"}, input.Kind) {
		return id.ID{}, httpx.Validation("kind")
	}
	if len(input.Audiences) == 0 || slices.ContainsFunc(input.Audiences, func(a string) bool {
		return !slices.Contains(audiences, a)
	}) {
		return id.ID{}, httpx.Validation("audiences")
	}
	list, err := json.Marshal(input.Audiences)
	if err != nil {
		return id.ID{}, err
	}
	hash, err := password.NewService().Hash(rand.Text())
	if err != nil {
		return id.ID{}, err
	}
	agentID, now := id.New(), timestamp.Now()
	tx, err := database.WorkspaceTransaction(ctx, workspaceID.String())
	if err != nil {
		return id.ID{}, err
	}
	defer tx.Rollback()
	var owner int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM memberships WHERE workspace_id = $1 AND user_id = $2 "+
		"AND role <> 'guest' AND user_id NOT IN (SELECT user_id FROM agents)", workspaceID, input.OwnerID).
		Scan(&owner); err != nil {
		return id.ID{}, err
	}
	if owner == 0 {
		return id.ID{}, httpx.Validation("owner_id")
	}
	// chat shows the part before the @ next to the name; the id keeps the address unique
	email := anchor(name) + "@" + agentID.String() + ".agents.invalid"
	if err := InsertMember(ctx, tx, workspaceID, agentID, email, name, hash, now); err != nil {
		return id.ID{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO agents (user_id, workspace_id, kind, description, owner_id, "+
		"audiences, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)", agentID, workspaceID, input.Kind,
		strings.TrimSpace(input.Description), input.OwnerID, string(list), now); err != nil {
		return id.ID{}, err
	}
	return agentID, tx.Commit()
}

// InsertMember adds a new account to a workspace and its public channels.
func InsertMember(ctx context.Context, tx *sql.Tx, workspaceID, userID id.ID, email, name, hash string,
	now timestamp.Millis) error {
	if _, err := tx.ExecContext(ctx, "INSERT INTO users (id, email, normalized_email, display_name, password_hash, "+
		"created_at, updated_at) VALUES ($1, $2, $2, $3, $4, $5, $5)", userID, email, name, hash, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO memberships (id, workspace_id, user_id, role, created_at, updated_at) "+
		"VALUES ($1, $2, $3, 'member', $4, $4)", id.New(), workspaceID, userID, now); err != nil {
		return err
	}
	return chat.JoinPublicChannels(ctx, tx, workspaceID, userID, now)
}

// Company is what company.json of a data folder holds, next to documents/<audience>/ and leave.csv.
type Company struct {
	Name   string `json:"name"`
	People []struct {
		Email     string   `json:"email"`
		Name      string   `json:"name"`
		Manager   string   `json:"manager"`
		Audiences []string `json:"audiences"`
	} `json:"people"`
	Agents []struct {
		NewAgent
		Owner string `json:"owner"`
	} `json:"agents"`
	Channels []struct {
		Name    string   `json:"name"`
		Topic   string   `json:"topic"`
		Private bool     `json:"private"`
		Members []string `json:"members"`
		Agents  []string `json:"agents"`
	} `json:"channels"`
	Messages []struct {
		Channel string `json:"channel"`
		Author  string `json:"author"`
		Body    string `json:"body"`
	} `json:"messages"`
}

// ReadCompany parses company.json. The first person is the owner of the workspace.
func ReadCompany(files fs.FS) (*Company, error) {
	data, err := fs.ReadFile(files, "company.json")
	if err != nil {
		return nil, err
	}
	var company Company
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&company); err != nil {
		return nil, fmt.Errorf("company.json: %w", err)
	}
	if company.Name == "" || len(company.People) == 0 {
		return nil, fmt.Errorf("company.json needs a name and people")
	}
	return &company, nil
}

// ImportCompany fills a workspace whose owner exists with the people, agents, channels, documents and leave table of
// a data folder. All new accounts get passwordHash.
func ImportCompany(ctx context.Context, database *db.Database, workspaceID, ownerID id.ID, company *Company,
	files fs.FS, passwordHash string) error {
	people := map[string]id.ID{company.People[0].Email: ownerID}
	person := func(email string) (id.ID, error) {
		userID, ok := people[email]
		if !ok {
			return id.ID{}, fmt.Errorf("%s is not in people", email)
		}
		return userID, nil
	}
	tx, err := database.WorkspaceTransaction(ctx, workspaceID.String())
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := timestamp.Now()
	for i, p := range company.People {
		if i > 0 {
			people[p.Email] = id.New()
			if err := InsertMember(ctx, tx, workspaceID, people[p.Email], p.Email, p.Name, passwordHash, now); err != nil {
				return err
			}
		}
		for _, audience := range p.Audiences {
			if _, err := tx.ExecContext(ctx, "INSERT INTO agent_grants (workspace_id, user_id, audience) "+
				"VALUES ($1, $2, $3)", workspaceID, people[p.Email], audience); err != nil {
				return err
			}
		}
	}
	managers := map[id.ID]*id.ID{}
	for _, p := range company.People {
		if p.Manager != "" {
			manager, err := person(p.Manager)
			if err != nil {
				return err
			}
			managers[people[p.Email]] = &manager
		}
	}
	if err := importLeave(ctx, tx, workspaceID, files, person, managers); err != nil {
		return err
	}
	if err := importDocuments(ctx, tx, workspaceID, files, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := importPages(ctx, database, workspaceID, ownerID, files, now); err != nil {
		return err
	}
	for _, a := range company.Agents {
		owner, err := person(a.Owner)
		if err != nil {
			return err
		}
		a.OwnerID = owner.String()
		if people[a.Name], err = addAgent(ctx, database, workspaceID, a.NewAgent); err != nil {
			return fmt.Errorf("agent %s: %w", a.Name, err)
		}
	}
	return importChannels(ctx, database, workspaceID, ownerID, company, person)
}

func importLeave(ctx context.Context, tx *sql.Tx, workspaceID id.ID, files fs.FS, person func(string) (id.ID, error),
	managers map[id.ID]*id.ID) error {
	file, err := files.Open("leave.csv")
	if err != nil {
		return err
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return fmt.Errorf("leave.csv: %w", err)
	}
	for _, row := range rows[min(1, len(rows)):] {
		if len(row) != 3 {
			return fmt.Errorf("leave.csv: want email,total_days,used_days")
		}
		userID, err := person(row[0])
		if err != nil {
			return fmt.Errorf("leave.csv: %w", err)
		}
		total, err := strconv.ParseFloat(row[1], 64)
		if err != nil {
			return fmt.Errorf("leave.csv: %w", err)
		}
		used, err := strconv.ParseFloat(row[2], 64)
		if err != nil {
			return fmt.Errorf("leave.csv: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO agent_leave (workspace_id, user_id, manager_id, total_days, "+
			"used_days) VALUES ($1, $2, $3, $4, $5)", workspaceID, userID, managers[userID], total, used); err != nil {
			return err
		}
	}
	return nil
}

// generalDocuments are for every member, so they become Docs pages that everybody edits.
const generalDocuments = "documents/general/*.md"

func importPages(ctx context.Context, database *db.Database, workspaceID, ownerID id.ID, files fs.FS,
	now timestamp.Millis) error {
	names, err := fs.Glob(files, generalDocuments)
	if err != nil {
		return err
	}
	store := pages.NewStore(database)
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		title, body := splitTitle(string(data))
		if _, err := store.CreateWithContent(ctx, workspaceID, ownerID, pages.CreatePage{Title: title},
			doc.MarkdownToBlocks(body, nil), "import", now); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// splitTitle is the "# title" that a document starts with, and the rest.
func splitTitle(text string) (title, body string) {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(strings.TrimPrefix(first, "#")), rest
}

// importDocuments reads documents/<audience>/*.md and *.xlsx, but for the general documents.
func importDocuments(ctx context.Context, tx *sql.Tx, workspaceID id.ID, files fs.FS, now timestamp.Millis) error {
	return fs.WalkDir(files, "documents", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if page, err := path.Match(generalDocuments, name); page || err != nil {
			return err
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		documentID, audience := id.New(), path.Base(path.Dir(name))
		insert := func(title string) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO agent_documents (id, workspace_id, audience, path, title, "+
				"updated_at) VALUES ($1, $2, $3, $4, $5, $6)", documentID, workspaceID, audience, name, title, now)
			return err
		}
		switch path.Ext(name) {
		case ".md":
			title, sections := splitMarkdown(string(data))
			if err := insert(title); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			for i, s := range sections {
				result, err := tx.ExecContext(ctx, "INSERT INTO agent_passages (document_id, position, heading, body) "+
					"VALUES ($1, $2, $3, $4)", documentID, i, s.Heading, s.Body)
				if err != nil {
					return err
				}
				rowID, err := result.LastInsertId()
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO agent_passage_search (rowid, text) VALUES ($1, $2)", rowID,
					fold(title+" "+s.Heading+" "+s.Body)); err != nil {
					return err
				}
			}
		case ".xlsx":
			cells, err := readWorkbook(data)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := insert(strings.TrimSuffix(path.Base(name), ".xlsx")); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			for _, c := range cells {
				if _, err := tx.ExecContext(ctx, "INSERT INTO agent_cells (document_id, sheet, ref, row_index, "+
					"column_index, row_label, column_label, value) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)", documentID,
					c.sheet, c.ref, c.row, c.column, c.rowLabel, c.columnName, c.value); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// splitMarkdown is the "# title" of a document and its "## heading" sections.
func splitMarkdown(text string) (title string, sections []Section) {
	current := Section{}
	flush := func() {
		current.Body = strings.TrimSpace(current.Body)
		if current.Body != "" {
			if current.Heading == "" {
				current.Heading = title
			}
			sections = append(sections, current)
		}
	}
	for line := range strings.Lines(text) {
		switch {
		case strings.HasPrefix(line, "# "):
			title = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "## "):
			flush()
			current = Section{Heading: strings.TrimSpace(line[3:])}
		default:
			current.Body += line
		}
	}
	flush()
	return title, sections
}

func importChannels(ctx context.Context, database *db.Database, workspaceID, ownerID id.ID, company *Company,
	person func(string) (id.ID, error)) error {
	store := chat.NewStore(database)
	channels := map[string]id.ID{}
	var general id.ID
	if err := database.Pool().QueryRowContext(ctx, "SELECT id FROM chat_conversations WHERE workspace_id = $1 AND "+
		"is_default = 1", workspaceID).Scan(&general); err != nil {
		return err
	}
	channels["general"] = general
	for _, c := range company.Channels {
		var members []id.ID
		for _, name := range append(c.Members, c.Agents...) {
			member, err := person(name)
			if err != nil {
				return err
			}
			members = append(members, member)
		}
		kind := chat.KindPublic
		if c.Private {
			kind = chat.KindPrivate
		}
		created, err := store.CreateChannel(ctx, workspaceID, ownerID, chat.ChannelCreate{Name: c.Name, Topic: c.Topic,
			Kind: kind, MemberIDs: members})
		if err != nil {
			return fmt.Errorf("channel %s: %w", c.Name, err)
		}
		channels[c.Name] = created.Value.ID
	}
	for i, m := range company.Messages {
		author, err := person(m.Author)
		if err != nil {
			return err
		}
		if _, err := store.SendMessage(ctx, workspaceID, author, chat.SendInput{ConversationID: channels[m.Channel],
			Body: m.Body, Nonce: "import-" + strconv.Itoa(i)}); err != nil {
			return fmt.Errorf("message %d: %w", i+1, err)
		}
	}
	return nil
}
