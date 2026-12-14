package graph

import (
	"context"
	"sort"
	"time"
)

type smartCand struct {
	id    string
	why   string
	rank  float64
	pr    float64
	depth int
	fuzzy bool
}

type smartFullNode struct {
	c    *smartCand
	proc string
	n    Node
}

type smartGroupKey struct {
	proc string
	comm int
}

type smartSortedGroup struct {
	key   smartGroupKey
	mems  []smartFullNode
	seeds int
	maxPR float64
}

// Smart implements `graph smart <question>` (spec 4.1): the one-call answer.
// Pipeline: FTS BM25 seeds (40) + trigram fuzzy (10) + exact-name boost ->
// 1-hop call/reference expansion (weight >= 0.5) -> group by process then
// community -> rank groups -> trim to budget. God-nodes are excluded from
// grouping unless directly matched (section 4.9).
func (d *DB) Smart(ctx context.Context, question string, opts ReadOpts) (SmartResult, error) {
	start := time.Now()
	budget, maxNodes := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return SmartResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return SmartResult{}, err
	}
	seeds, err := d.SearchSeeds(ctx, question, ftsSeedLimit+fuzzySeedLimit)
	if err != nil {
		return SmartResult{}, err
	}
	seen, err := d.expandSmartSeeds(ctx, seeds)
	if err != nil {
		return SmartResult{}, err
	}
	all := d.loadSmartNodes(ctx, seeds, seen)
	sortSmartNodes(all)
	keptAll, keepIDs, trimBudget := trimSmartNodes(all, budget, maxNodes)
	// Processes are only needed for the kept nodes: fetch them in one
	// batched lookup after trimming instead of per candidate.
	d.assignSmartProcesses(ctx, keptAll)
	edgeList, err := d.edgesAmong(ctx, keepIDs)
	if err != nil {
		return SmartResult{}, err
	}
	outGroups, outNodes := d.groupSmartNodes(ctx, keptAll)
	var snippets map[string]string
	if opts.Snip {
		snippets = d.collectSnippets(ctx, outNodes)
	}
	res := SmartResult{
		Q:      question,
		Nodes:  outNodes,
		Edges:  edgeTuples(edgeList),
		Extra:  SmartExtra{Groups: outGroups, Snippets: snippets, StaleWarn: d.staleFlag(ctx)},
		Budget: trimBudget,
	}
	d.logRead(ctx, "smart", question, sinceMS(start), len(outNodes))
	return res, nil
}

func (d *DB) expandSmartSeeds(ctx context.Context, seeds []Seed) (map[string]*smartCand, error) {
	seen := make(map[string]*smartCand, len(seeds))
	for i, s := range seeds {
		if _, ok := seen[s.ID]; !ok {
			seen[s.ID] = &smartCand{id: s.ID, fuzzy: s.Fuzzy, rank: float64(len(seeds) - i), why: "seed"}
		}
	}
	for _, s := range seeds {
		rows, err := d.sql.QueryContext(ctx, `
			SELECT src, dst, kind FROM edges
			WHERE (src = ? OR dst = ?) AND kind IN ('calls','references','member') AND weight >= 0.5`, s.ID, s.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var src, dst, kind string
			if err := rows.Scan(&src, &dst, &kind); err != nil {
				closeRows(rows)
				return nil, err
			}
			other, why := smartExpansionReason(s.ID, src, dst, kind)
			if other != "" && seen[other] == nil {
				seen[other] = &smartCand{id: other, why: why, depth: 1}
			}
		}
		if err := rows.Err(); err != nil {
			closeRows(rows)
			return nil, err
		}
		closeRows(rows)
	}
	return seen, nil
}

func smartExpansionReason(seedID, src, dst, kind string) (other, why string) {
	if src == seedID {
		switch kind {
		case "references":
			return dst, "ref"
		case "member":
			return dst, "member"
		default:
			return dst, "calls-seed"
		}
	}
	switch kind {
	case "references":
		return src, "ref-by-seed"
	case "member":
		return src, "member-of-seed"
	default:
		return src, "called-by-seed"
	}
}

func (d *DB) loadSmartNodes(ctx context.Context, seeds []Seed, seen map[string]*smartCand) []smartFullNode {
	seedSet := make(map[string]bool, len(seeds))
	for _, s := range seeds {
		seedSet[s.ID] = true
	}
	var all []smartFullNode
	for _, c := range seen {
		n, err := d.loadNode(ctx, c.id)
		if err != nil || n.Kind == "file" || (n.Godnode == 1 && !seedSet[c.id]) {
			continue
		}
		// loadNode already carries pagerank: no second point lookup needed.
		c.pr = n.Pagerank
		all = append(all, smartFullNode{n: n, c: c})
	}
	return all
}

// assignSmartProcesses fills each kept node's owning process id with one
// batched process_members lookup (idx_process_members_node).
func (d *DB) assignSmartProcesses(ctx context.Context, kept []smartFullNode) {
	if len(kept) == 0 {
		return
	}
	ids := make([]string, len(kept))
	for i := range kept {
		ids[i] = kept[i].n.ID
	}
	first := d.firstProcIDs(ctx, ids)
	for i := range kept {
		kept[i].proc = first[kept[i].n.ID]
	}
}

// firstProcIDs maps node id -> lexicographically first owning process id.
func (d *DB) firstProcIDs(ctx context.Context, ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	for _, batch := range chunkStrings(ids, 900) {
		ph, args := inClauseArgs(batch)
		//nolint:gosec // G202: ph is a generated placeholder list.
		rows, err := d.sql.QueryContext(ctx, `
			SELECT m.node_id, p.id FROM process_members m
			JOIN processes p ON p.id = m.process_id
			WHERE m.node_id IN (`+ph+`) ORDER BY m.node_id, p.id`, args...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var node, pid string
			if scanErr := rows.Scan(&node, &pid); scanErr != nil {
				break
			}
			if _, ok := out[node]; !ok {
				out[node] = pid
			}
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			closeRows(rows)
			continue
		}
		closeRows(rows)
	}
	return out
}

func sortSmartNodes(nodes []smartFullNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		si, sj := smartSeedOrder(nodes[i].c), smartSeedOrder(nodes[j].c)
		if si != sj {
			return si < sj
		}
		if si == 0 {
			return nodes[i].c.rank > nodes[j].c.rank
		}
		if nodes[i].c.pr != nodes[j].c.pr {
			return nodes[i].c.pr > nodes[j].c.pr
		}
		return nodes[i].n.ID < nodes[j].n.ID
	})
}

func smartSeedOrder(c *smartCand) int {
	if c.why == "seed" {
		return 0
	}
	return 1
}

func trimSmartNodes(all []smartFullNode, budget, maxNodes int) ([]smartFullNode, []string, TrimBudget) {
	tn := make([]TrimNode, len(all))
	for i, f := range all {
		score := f.c.pr*1e6 + f.c.rank
		tn[i] = TrimNode{
			ID: f.n.ID, Bytes: len(f.n.Signature) + len(f.n.Doc) + 64,
			Fuzzy: f.c.fuzzy, Score: score, Depth: f.c.depth,
		}
	}
	kept, b := TrimNodes(tn, budget, maxNodes)
	keepSet := make(map[string]bool, len(kept))
	for _, k := range kept {
		keepSet[k.ID] = true
	}
	var keptAll []smartFullNode
	var keepIDs []string
	for _, f := range all {
		if keepSet[f.n.ID] {
			keptAll = append(keptAll, f)
			keepIDs = append(keepIDs, f.n.ID)
		}
	}
	return keptAll, keepIDs, b
}

func (d *DB) groupSmartNodes(ctx context.Context, keptAll []smartFullNode) ([]SmartGroup, []CompactNode) {
	groups := map[smartGroupKey][]smartFullNode{}
	for _, f := range keptAll {
		k := smartGroupKey{f.proc, f.n.Community}
		groups[k] = append(groups[k], f)
	}
	gs := sortSmartGroups(groups)
	commLabel := d.loadCommunityLabels(ctx, gs)
	outGroups := make([]SmartGroup, 0, len(gs))
	outNodes := []CompactNode{}
	seenIDs := map[string]bool{}
	for _, g := range gs {
		sortSmartNodes(g.mems)
		sg := SmartGroup{Community: SmartCommunity{ID: g.key.comm, Label: commLabel[g.key.comm]}}
		if g.key.proc != "" {
			var kind, label string
			if err := d.sql.QueryRowContext(ctx,
				`SELECT kind, label FROM processes WHERE id = ?`, g.key.proc).Scan(&kind, &label); err != nil {
				kind, label = "", ""
			}
			sg.Process = &SmartProcess{ID: g.key.proc, Kind: kind, Label: label}
		}
		for _, f := range g.mems {
			sg.Nodes = append(sg.Nodes, SmartNode{
				ID: f.n.ID, Kind: f.n.Kind, Path: f.n.Path, Line: f.n.Line,
				Sig: truncSig(f.n.Signature), Why: f.c.why, PR: round3(f.c.pr), Community: f.n.Community,
			})
			if !seenIDs[f.n.ID] {
				seenIDs[f.n.ID] = true
				outNodes = append(outNodes, compactNode(f.n))
			}
		}
		outGroups = append(outGroups, sg)
	}
	return outGroups, outNodes
}

func sortSmartGroups(groups map[smartGroupKey][]smartFullNode) []smartSortedGroup {
	gs := make([]smartSortedGroup, 0, len(groups))
	for k, mems := range groups {
		seedsN, maxPR := 0, 0.0
		for _, f := range mems {
			if f.c.why == "seed" {
				seedsN++
			}
			if f.c.pr > maxPR {
				maxPR = f.c.pr
			}
		}
		gs = append(gs, smartSortedGroup{key: k, seeds: seedsN, maxPR: maxPR, mems: mems})
	}
	sort.Slice(gs, func(i, j int) bool {
		if gs[i].seeds != gs[j].seeds {
			return gs[i].seeds > gs[j].seeds
		}
		if gs[i].maxPR != gs[j].maxPR {
			return gs[i].maxPR > gs[j].maxPR
		}
		if gs[i].key.proc != gs[j].key.proc {
			return gs[i].key.proc < gs[j].key.proc
		}
		return gs[i].key.comm < gs[j].key.comm
	})
	return gs
}

func (d *DB) loadCommunityLabels(ctx context.Context, gs []smartSortedGroup) map[int]string {
	commLabel := map[int]string{}
	for _, g := range gs {
		if g.key.comm == 0 {
			continue
		}
		if _, ok := commLabel[g.key.comm]; !ok {
			var label string
			if err := d.sql.QueryRowContext(ctx,
				`SELECT label FROM communities WHERE id = ?`, g.key.comm).Scan(&label); err != nil {
				label = ""
			}
			commLabel[g.key.comm] = label
		}
	}
	return commLabel
}

func truncSig(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

func round3(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}
