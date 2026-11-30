package wiki

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

func TestRelLink(t *testing.T) {
	cases := []struct{ from, to, want string }{
		{"cli/wiki.md", "index.md", "../index.md"},
		{"index.md", "cli/wiki.md", "cli/wiki.md"},
		{"cli/a.md", "cli/b.md", "b.md"},
		{"cli/a/x.md", "cli/wiki.md", "../wiki.md"},
		{"cli/a.md", "cli/a.md", "a.md"},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, RelLink(c.from, c.to), "RelLink(%q, %q)", c.from, c.to)
	}
}

func TestPageSymbolsPrefersExportedRanksAndCaps(t *testing.T) {
	facts := &RepoFacts{Graph: graph.WikiGraphData{Symbols: []graph.Node{
		{Name: "helper", Kind: "function", Path: "pkg/a.go", Line: 3, Endline: 9, Pagerank: 0.9},
		{Name: "Build", Kind: "function", Path: "pkg/a.go", Line: 12, Endline: 48, Pagerank: 0.5,
			Signature: "func Build()", Doc: "Builds it."},
		{Name: "Other", Kind: "function", Path: "elsewhere/b.go", Line: 1, Endline: 2, Pagerank: 1},
	}}}

	got := pageSymbols(facts, []string{"pkg/a.go"})
	require.Len(t, got, 2)
	assert.Equal(t, SymbolRef{Name: "Build", Kind: "function", Path: "pkg/a.go", Signature: "func Build()",
		Doc: "Builds it.", Line: 12, EndLine: 48}, got[0])
	assert.Equal(t, "helper", got[1].Name)

	many := make([]graph.Node, 0, 60)
	for i := 0; i < 60; i++ {
		many = append(many, graph.Node{Name: fmt.Sprintf("Sym%02d", i), Kind: "function", Path: "pkg/big.go",
			Line: i + 1, Endline: i + 2, Pagerank: float64(i)})
	}
	capped := pageSymbols(&RepoFacts{Graph: graph.WikiGraphData{Symbols: many}}, []string{"pkg/big.go"})
	require.Len(t, capped, 40)
	assert.Equal(t, "Sym59", capped[0].Name, "highest pagerank first")
}
