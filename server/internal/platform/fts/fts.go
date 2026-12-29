// Package fts turns a user's search words into the query text of the page_search index: an FTS5 MATCH
// expression, which does not expose the index's query syntax.
package fts

import (
	"strings"
	"unicode"
)

// MaxTerms is the most words of a search that are searched for.
const MaxTerms = 16

// Query builds an FTS5 query: every whitespace-separated word becomes a quoted string, words without a letter or
// digit are dropped, the last word matches as a prefix, and all words must match. With column set, each word
// must be in that column of the table. false when nothing is searchable (fts_query).
func Query(input, column string) (string, bool) {
	filter := ""
	if column != "" {
		filter = column + " : "
	}
	var terms []string
	for _, term := range strings.FieldsFunc(input, unicode.IsSpace) {
		// `"` separates tokens anyway; inside the quoted string it would end it.
		term = strings.ReplaceAll(term, `"`, " ")
		if !strings.ContainsFunc(term, isAlphanumeric) {
			continue
		}
		terms = append(terms, term)
		if len(terms) == MaxTerms {
			break
		}
	}
	if len(terms) == 0 {
		return "", false
	}
	quoted := make([]string, len(terms))
	for i, term := range terms {
		quoted[i] = filter + `"` + term + `"`
		if i == len(terms)-1 {
			quoted[i] += "*"
		}
	}
	return strings.Join(quoted, " "), true
}

// isAlphanumeric reports Unicode Alphabetic or Numeric (Nd, Nl, No).
func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Other_Alphabetic, r) ||
		unicode.Is(unicode.Nl, r)
}
