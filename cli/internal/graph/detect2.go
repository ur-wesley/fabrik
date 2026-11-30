package graph

import (
	"context"
	"errors"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// DetectChanges implements `graph detect-changes [--ref HEAD]` (spec 4.5):
// git diff hunks -> touched symbols (line overlap) -> containing processes
// + communities. Output files/symbols/processes triple, stable-sorted.
// Unindexed repo names `graph build` instead of returning silent empty.
func (d *DB) DetectChanges(ctx context.Context, ref string, opts ReadOpts) (DetectChangesResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return DetectChangesResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return DetectChangesResult{}, err
	}
	ranges, files, err := d.gitDiffRanges(ctx, ref)
	if err != nil {
		return DetectChangesResult{}, err
	}
	symIDs := d.diffSymIDs(ctx, files, ranges)
	syms, procs, comms, envEdges := d.detectEnvelopes(ctx, symIDs)
	sortDetectEnvelopes(procs, comms, envEdges)
	res := DetectChangesResult{
		Ref:   ref,
		Nodes: syms,
		Edges: edgeTuples(envEdges),
		Extra: DetectExtra{
			Files: files, Symbols: syms, Processes: procs, Communities: comms,
			StaleWarn: d.staleFlag(ctx),
		},
		Budget: TrimBudget{Asked: budget, UsedEst: len(syms) * 16, Trimmed: false},
	}
	d.logRead(ctx, "detect-changes", ref, sinceMS(start), len(syms))
	return res, nil
}

func (d *DB) gitDiffRanges(ctx context.Context, ref string) (map[string][]int, []string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	out, err := gitDiffOutput(ctx, d.Repo, ref)
	if err != nil {
		return nil, nil, err
	}
	ranges := parseGitDiffHunks(string(out))
	files := make([]string, 0, len(ranges))
	for f := range ranges {
		files = append(files, f)
	}
	sort.Strings(files)
	return ranges, files, nil
}

func gitDiffOutput(ctx context.Context, repo, ref string) ([]byte, error) {
	args := []string{"diff", "-U0"}
	if ref != "HEAD" {
		args = append(args, ref)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	iexec.HideWindow(cmd)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, err
		}
		return nil, err
	}
	return out, nil
}

func (d *DB) diffSymIDs(
	ctx context.Context, files []string, ranges map[string][]int,
) []string {
	seenSym := map[string]bool{}
	var symIDs []string
	for _, file := range files {
		for _, line := range ranges[file] {
			sid := d.symbolAtLine(ctx, file, line)
			if sid != "" && !seenSym[sid] {
				seenSym[sid] = true
				symIDs = append(symIDs, sid)
			}
		}
	}
	sort.Strings(symIDs)
	return symIDs
}

func (d *DB) detectEnvelopes(
	ctx context.Context, symIDs []string,
) ([]CompactNode, []DetectProcess, []DetectCommunity, []Edge) {
	var syms []CompactNode
	procSeen := map[string]bool{}
	var procs []DetectProcess
	commSeen := map[int]bool{}
	var comms []DetectCommunity
	edgeSeen := map[string]bool{}
	var envEdges []Edge
	for _, sid := range symIDs {
		n, err := d.loadNode(ctx, sid)
		if err != nil {
			continue
		}
		syms = append(syms, compactNode(n))
		procs = appendDetectProcs(ctx, d, sid, procSeen, procs)
		comms = appendDetectCommunity(ctx, d, n, commSeen, comms)
		envEdges = appendDetectEdges(ctx, d, sid, edgeSeen, envEdges)
	}
	return emptyToSlice(syms), emptyToSlice(procs), emptyToSlice(comms), envEdges
}

func appendDetectProcs(
	ctx context.Context, d *DB, sid string, procSeen map[string]bool, procs []DetectProcess,
) []DetectProcess {
	for _, p := range detectProcsForNode(ctx, d, sid) {
		if !procSeen[p.ID] {
			procSeen[p.ID] = true
			procs = append(procs, p)
		}
	}
	return procs
}

func appendDetectCommunity(
	ctx context.Context, d *DB, n Node, commSeen map[int]bool, comms []DetectCommunity,
) []DetectCommunity {
	if n.Community == 0 || commSeen[n.Community] {
		return comms
	}
	commSeen[n.Community] = true
	var label string
	if err := d.sql.QueryRowContext(ctx,
		`SELECT label FROM communities WHERE id = ?`, n.Community).Scan(&label); err != nil {
		label = ""
	}
	return append(comms, DetectCommunity{ID: n.Community, Label: label})
}

func appendDetectEdges(
	ctx context.Context, d *DB, sid string, edgeSeen map[string]bool, envEdges []Edge,
) []Edge {
	rows, rerr := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
		WHERE (src = ? OR dst = ?) AND kind IN ('calls','references','member')`, sid, sid)
	if rerr != nil {
		return envEdges
	}
	defer closeRows(rows)
	for rows.Next() {
		var e Edge
		if serr := rows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); serr != nil {
			break
		}
		key := e.Src + "|" + e.Dst + "|" + e.Kind
		if !edgeSeen[key] {
			edgeSeen[key] = true
			envEdges = append(envEdges, e)
		}
	}
	if rerr := rows.Err(); rerr != nil {
		return envEdges
	}
	return envEdges
}

func sortDetectEnvelopes(procs []DetectProcess, comms []DetectCommunity, envEdges []Edge) {
	sort.Slice(procs, func(i, j int) bool { return procs[i].ID < procs[j].ID })
	sort.Slice(comms, func(i, j int) bool { return comms[i].ID < comms[j].ID })
	sort.Slice(envEdges, func(i, j int) bool {
		if envEdges[i].Src != envEdges[j].Src {
			return envEdges[i].Src < envEdges[j].Src
		}
		return envEdges[i].Dst < envEdges[j].Dst
	})
}

func emptyToSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// parseGitDiffHunks maps "+++ b/<file>" hunks to changed start lines.
func parseGitDiffHunks(diff string) map[string][]int {
	out := map[string][]int{}
	var file string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ b/") {
			file = strings.TrimPrefix(line, "+++ b/")
			continue
		}
		if !strings.HasPrefix(line, "@@") || file == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		// New-file side (parts[2], "+start[,count]"): the working-tree line
		// numbers, matching the freshly built graph. parts[1] is the old
		// (HEAD) side and must not be used here.
		seg := strings.TrimPrefix(parts[2], "+")
		if i := strings.Index(seg, ","); i >= 0 {
			seg = seg[:i]
		}
		start, err := strconv.Atoi(seg)
		if err != nil {
			continue
		}
		out[file] = append(out[file], start)
	}
	return out
}

// symbolAtLine returns the symbol owning a diff line in file: prefer the most
// specific symbol whose [line,endline] contains the line, falling back to the
// nearest symbol at-or-above. Endline <= 0 means unknown extent (contains).
func (d *DB) symbolAtLine(ctx context.Context, file string, line int) string {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, line, endline FROM nodes WHERE kind != 'file' AND path = ? ORDER BY line DESC, id ASC`, file)
	if err != nil {
		return ""
	}
	var best string
	var fallback string
	defer closeRows(rows)
	for rows.Next() {
		var id string
		var ln, end int
		if err := rows.Scan(&id, &ln, &end); err != nil {
			return ""
		}
		if ln < 1 {
			continue
		}
		if ln > line {
			continue
		}
		// First candidate in line-DESC order containing the diff line wins:
		// rows are ordered by line DESC, so the innermost (deepest start)
		// symbol containing the line comes first.
		if end <= 0 || end >= line {
			best = id
			break
		}
		if fallback == "" {
			fallback = id
		}
	}
	if err := rows.Err(); err != nil {
		return ""
	}
	if best != "" {
		return best
	}
	return fallback
}
