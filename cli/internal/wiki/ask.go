package wiki

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// Ask answers a natural-language question using wiki fuzzy search + optional graph.Smart + ACP synthesis.
func Ask(ctx context.Context, runner exec.Runner, repoPath, outOverride, question string, synth Synthesizer) (AskResult, error) {
	q := strings.TrimSpace(question)
	if q == "" {
		return AskResult{}, fmt.Errorf("fabrik wiki ask: question required")
	}
	root, err := ResolveRepo(repoPath)
	if err != nil {
		return AskResult{}, err
	}
	sr, err := Search(ctx, root, outOverride, q, 6)
	if err != nil {
		return AskResult{}, err
	}

	var excerpts []string
	seenSlug := map[string]bool{}
	for _, h := range sr.Hits {
		if seenSlug[h.Slug] {
			continue
		}
		seenSlug[h.Slug] = true
		if page, rerr := ReadPage(ctx, runner, root, outOverride, h.Slug); rerr == nil {
			body := page.Body
			if len(body) > 3000 {
				body = body[:3000]
			}
			excerpts = append(excerpts, fmt.Sprintf("### %s (%s)\n%s", page.Title, page.Path, body))
		}
	}

	var smartRes *graph.SmartResult
	if db, gerr := graph.Open(ctx, root); gerr == nil {
		if res, serr := db.Smart(ctx, q, graph.ReadOpts{Budget: 2500, Nodes: 20, Snip: false}); serr == nil {
			smartRes = &res
		}
		_ = db.Close()
	}

	if synth != nil && synth.Available(ctx) {
		ans, aerr := synth.AnswerQuestion(ctx, AskRequest{
			RepoPath:   root,
			RepoName:   filepath.Base(root),
			Question:   q,
			Hits:       sr.Hits,
			Excerpts:   excerpts,
			GraphSmart: smartRes,
			Provenance: sr.Provenance,
		})
		if aerr == nil && strings.TrimSpace(ans) != "" {
			return AskResult{
				Question:   q,
				Answer:     strings.TrimSpace(ans),
				Citations:  sr.Hits,
				ModeUsed:   "ai",
				Provenance: sr.Provenance,
			}, nil
		}
	}

	return AskResult{
		Question:   q,
		Answer:     formatDeterministicAnswer(q, sr.Hits, smartRes),
		Citations:  sr.Hits,
		ModeUsed:   "deterministic",
		Provenance: sr.Provenance,
	}, nil
}

func formatDeterministicAnswer(question string, hits []SearchHit, smart *graph.SmartResult) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("## Answer Summary for: %s\n\n", question))
	if len(hits) == 0 && (smart == nil || len(smart.Nodes) == 0) {
		b.WriteString("No matching wiki sections or code graph symbols were found.\n")
		return b.String()
	}
	if len(hits) > 0 {
		b.WriteString("### Matching Wiki Sections\n\n")
		for _, h := range hits {
			anchor := ""
			if h.Anchor != "" {
				anchor = "#" + h.Anchor
			}
			b.WriteString(fmt.Sprintf("- **%s — %s** (`%s%s`, %s): %s\n", h.Title, h.Heading, h.Slug, anchor, h.MatchKind, h.Snippet))
		}
		b.WriteString("\n")
	}
	if smart != nil && len(smart.Nodes) > 0 {
		b.WriteString("### Relevant Code Symbols\n\n")
		limit := len(smart.Nodes)
		if limit > 10 {
			limit = 10
		}
		for _, n := range smart.Nodes[:limit] {
			b.WriteString(fmt.Sprintf("- `%s` (`%s`) at `%s:%d`\n", n.ID, n.Kind, n.Path, n.Line))
		}
	}
	return b.String()
}
