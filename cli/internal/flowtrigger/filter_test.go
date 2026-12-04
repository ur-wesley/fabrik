package flowtrigger

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMatchGlob(t *testing.T) {
	require.True(t, MatchGlob("**/*.go", "cli/internal/flowtrigger/filter.go"))
	require.True(t, MatchGlob("docs/**", "docs/intro/readme.md"))
	require.False(t, MatchGlob("docs/**", "cli/main.go"))
	require.True(t, MatchGlob("feat/*", "feat/local-actions"))
	require.False(t, MatchGlob("feat/*", "main"))
}

func TestMatchBranchAndPaths(t *testing.T) {
	ok, _ := MatchBranchAndPaths([]string{"main", "feat/*"}, nil, []string{"cli/**/*.go"}, []string{"**/*.md"},
		"feat/ci", []string{"README.md", "cli/cmd/main.go"})
	require.True(t, ok)

	ok, reason := MatchBranchAndPaths(nil, []string{"wip/*"}, nil, nil, "wip/test", nil)
	require.False(t, ok)
	require.Contains(t, reason, "branch ignored")

	ok, reason = MatchBranchAndPaths([]string{"main"}, nil, []string{"cli/**"}, []string{"cli/docs/**"},
		"main", []string{"cli/docs/a.md"})
	require.False(t, ok)
	require.Contains(t, reason, "path filters")
}
