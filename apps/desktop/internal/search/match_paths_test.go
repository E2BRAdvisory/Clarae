package search_test

import (
	"context"
	"fmt"
	"sort"
	"testing"
)

func TestMatchPaths(t *testing.T) {
	files := map[string]string{
		"a.md": "---\nstatus: Doing\nowner: zelda\n---\n# Alpha\n\nbody one\n",
		"b.md": "# Beta\n\nthe word needle here\n",
		"c.md": "# Gamma\n\nnothing\n",
	}
	// More notes than the default limit of Query (100): MatchPaths has none.
	for i := 0; i < 130; i++ {
		files[fmt.Sprintf("bulk/n%03d.md", i)] = "# Bulk\n\ncommon token\n"
	}
	e := newEngine(t, files)
	ctx := context.Background()
	list := func(q string) []string {
		t.Helper()
		m, err := e.MatchPaths(ctx, q)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		out := []string{}
		for p := range m {
			out = append(out, p)
		}
		sort.Strings(out)
		return out
	}
	if got := list("needle"); len(got) != 1 || got[0] != "b.md" {
		t.Errorf("needle: %v", got)
	}
	// The frontmatter is part of the searched text.
	if got := list("zelda"); len(got) != 1 || got[0] != "a.md" {
		t.Errorf("frontmatter: %v", got)
	}
	if got := list("Alpha"); len(got) != 1 || got[0] != "a.md" {
		t.Errorf("H1: %v", got)
	}
	if got := list("common token"); len(got) != 130 {
		t.Errorf("no limit: %d", len(got))
	}
	// Same hits as Query for the operators of the search syntax.
	if got := list("needle OR zelda"); len(got) != 2 {
		t.Errorf("or: %v", got)
	}
	if got := list("-needle path:bulk"); len(got) != 130 {
		t.Errorf("not: %d", len(got))
	}
	// An empty query is "no restriction" (nil), a malformed one an error.
	if m, err := e.MatchPaths(ctx, "  "); err != nil || m != nil {
		t.Errorf("empty: %v %v", m, err)
	}
	if _, err := e.MatchPaths(ctx, "\"open"); err == nil {
		t.Error("an open quote is a parse error")
	}
	// The cache (default) and the streaming path agree.
	e.SetCacheBudget(0)
	if got := list("common token"); len(got) != 130 {
		t.Errorf("streaming: %d", len(got))
	}
	if got := list("zelda"); len(got) != 1 {
		t.Errorf("streaming frontmatter: %v", got)
	}
}
