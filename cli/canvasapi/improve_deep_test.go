package canvasapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseDeepImproveFindings(t *testing.T) {
	raw := "Here are the findings:\n```json\n[\n" +
		`  {"category":"security","title":"Validate path input",` +
		`"rationale":"Prevent traversal","file_path":"pkg/a.go","line_start":3,"line_end":5},` + "\n" +
		`  {"category":"bogus","title":"Skip unknown category","rationale":"nope"},` + "\n" +
		`  {"category":"performance","title":"   ","rationale":"blank title skipped"},` + "\n" +
		`  {"category":"tech-debt","title":"Split large handler",` +
		`"rationale":"Too complex","file_path":"pkg/b.go","line_start":1,"line_end":1}` + "\n" +
		"]\n```\nDone."

	parsed, err := parseDeepImproveFindings(raw)
	require.NoError(t, err)
	require.Len(t, parsed, 2)
	assert.Equal(t, "security", parsed[0].Category)
	assert.Equal(t, "Validate path input", parsed[0].Title)
	assert.Equal(t, "tech-debt", parsed[1].Category)
}

func TestHydrateDeepImproveFindingsRejectsTraversalAndReadsSnippet(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "pkg"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(repo, "pkg", "a.go"), []byte("package pkg\n\nfunc Hello() {\n\tprintln(\"hi\")\n}\n"), 0o644,
	))

	candidates := []deepImproveCandidate{
		{
			Category:  "security",
			Title:     "Path escape",
			Rationale: "Bad path",
			FilePath:  "../etc/passwd",
			LineStart: 1,
			LineEnd:   2,
		},
		{
			Category:  "tests",
			Title:     "Test Hello",
			Rationale: "Add unit test",
			FilePath:  `pkg\a.go`,
			LineStart: 3,
			LineEnd:   5,
		},
	}

	out := hydrateDeepImproveFindings(repo, candidates)
	require.Len(t, out, 1)
	assert.Equal(t, "pkg/a.go", out[0].File)
	assert.Equal(t, 3, out[0].LineStart)
	assert.Equal(t, 5, out[0].LineEnd)
	assert.Contains(t, out[0].Snippet, "func Hello()")
}
