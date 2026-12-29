package agents

import (
	_ "embed"
	"encoding/json"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

//go:embed locale/en.json
var localeJSON []byte

// words are the language of the agents: what they say and the words they look for in a question.
var words = func() (w struct {
	Stopwords     []string `json:"stopwords"`
	LeaveTerms    []string `json:"leave_terms"`
	BalanceTerms  []string `json:"balance_terms"`
	Honorifics    []string `json:"honorifics"`
	NotNames      []string `json:"not_names"`
	BeforeName    []string `json:"before_name"`
	Refused       string   `json:"refused"`
	RefusedPerson string   `json:"refused_person"`
	NotFound      string   `json:"not_found"`
	UnknownPerson string   `json:"unknown_person"`
	Failed        string   `json:"failed"`
	Moved         string   `json:"moved"`
	InReply       string   `json:"in_reply"`
	Excerpt       string   `json:"excerpt"`
	Sources       string   `json:"sources"`
	LeaveSelf     string   `json:"leave_self"`
	LeaveOther    string   `json:"leave_other"`
	LeaveTable    string   `json:"leave_table"`
	LeaveRow      string   `json:"leave_row"`
	Cell          string   `json:"cell"`
	ModelRules    string   `json:"model_rules"`
}) {
	if err := json.Unmarshal(localeJSON, &w); err != nil {
		panic(err)
	}
	return w
}()

var stopwords = func() map[string]bool {
	set := map[string]bool{}
	for _, word := range words.Stopwords {
		set[word], set[fold(word)] = true, true
	}
	return set
}()

// stem drops a plural ending, so "days" finds "day".
func stem(word string) string {
	if len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		return word[:len(word)-1]
	}
	return word
}

// tokens are the lower-case words of text, with their diacritics.
func tokens(text string) []string {
	return strings.FieldsFunc(strings.ToLower(norm.NFC.String(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// fold is text in lower case without diacritics; NFD does not split the letter d with stroke.
func fold(text string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(text)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == '\u0111':
			b.WriteByte('d')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// phrase is text as folded words with one space around each, so strings.Contains matches whole words.
func phrase(text string) string { return " " + strings.Join(tokens(fold(text)), " ") + " " }

func hasAny(question string, terms []string) bool {
	text := phrase(question)
	for _, term := range terms {
		if strings.Contains(text, phrase(term)) {
			return true
		}
	}
	return false
}
