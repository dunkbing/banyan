package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	modelTimeout     = 90 * time.Second
	maxModelResponse = 1 << 20
	modelNotFound    = "NOT_FOUND"
)

// Model is an OpenAI-compatible chat endpoint inside the company, such as http://model-proxy/v1.
type Model struct{ URL, Name, Key string }

// answer asks the model with the passages the asker may read. It has no tools and never sees any other text, so an
// instruction hidden in a document has nothing to leak.
func (m *Model) answer(ctx context.Context, question string, passages []passage) (string, error) {
	var user strings.Builder
	for _, p := range passages {
		fmt.Fprintf(&user, "<excerpt title=\"%s\">\n%s\n</excerpt>\n", html.EscapeString(p.title+" · "+p.heading),
			html.EscapeString(p.body))
	}
	fmt.Fprintf(&user, "<question>%s</question>", html.EscapeString(question))
	body, err := json.Marshal(map[string]any{"model": m.Name, "temperature": 0, "messages": []map[string]string{
		{"role": "system", "content": words.ModelRules}, {"role": "user", "content": user.String()}}})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, m.URL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if m.Key != "" {
		request.Header.Set("Authorization", "Bearer "+m.Key)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the model answered HTTP %d", response.StatusCode)
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxModelResponse)).Decode(&reply); err != nil {
		return "", err
	}
	if len(reply.Choices) == 0 || strings.TrimSpace(reply.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("the model gave no answer")
	}
	return strings.TrimSpace(reply.Choices[0].Message.Content), nil
}
