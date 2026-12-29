// Package searchtext is Banyan's search logic, without a database: parsing a query, building the match expressions
// of SQLite FTS5, scoring results in tiers that compare across kinds of items, highlights and snippets,
// and typo correction.
//
// The files: text.go (words, folding, stemming), query.go (parsing and match
// expressions), rank.go (tiers), highlight.go (highlights and snippets) and typo.go (typo correction).
package searchtext
