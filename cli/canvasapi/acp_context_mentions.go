package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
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

var mentionPattern = regexp.MustCompile(`(?i)(?:^|[^\w@])@(issue|memory|symbol|diff)\b(?::([A-Za-z0-9_.\-/]*))?`)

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
		prefix := match[:strings.IndexByte(match, '@')]
		match = strings.TrimPrefix(match, prefix)
		suffix := match[len(strings.TrimRight(match, ".")):]
		match = strings.TrimSuffix(match, suffix)
		kind, arg := strings.ToLower(m[1]), strings.TrimRight(m[2], ".")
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
		return prefix + expanded + suffix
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
	if id == "" {
		return fallback + " (missing ticket id)"
	}
	if strings.TrimSpace(repoPath) == "" {
		return fallback + " (unavailable: no linked repository)"
	}
	root, ok := store.RepoRootContext(ctx, repoPath)
	if !ok {
		return fallback + " (unavailable: no Fabrik issue store)"
	}
	st, err := issuestore.Open(ctx, root)
	if err != nil {
		return fallback + " (unavailable: " + truncateRunes(firstMentionLine(err.Error()), 120) + ")"
	}
	defer func() {
		if cerr := st.Close(); cerr != nil {
			log.Printf("canvasapi: close linked issue store: %v", cerr)
		}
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

var symbolDeclPattern = regexp.MustCompile(
	`(?i)^\s*(func\s+(?:\([^)]*\)\s+)?|type\s+|class\s+|const\s+(?:\([^)]*\)\s*)?|def\s+|function\s+)` +
		`([A-Za-z0-9_.]+)`)

func expandSymbolMention(repoPath, name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fallback + " (missing symbol name)"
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
// declared name contains the query (case-insensitive). The scan is best-effort:
// unreadable entries are skipped, and a walk failure keeps what was found.
func searchSymbolDecls(root, query string, limit int) []string {
	rootDir := filepath.Clean(strings.TrimSpace(root))
	query = strings.ToLower(query)
	// Every read is scoped to the linked repository root, so a symlinked file
	// inside the tree cannot redirect the scan outside it.
	rootFS, err := os.OpenRoot(rootDir)
	if err != nil {
		log.Printf("canvasapi: open mention scan root %s: %v", rootDir, err)
		return nil
	}
	defer func() {
		if cerr := rootFS.Close(); cerr != nil {
			log.Printf("canvasapi: close mention scan root: %v", cerr)
		}
	}()
	scan := symbolScanner{root: rootDir, rootFS: rootFS, query: query, limit: limit}
	scan.walk()
	sort.Strings(scan.out)
	if len(scan.out) > limit {
		scan.out = scan.out[:limit]
	}
	return scan.out
}

// symbolScanner accumulates declaration lines for one mention expansion.
type symbolScanner struct {
	rootFS *os.Root
	root   string
	query  string
	out    []string
	files  int
	limit  int
}

// walk runs the bounded directory walk. Errors are logged, never returned: a
// mention expansion degrades to the matches found so far.
func (s *symbolScanner) walk() {
	if err := filepath.WalkDir(s.root, s.visit); err != nil && !errors.Is(err, fs.SkipAll) {
		log.Printf("canvasapi: scan mentions under %s: %v", s.root, err)
	}
}

func (s *symbolScanner) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return nil //nolint:nilerr // an unreadable entry must not abort the scan.
	}
	base := d.Name()
	if d.IsDir() {
		if isMentionScanSkippedDir(base) {
			return filepath.SkipDir
		}
		return nil
	}
	if s.files >= maxMentionWalkFiles || len(s.out) >= s.limit {
		return filepath.SkipAll
	}
	if !isMentionScanSource(base) {
		return nil
	}
	s.files++
	rel, rerr := filepath.Rel(s.root, path)
	if rerr != nil {
		log.Printf("canvasapi: resolve mention path %s: %v", path, rerr)
		return nil
	}
	raw, rferr := s.rootFS.ReadFile(rel)
	if rferr != nil || len(raw) > 1<<20 {
		return nil //nolint:nilerr // unreadable or oversized files are skipped, not fatal.
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if len(s.out) >= s.limit {
			return filepath.SkipAll
		}
		m := symbolDeclPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if strings.Contains(strings.ToLower(m[2]), s.query) {
			s.out = append(s.out, fmt.Sprintf("%s: %s", filepath.ToSlash(rel), strings.TrimSpace(line)))
		}
	}
	return nil
}

// isMentionScanSkippedDir reports whether a directory name is never scanned.
func isMentionScanSkippedDir(base string) bool {
	switch base {
	case ".git", ".fabrik", "node_modules", "vendor", "target":
		return true
	default:
		return false
	}
}

// isMentionScanSource reports whether a file extension can declare symbols.
func isMentionScanSource(base string) bool {
	switch strings.ToLower(filepath.Ext(base)) {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".java", ".c", ".cpp", ".h", ".cs", ".rb", ".php":
		return true
	default:
		return false
	}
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
		more := len(strings.Split(stat, "\n")) - maxMentionStatLines
		lines = append(lines[:maxMentionStatLines], fmt.Sprintf("… (%d more files)", more))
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
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	iexec.ConfigureProcessTree(cmd)
	cmd.Env = iexec.MergeEnv(os.Environ(), []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never"})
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
