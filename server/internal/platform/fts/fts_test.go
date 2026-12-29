package fts

import (
	"testing"
)

func TestQueryQuotesEveryWordAndPrefixesTheLast(t *testing.T) {
	for input, want := range map[string]string{
		`a b NEAR(x y) title:foo -bar ^c`: `"a" "b" "NEAR(x" "y)" "title:foo" "-bar" "^c"*`,
		"über":                            `"über"*`,
	} {
		if got, ok := Query(input, ""); !ok || got != want {
			t.Errorf("Query(%q) = %q, want %q", input, got, want)
		}
	}
	if got, _ := Query("launch pla", "title"); got != `title : "launch" title : "pla"*` {
		t.Errorf("in a column: %q", got)
	}
	for _, blank := range []string{"", "   ", `* - : " ( ) %`, "🙂"} {
		if _, ok := Query(blank, ""); ok {
			t.Errorf("Query(%q) searches", blank)
		}
	}
}
