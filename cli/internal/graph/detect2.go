package graph

import (
	"context"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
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
	if ref == "" {
		ref = "HEAD"
	}
	args := []string{"diff", "-U0"}
	if ref != "HEAD" {
		args = append(args, ref)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = d.Repo
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return DetectChangesResult{}, err
		}
		return DetectChangesResult{}, err
	}
	ranges := parseGitDiffHunks(string(out))
	var files []string
	for f := range ranges {
		files = append(files, f)
	}
	sort.Strings(files)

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
		for _, p := range detectProcsForNode(ctx, d, sid) {
			if !procSeen[p.ID] {
				procSeen[p.ID] = true
				procs = append(procs, p)
			}
		}
		if n.Community != 0 && !commSeen[n.Community] {
			commSeen[n.Community] = true
			var label string
			_ = d.sql.QueryRowContext(ctx,
				`SELECT label FROM communities WHERE id = ?`, n.Community).Scan(&label)
			comms = append(comms, DetectCommunity{ID: n.Community, Label: label})
		}
		// One-hop callers/callees join the envelope for context.
		rows, rerr := d.sql.QueryContext(ctx, `
			SELECT src, dst, kind, confidence, weight, candidates, line FROM edges
			WHERE (src = ? OR dst = ?) AND kind IN ('calls','references','member')`, sid, sid)
		if rerr != nil {
			continue
		}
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
		rows.Close()
	}
	if syms == nil {
		syms = []CompactNode{}
	}
	if procs == nil {
		procs = []DetectProcess{}
	}
	if comms == nil {
		comms = []DetectCommunity{}
	}
	sort.Slice(procs, func(i, j int) bool { return procs[i].ID < procs[j].ID })
	sort.Slice(comms, func(i, j int) bool { return comms[i].ID < comms[j].ID })
	sort.Slice(envEdges, func(i, j int) bool {
		if envEdges[i].Src != envEdges[j].Src {
			return envEdges[i].Src < envEdges[j].Src
		}
		return envEdges[i].Dst < envEdges[j].Dst
	})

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
	defer rows.Close()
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
	_ = rows.Err()
	if best != "" {
		return best
	}
	return fallback
}
