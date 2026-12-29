package taskfilter

import (
	"strconv"
	"strings"

	"banyan/server/internal/access"
)

// VisibleParentFrom is the source of the visible-parent rule : `parent` and `parent_project` are
// the aliases VisibleParentWhere expects.
const VisibleParentFrom = "tasks AS parent JOIN projects AS parent_project ON parent_project.id = parent.project_id"

// VisibleParentWhere is the rule behind the `parent` field, the ancestors walk and the hidden sub-issue display:
// a task's parent is visible when it is live, its project is too, and the reader sees that project.
func VisibleParentWhere(scope access.Scope) string {
	return "parent.deleted_at IS NULL AND parent_project.deleted_at IS NULL AND " + scope.Project("parent.project_id")
}

// HasVisibleParentSQL is the condition "parentIDSQL names a visible parent" (false for NULL).
func HasVisibleParentSQL(scope access.Scope, parentIDSQL string) string {
	return "EXISTS (SELECT 1 FROM " + VisibleParentFrom + " WHERE parent.id = " + parentIDSQL + " AND " +
		VisibleParentWhere(scope) + ")"
}

// NormalizeProjectKey upper-cases a project key, or false when it is not 1–20 of A–Z, 0–9 and _.
func NormalizeProjectKey(value string) (string, bool) {
	key := asciiUpper(strings.TrimSpace(value))
	if key == "" || len(key) > 20 {
		return "", false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return "", false
		}
	}
	return key, true
}

// ParseTaskIdentifier splits a task identifier such as `eng-12` into the upper-cased project key and the
// number. Project keys never contain `-`, so the number follows the last one.
func ParseTaskIdentifier(value string) (string, int64, bool) {
	trimmed := strings.TrimSpace(value)
	cut := strings.LastIndex(trimmed, "-")
	if cut < 0 {
		return "", 0, false
	}
	key, ok := NormalizeProjectKey(trimmed[:cut])
	if !ok {
		return "", 0, false
	}
	digits := trimmed[cut+1:]
	if digits == "" {
		return "", 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return "", 0, false
		}
	}
	number, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || number <= 0 {
		return "", 0, false
	}
	return key, number, true
}

// asciiUpper upper-cases ASCII letters only.
func asciiUpper(text string) string {
	b := []byte(text)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}
