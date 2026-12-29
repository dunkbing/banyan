package agents

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"banyan/server/internal/collab/doc"
	"banyan/server/internal/pages"
	"banyan/server/internal/platform/id"
)

const (
	// A passage below this score does not answer the question.
	minScore = 0.5
	// How much better a document out of reach must match before the answer is a refusal.
	refusalMargin = 0.05
	maxPassages   = 4
	// A longer section of a page becomes several passages.
	passageChars = 1200
	// How many pages one question reads.
	maxPages = 20
)

type passage struct {
	audience string
	title    string
	heading  string
	body     string
	path     string
	score    float64
}

func (p passage) source() Source {
	return Source{Title: p.title, Place: p.heading, Audience: p.audience, Path: p.path}
}

func anchor(text string) string { return strings.Join(tokens(fold(text)), "-") }

// search ranks the passages of the agent's audiences for question: those the asker may read, and whether one the
// asker may not read matches clearly better.
func (g *Gateway) search(ctx context.Context, q question) (allowed []passage, denied bool, err error) {
	asked := newAsked(q.text)
	if len(asked.terms) == 0 {
		return nil, false, nil
	}
	found, err := g.filePassages(ctx, q.agent.workspaceID, asked)
	if err != nil {
		return nil, false, err
	}
	written, err := g.pagePassages(ctx, q.agent.workspaceID, asked)
	if err != nil {
		return nil, false, err
	}
	best := 0.0
	for _, p := range append(found, written...) {
		p.score = asked.score(p.title, p.heading+" "+p.body)
		if p.score < minScore || !slices.Contains(q.agent.Audiences, p.audience) {
			continue
		}
		if q.mayRead[p.audience] {
			allowed = append(allowed, p)
		} else {
			best = max(best, p.score)
		}
	}
	slices.SortStableFunc(allowed, func(a, b passage) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	allowed = allowed[:min(len(allowed), maxPassages)]
	denied = best > 0 && (len(allowed) == 0 || best > allowed[0].score+refusalMargin)
	return allowed, denied, nil
}

// filePassages are the sections of company files that share a word with the question.
func (g *Gateway) filePassages(ctx context.Context, workspaceID id.ID, asked asked) ([]passage, error) {
	terms := make([]string, len(asked.terms))
	for i, term := range asked.terms {
		terms[i] = `"` + fold(term) + `"`
	}
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT d.id, d.audience, d.title, p.heading, p.body "+
		"FROM agent_passage_search JOIN agent_passages p ON p.id = agent_passage_search.rowid "+
		"JOIN agent_documents d ON d.id = p.document_id "+
		"WHERE agent_passage_search MATCH $1 AND d.workspace_id = $2 ORDER BY bm25(agent_passage_search) LIMIT 100",
		strings.Join(terms, " OR "), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []passage
	for rows.Next() {
		var (
			p    passage
			file id.ID
		)
		if err := rows.Scan(&file, &p.audience, &p.title, &p.heading, &p.body); err != nil {
			return nil, err
		}
		p.path = "/docs/files/" + file.String() + "?at=" + anchor(p.heading)
		list = append(list, p)
	}
	return list, rows.Err()
}

// pagePassages are the sections of Docs pages that share a word with the question. Only teamspace pages count: every
// member but guests reads those, which is the audience "general". Private pages are never read.
func (g *Gateway) pagePassages(ctx context.Context, workspaceID id.ID, asked asked) ([]passage, error) {
	terms := make([]string, len(asked.terms))
	for i, term := range asked.terms {
		// a prefix, because this index does not stem words
		terms[i] = `"` + term + `"*`
	}
	rows, err := g.db.Pool().QueryContext(ctx, "SELECT pages.id, pages.title, pages.content_json FROM page_search "+
		"JOIN page_search_rows ON page_search_rows.id = page_search.rowid "+
		"JOIN pages ON pages.id = page_search_rows.page_id "+
		"WHERE page_search MATCH $1 AND pages.workspace_id = $2 AND pages.deleted_at IS NULL "+
		"AND pages.teamspace_id IS NOT NULL AND "+pages.NotTemplate+
		" ORDER BY bm25(page_search, 10.0, 1.0, 2.0) LIMIT $3", strings.Join(terms, " OR "), workspaceID, maxPages)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []passage
	for rows.Next() {
		var (
			page           id.ID
			title, content string
			blocks         []any
		)
		if err := rows.Scan(&page, &title, &content); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(content), &blocks); err != nil {
			return nil, err
		}
		list = append(list, pageSections(page, title, blocks)...)
	}
	return list, rows.Err()
}

// pageSections splits a page at its headings. The path of a section opens the page at the section's first block.
func pageSections(page id.ID, title string, blocks []any) []passage {
	var (
		list    []passage
		section []any
		first   string
		chars   int
	)
	heading := title
	flush := func() {
		body := []rune(strings.TrimSpace(doc.BlocksToMarkdown(section, doc.KeepLinks{})))
		if len(body) > 0 {
			list = append(list, passage{audience: "general", title: title, heading: heading,
				body: string(body[:min(len(body), 2*passageChars)]), path: "/docs/" + page.String() + "?block=" + first})
		}
		section, first, chars = nil, "", 0
	}
	for _, block := range blocks {
		fields, _ := block.(map[string]any)
		blockID, _ := fields["id"].(string)
		text := pages.ContentText([]any{block})
		if fields["type"] == "heading" && strings.TrimSpace(text) != "" {
			flush()
			heading, first = strings.TrimSpace(text), blockID
			continue
		}
		if chars > 0 && chars+len(text) > passageChars {
			flush()
		}
		if first == "" {
			first = blockID
		}
		section, chars = append(section, block), chars+len(text)
	}
	flush()
	return list
}

// asked is a question as the words and word pairs that a passage must hold.
type asked struct {
	terms []string
	pairs [][2]string
	exact bool // typed with diacritics, so words compare with them
}

func newAsked(text string) asked {
	a := asked{exact: fold(text) != strings.ToLower(text)}
	previous := ""
	for _, word := range a.split(text) {
		if stopwords[word] {
			previous = ""
			continue
		}
		if !slices.Contains(a.terms, word) {
			a.terms = append(a.terms, word)
		}
		if previous != "" {
			a.pairs = append(a.pairs, [2]string{previous, word})
		}
		previous = word
	}
	return a
}

func (a asked) split(text string) []string {
	if !a.exact {
		text = fold(text)
	}
	list := tokens(text)
	for i, word := range list {
		list[i] = stem(word)
	}
	return list
}

// names tells whether the question has every word of title, in any order. One word is too common to name a document.
func (a asked) names(title string) bool {
	count := 0
	for _, word := range a.split(title) {
		if stopwords[word] {
			continue
		}
		if !slices.Contains(a.terms, word) {
			return false
		}
		count++
	}
	return count > 1
}

// score is 0 to 1: how much of the question's words, and of its word pairs, a passage holds. Pairs tell a
// passage on the subject from one that only shares common words; one with every word is on the subject, and so is
// one whose document the question names ("claim travel expenses" names "Expense claims").
func (a asked) score(title, text string) float64 {
	list := a.split(title + " " + text)
	single, pair := map[string]bool{}, map[[2]string]bool{}
	for i, word := range list {
		single[word] = true
		if i > 0 {
			pair[[2]string{list[i-1], word}] = true
		}
	}
	share := func(found, all int) float64 { return float64(found) / float64(all) }
	found := 0
	for _, term := range a.terms {
		if single[term] {
			found++
		}
	}
	words := share(found, len(a.terms))
	if len(a.pairs) == 0 || words == 1 {
		return words
	}
	if a.names(title) {
		return 0.5 + 0.5*words
	}
	found = 0
	for _, p := range a.pairs {
		if pair[p] {
			found++
		}
	}
	return 0.4*words + 0.6*share(found, len(a.pairs))
}
