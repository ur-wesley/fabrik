package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

func TestBuildWikiEditPromptIncludesPageAndDiffs(t *testing.T) {
	req := wiki.PageSynthesisRequest{
		RepoName:    "demo",
		Page:        wiki.PageSpec{Title: "Cache Layer", Kind: "feature", Summary: "How caching works"},
		CurrentBody: "# Cache Layer\n\nBody text here.\n",
		Changes: []wiki.FileChange{
			{Path: "a.go", Diff: "@@ -1 +1 @@\n-old\n+new\n", ChangedLines: 2},
			{Path: "b.go", Substantial: true, ChangedLines: 900},
			{Path: "c.go", Added: true, Diff: "@@ -0,0 +1 @@\n+x\n"},
			{Path: "d.go", Deleted: true},
			{Path: "e.png", Binary: true},
			{Path: "f.go"},
		},
		RetryFeedback: "too much rewritten",
	}
	p := buildWikiEditPrompt(req)
	assert.Contains(t, p, "Cache Layer")
	assert.Contains(t, p, "How caching works")
	assert.Contains(t, p, "CURRENT PAGE")
	assert.Contains(t, p, "Body text here.")
	assert.Contains(t, p, "```diff\n@@ -1 +1 @@")
	assert.Contains(t, p, "`b.go` (substantial)")
	assert.Contains(t, p, "`c.go` (added)")
	assert.Contains(t, p, "`d.go` (deleted)")
	assert.Contains(t, p, "re-read this file")
	assert.Contains(t, p, "keep unchanged sections verbatim")
	assert.Contains(t, p, "starting with `# Cache Layer`")
	assert.Contains(t, p, "too much rewritten")
	assertStyleContract(t, p)
}
