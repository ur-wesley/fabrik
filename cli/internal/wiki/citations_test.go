package wiki

import (
	"reflect"
	"strings"
	"testing"
)

const citePage = "# T\n\nSee `a/b.go:12-20` and [x](a/b.go#L30-L40).\n\n```go\n`c.go:1`\n```\n"

func TestCitedRangesBothForms(t *testing.T) {
	got := CitedRanges(citePage)
	want := map[string][][2]int{"a/b.go": {{12, 20}, {30, 40}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestReanchorCitationsShiftsLines(t *testing.T) {
	out, moved, unresolved := ReanchorCitations(citePage, map[string][]Hunk{"a/b.go": {{5, 0, 5, 2}}})
	if moved != 2 || unresolved != 0 {
		t.Fatalf("moved=%d unresolved=%d", moved, unresolved)
	}
	if !strings.Contains(out, "`a/b.go:14-22`") || !strings.Contains(out, "(a/b.go#L32-L42)") {
		t.Fatalf("not shifted: %s", out)
	}
	if !strings.Contains(out, "`c.go:1`") {
		t.Fatalf("fenced block changed: %s", out)
	}
}

func TestReanchorCitationsUnresolvedInsideHunk(t *testing.T) {
	out, moved, unresolved := ReanchorCitations(citePage, map[string][]Hunk{"a/b.go": {{19, 2, 19, 4}}})
	if unresolved != 1 || moved != 1 {
		t.Fatalf("moved=%d unresolved=%d", moved, unresolved)
	}
	if !strings.Contains(out, "`a/b.go:12-20`") {
		t.Fatalf("unresolved citation changed: %s", out)
	}
	if !strings.Contains(out, "#L32-L42") {
		t.Fatalf("resolvable citation not moved: %s", out)
	}
}

func TestReanchorCitationsNoLineCitationUntouched(t *testing.T) {
	md := "See [f](a/b.go) and `a/b.go`.\n"
	out, moved, unresolved := ReanchorCitations(md, map[string][]Hunk{"a/b.go": {{1, 0, 1, 3}}})
	if out != md || moved != 0 || unresolved != 0 {
		t.Fatalf("%q %d %d", out, moved, unresolved)
	}
}
