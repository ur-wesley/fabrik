package canvasapi

import (
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

func TestBuildWikiOutlinePromptExtendMode(t *testing.T) {
	req := wiki.OutlinePlanRequest{
		RepoName: "demo",
		Existing: []wiki.PageSpec{
			{Slug: "index", Title: "Overview"},
			{Slug: "core/engine", ParentSlug: "core", Title: "Engine"},
		},
		Uncovered: []wiki.Subsystem{{
			ID: "billing", Title: "Billing",
			Files: []string{"billing/a.go", "billing/b.go", "billing/c.go"},
		}},
	}
	p := buildWikiOutlinePrompt(req)
	for _, want := range []string{
		"core/engine", "Engine", "NEW pages only", "billing/a.go", "billing/c.go", "parent_slug",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt missing %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "15–40 pages") {
		t.Fatal("extend prompt must not use full-plan rules")
	}
}
