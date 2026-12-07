package canvasapi

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

// Mention expansion budgets (Wave 4 backend): every expansion is bounded so a
// chat message with many @mentions cannot blow up prompt size or disk I/O.
const (
	maxMentionTotalRunes  = 6000
	maxMentionFieldRunes  = 800
	maxMentionMatches     = 20
	maxMentionWalkFiles   = 2000
	maxMentionDiffRunes   = 2000
	maxMentionStatLines   = 30
	maxMentionExpandCount = 10
)

// MentionExpandOptions configures server-side @mention expansion.
type MentionExpandOptions struct {
	// RepoPath is the session's active repo (or worktree) directory.
	RepoPath string
	// MaxTotalRunes caps the whole expanded output (<=0 => default).
	MaxTotalRunes int
}

var mentionPattern = regexp.MustCompile(`@(issue|memory|symbol|diff)(?::([A-Za-z0-9_.\-/]+))?`)

// ExpandChatMentions expands rich @mentions server-side with bounded output:
// @issue:<id>, @memory:<id>, @symbol:<name>, @diff. Unknown stores, missing
// repos and lookup failures degrade to a safe inline fallback — expansion
// never errors.
func ExpandChatMentions(ctx context.Context, input string, opts MentionExpandOptions) string {
	if !strings.Contains(input, "@") {
		return input
	}
	maxTotal := opts.MaxTotalRunes
	if maxTotal <= 0 {
		maxTotal = maxMentionTotalRunes
	}
	count := 0
	out := mentionPattern.ReplaceAllStringFunc(input, func(match string) string {
		if count >= maxMentionExpandCount {
			return match
		}
		m := mentionPattern.FindStringSubmatch(match)
		if m == nil {
			return match
		}
		kind, arg := strings.ToLower(m[1]), m[2]
		var expanded string
		switch kind {
		case "issue":
			expanded = expandIssueMention(ctx, opts.RepoPath, arg, match)
		case "memory":
			expanded = expandMemoryMention(ctx, arg, match)
		case "symbol":
			expanded = expandSymbolMention(opts.RepoPath, arg, match)
		case "diff":
			expanded = expandDiffMention(ctx, opts.RepoPath, match)
		default:
			return match
		}
		count++
		return expanded
	})
	if runeLen(out) > maxTotal {
		out = string([]rune(out)[:maxTotal]) + "…"
	}
	return out
}

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	i := 0
	for idx := range s {
		if i == max {
			return s[:idx] + "…"
		}
		i++
	}
	return s
}

func expandIssueMention(ctx context.Context, repoPath, id, fallback string) string {
	id = strings.TrimSpace(id)
	if id == "" || strings.TrimSpace(repoPath) == "" {
		return fallback + " (unavailable: no linked repository)"
	}
	st, err := issuestore.Open(ctx, strings.TrimSpace(repoPath))
	if err != nil {
		return fallback + " (unavailable: " + truncateRunes(firstMentionLine(err.Error()), 120) + ")"
	}
	defer func() {
		_ = st.Close()
	}()
	iss, err := st.Get(ctx, id)
	if err != nil {
		return fallback + " (not found)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[issue %s %q (%s)]", iss.ID, truncateRunes(iss.Title, 160), strings.TrimSpace(iss.Status))
	if body := truncateRunes(iss.Body, maxMentionFieldRunes); body != "" {
		b.WriteString("\n" + body)
	}
	if acc := truncateRunes(iss.Acceptance, maxMentionFieldRunes); acc != "" {
		b.WriteString("\nAcceptance: " + acc)
	}
	return b.String()
}

func expandMemoryMention(ctx context.Context, id, fallback string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return fallback + " (unavailable: empty id)"
	}
	obs, err := memory.Get(ctx, id)
	if err != nil {
		return fallback + " (not found)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[memory %s %q (%s)]", obs.ID, truncateRunes(obs.Title, 160), strings.TrimSpace(obs.Kind))
	if body := truncateRunes(obs.Body, maxMentionFieldRunes); body != "" {
		b.WriteString("\n" + body)
	}
	return b.String()
}

var symbolDeclPattern = regexp.MustCompile(`(?i)^\s*(func\s+(?:\([^)]*\)\s+)?|type\s+|class\s+|const\s+(?:\([^)]*\)\s*)?|def\s+|function\s+)([A-Za-z0-9_.]+)`)

func expandSymbolMention(repoPath, name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fallback
	}
	root := strings.TrimSpace(repoPath)
	if root == "" {
		return fallback + " (unavailable: no linked repository)"
	}
	matches := searchSymbolDecls(root, name, maxMentionMatches)
	if len(matches) == 0 {
		return fallback + " (no declarations found)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[symbol %s: %d match(es)]", name, len(matches))
	for _, m := range matches {
		b.WriteString("\n- " + truncateRunes(m, 200))
	}
	return b.String()
}

// searchSymbolDecls walks the repo (bounded) collecting declaration lines whose
// declared name contains the query (case-insensitive).
func searchSymbolDecls(root, query string, limit int) []string {
	query = strings.ToLower(query)
	var out []string
	files := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		base := d.Name()
		if d.IsDir() {
			if base == ".git" || base == ".fabrik" || base == "node_modules" || base == "vendor" || base == "target" {
				return filepath.SkipDir
			}
			return nil
		}
		if files >= maxMentionWalkFiles || len(out) >= limit {
			return filepath.SkipAll
		}
		switch strings.ToLower(filepath.Ext(base)) {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".java", ".c", ".cpp", ".h", ".cs", ".rb", ".php":
		default:
			return nil
		}
		files++
		raw, err := os.ReadFile(filepath.Clean(path))
		if err != nil || len(raw) > 1<<20 {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for _, line := range strings.Split(string(raw), "\n") {
			if len(out) >= limit {
				return filepath.SkipAll
			}
			m := symbolDeclPattern.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if strings.Contains(strings.ToLower(m[2]), query) {
				out = append(out, fmt.Sprintf("%s: %s", filepath.ToSlash(rel), strings.TrimSpace(line)))
			}
		}
		return nil
	})
	sort.Strings(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func expandDiffMention(ctx context.Context, repoPath, fallback string) string {
	dir := strings.TrimSpace(repoPath)
	if dir == "" {
		return fallback + " (unavailable: no linked repository)"
	}
	stat, err := gitOutput(ctx, dir, "diff", "--stat")
	if err != nil {
		return fallback + " (unavailable: " + truncateRunes(firstMentionLine(err.Error()), 120) + ")"
	}
	stat = strings.TrimSpace(stat)
	if stat == "" {
		return "[diff: working tree clean]"
	}
	lines := strings.Split(stat, "\n")
	if len(lines) > maxMentionStatLines {
		lines = append(lines[:maxMentionStatLines], fmt.Sprintf("… (%d more files)", len(strings.Split(stat, "\n"))-maxMentionStatLines))
		stat = strings.Join(lines, "\n")
	}
	diff, err := gitOutput(ctx, dir, "diff", "--", ".", ":!.fabrik")
	if err != nil {
		return "[diff]\n" + stat
	}
	diff = truncateRunes(strings.TrimSpace(diff), maxMentionDiffRunes)
	var b strings.Builder
	b.WriteString("[diff]\n" + stat)
	if diff != "" {
		b.WriteString("\n\n" + diff)
	}
	return b.String()
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	//nolint:gosec // git binary with fixed diff args; dir comes from session records.
	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = dir
	raw, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(raw)), err
}

func firstMentionLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
