package graph

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
)

type nodeCommInfo struct {
	name string
	kind string
	path string
	pr   float64
	god  int
}

type finCommunity struct {
	label    string
	god      string
	members  []string
	cohesion float64
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var communityFlowKinds = []struct {
	kind string
	w    float64
}{
	{"calls", 1.0},
	{"imports", 1.0},
	{"references", 1.0},
	{"member", 1.0},
	{"contains", 0.25},
	{"inherits", 0.75},
	{"implements", 0.75},
}

// detectCommunities runs pure-Go single-level Louvain (modularity,
// weighted) over rank-flow edges, splits any community holding more
// than 25% of all symbols by re-running Louvain on its induced subgraph
// (Graphify split rule), and persists nodes.community + communities rows.
func (d *DB) detectCommunities(ctx context.Context) error {
	infos, ids, totalSymbols, err := d.loadCommunityNodes(ctx)
	if err != nil || len(ids) == 0 {
		return err
	}
	cg := d.louvainGraph(ctx, ids)
	part := louvainMultilevel(cg)
	isSymbol := map[string]bool{}
	for _, id := range ids {
		isSymbol[id] = infos[id].kind != "file"
	}
	part = splitOversize(part, cg, isSymbol, totalSymbols)
	part = attachOrphanSymbols(ctx, d, part, ids, infos)
	fins := buildFinalCommunities(ids, part, cg, infos)
	return d.persistCommunities(ctx, fins)
}

func (d *DB) loadCommunityNodes(ctx context.Context) (map[string]nodeCommInfo, []string, int, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, name, kind, path, pagerank, godnode FROM nodes ORDER BY id`)
	if err != nil {
		return nil, nil, 0, err
	}
	defer closeRows(rows)
	infos := map[string]nodeCommInfo{}
	var ids []string
	totalSymbols := 0
	for rows.Next() {
		var id string
		var in nodeCommInfo
		if err := rows.Scan(&id, &in.name, &in.kind, &in.path, &in.pr, &in.god); err != nil {
			return nil, nil, 0, err
		}
		infos[id] = in
		ids = append(ids, id)
		if in.kind != "file" {
			totalSymbols++
		}
	}
	return infos, ids, totalSymbols, rows.Err()
}

func buildFinalCommunities(
	ids []string, part map[string]int, cg communityGraph, infos map[string]nodeCommInfo,
) []finCommunity {
	groups := map[int][]string{}
	for _, id := range ids {
		groups[part[id]] = append(groups[part[id]], id)
	}
	fins := make([]finCommunity, 0, len(groups))
	for _, members := range groups {
		sort.Strings(members)
		cohesion := communityCohesion(members, cg)
		best, god := communityLeaders(members, infos)
		label := communityLabel(members, infos, best)
		fins = append(fins, finCommunity{members: members, label: label, cohesion: cohesion, god: god})
	}
	sort.Slice(fins, func(i, j int) bool {
		if fins[i].label != fins[j].label {
			return fins[i].label < fins[j].label
		}
		return fins[i].members[0] < fins[j].members[0]
	})
	disambiguateCommunityLabels(fins, infos)
	sort.Slice(fins, func(i, j int) bool {
		if fins[i].label != fins[j].label {
			return fins[i].label < fins[j].label
		}
		return fins[i].members[0] < fins[j].members[0]
	})
	return fins
}

func disambiguateCommunityLabels(fins []finCommunity, infos map[string]nodeCommInfo) {
	counts := map[string]int{}
	for _, f := range fins {
		counts[f.label]++
	}
	used := map[string]bool{}
	for i := range fins {
		base := fins[i].label
		if counts[base] <= 1 {
			used[base] = true
			continue
		}
		if alt := bestDistinctiveSymbol(fins[i].members, infos); alt != "" && !strings.HasSuffix(base, " · "+alt) {
			candidate := base + " · " + alt
			if !used[candidate] {
				fins[i].label = candidate
				used[candidate] = true
				continue
			}
		}
		n := 2
		for {
			candidate := fmt.Sprintf("%s #%d", base, n)
			if !used[candidate] {
				fins[i].label = candidate
				used[candidate] = true
				break
			}
			n++
		}
	}
}

func communityCohesion(members []string, cg communityGraph) float64 {
	internal, external := 0.0, 0.0
	inSet := map[string]bool{}
	for _, u := range members {
		inSet[u] = true
	}
	for _, u := range members {
		for v, w := range cg.adj[u] {
			if inSet[v] {
				internal += w
			} else {
				external += w
			}
		}
		internal += 2 * cg.loop[u]
	}
	// cg.adj stores each undirected pair twice (both directions).
	internal /= 2
	if internal+external > 0 {
		return internal / (internal + external)
	}
	return 0
}

func communityLeaders(members []string, infos map[string]nodeCommInfo) (best, god string) {
	best = members[0]
	for _, u := range members[1:] {
		if infos[u].pr > infos[best].pr || (infos[u].pr == infos[best].pr && u < best) {
			best = u
		}
	}
	for _, u := range members {
		if infos[u].god == 1 {
			if god == "" || infos[u].pr > infos[god].pr || (infos[u].pr == infos[god].pr && u < god) {
				god = u
			}
		}
	}
	return best, god
}

func (d *DB) persistCommunities(ctx context.Context, fins []finCommunity) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	upd, err := tx.PrepareContext(ctx, `UPDATE nodes SET community = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer closeStmt(upd)
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM communities`); execErr != nil {
		return execErr
	}
	ins, err := tx.PrepareContext(ctx, `
		INSERT INTO communities (id, label, size, cohesion, godnode_id) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(ins)
	for i, f := range fins {
		cid := i + 1
		for _, u := range f.members {
			if _, err := upd.ExecContext(ctx, cid, u); err != nil {
				return err
			}
		}
		if _, err := ins.ExecContext(ctx, cid, f.label, len(f.members), f.cohesion, f.god); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// louvainGraph loads the undirected community-flow adjacency for Louvain.
func (d *DB) louvainGraph(ctx context.Context, ids []string) communityGraph {
	cg := newCommunityGraph(ids)
	kinds := make([]string, len(communityFlowKinds))
	kindW := make(map[string]float64, len(communityFlowKinds))
	for i, e := range communityFlowKinds {
		kinds[i] = e.kind
		kindW[e.kind] = e.w
	}
	ph, args := inClauseArgs(kinds)
	//nolint:gosec // G202: ph is a generated placeholder list.
	erows, err := d.sql.QueryContext(ctx, `SELECT src, dst, kind, weight FROM edges WHERE kind IN (`+ph+`)`, args...)
	if err != nil {
		return cg
	}
	defer closeRows(erows)
	for erows.Next() {
		var src, dst, kind string
		var w float64
		if err := erows.Scan(&src, &dst, &kind, &w); err != nil {
			return newCommunityGraph(ids)
		}
		w *= kindW[kind]
		if w <= 0 {
			w = kindW[kind]
		}
		cg.addEdge(src, dst, w)
	}
	if err := erows.Err(); err != nil {
		return newCommunityGraph(ids)
	}
	return cg
}

func attachOrphanSymbols(
	ctx context.Context, d *DB, part map[string]int, ids []string, infos map[string]nodeCommInfo,
) map[string]int {
	if len(part) == 0 {
		return part
	}
	symsIn := map[int]int{}
	for _, id := range ids {
		if infos[id].kind != "file" {
			symsIn[part[id]]++
		}
	}
	fileOf := map[string]string{}
	rows, err := d.sql.QueryContext(ctx, `SELECT src, dst FROM edges WHERE kind = 'contains'`)
	if err != nil {
		return part
	}
	defer closeRows(rows)
	for rows.Next() {
		var src, dst string
		if err := rows.Scan(&src, &dst); err != nil {
			return part
		}
		fileOf[dst] = src
	}
	if err := rows.Err(); err != nil {
		return part
	}
	out := make(map[string]int, len(part))
	for id, c := range part {
		out[id] = c
	}
	for _, id := range ids {
		if infos[id].kind == "file" || symsIn[part[id]] != 1 {
			continue
		}
		f := fileOf[id]
		if f == "" {
			continue
		}
		if fc, ok := part[f]; ok && fc != part[id] {
			out[id] = fc
		}
	}
	return renumberPart(out)
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var dirNoiseSegments = map[string]bool{
	"src": true, "internal": true, "lib": true, "pkg": true,
	"app": true, "features": true, "components": true, "modules": true,
	"utils": true, "helpers": true, "shared": true,
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var genericHubNames = map[string]bool{
	"error": true, "new": true, "open": true, "close": true, "init": true,
	"main": true, "run": true, "start": true, "stop": true, "build": true,
	"read": true, "write": true, "get": true, "set": true, "list": true,
	"add": true, "delete": true, "remove": true, "update": true, "create": true,
	"parse": true, "format": true, "render": true, "load": true, "save": true,
	"reset": true, "clear": true, "status": true, "state": true, "config": true,
	"default": true, "handler": true, "handle": true, "process": true, "execute": true,
	"string": true, "strings": true, "value": true, "values": true, "type": true,
	"name": true, "index": true, "item": true, "items": true, "count": true,
	"max": true, "min": true, "len": true, "mu": true, "lock": true,
	"ctx": true, "context": true, "test": true, "background": true,
	"splitprops": true, "creatememo": true, "createsignal": true,
	"createeffect": true, "onmount": true, "oncleanup": true, "haswindow": true,
	"path": true, "file": true, "dir": true, "root": true,
	"app": true, "view": true, "panel": true, "card": true, "button": true, "dialog": true,
}

func isDistinctiveHub(name string) bool {
	clean := strings.TrimSpace(name)
	if len([]rune(clean)) <= 2 {
		return false
	}
	return !genericHubNames[strings.ToLower(clean)]
}

func shortDirLabel(dir string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(dir), "\\", "/")
	norm = strings.Trim(norm, "/")
	if norm == "" || norm == "." {
		return ""
	}
	parts := strings.Split(norm, "/")
	var meaningful []string
	var raw []string
	for _, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		raw = append(raw, seg)
		if !dirNoiseSegments[strings.ToLower(seg)] {
			meaningful = append(meaningful, seg)
		}
	}
	if len(meaningful) == 0 {
		meaningful = raw
	}
	if len(meaningful) > 2 {
		meaningful = meaningful[len(meaningful)-2:]
	}
	return strings.Join(meaningful, "/")
}

func dominantDir(members []string, infos map[string]nodeCommInfo) string {
	dirCounts := map[string]int{}
	for _, u := range members {
		if infos[u].kind == "file" || infos[u].path == "" {
			continue
		}
		slash := strings.ReplaceAll(strings.TrimSpace(infos[u].path), "\\", "/")
		d := path.Dir(slash)
		if d == "." {
			d = ""
		}
		dirCounts[d]++
	}
	dir := ""
	bestCount := 0
	dirs := make([]string, 0, len(dirCounts))
	for d, n := range dirCounts {
		dirs = append(dirs, d)
		if n > bestCount || (n == bestCount && d < dir) {
			bestCount = n
			dir = d
		}
	}
	if dir == "" && len(dirs) > 0 {
		sort.Strings(dirs)
		dir = dirs[0]
	}
	return dir
}

func bestDistinctiveSymbol(members []string, infos map[string]nodeCommInfo) string {
	bestID := ""
	bestPR := -1.0
	for _, u := range members {
		in := infos[u]
		if in.kind == "file" || !isDistinctiveHub(in.name) {
			continue
		}
		if bestID == "" || in.pr > bestPR || (in.pr == bestPR && u < bestID) {
			bestID = u
			bestPR = in.pr
		}
	}
	return strings.TrimSpace(infos[bestID].name)
}

func communityLabel(members []string, infos map[string]nodeCommInfo, best string) string {
	short := shortDirLabel(dominantDir(members, infos))
	hub := strings.TrimSpace(infos[best].name)
	if hub == "" {
		hub = best
	}
	if short == "" {
		return hub
	}
	if isDistinctiveHub(hub) && !strings.EqualFold(short, hub) {
		return short + " · " + hub
	}
	return short
}
