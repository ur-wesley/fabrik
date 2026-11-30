package graph

import (
	"context"
	"strings"
	"time"
)

type SnapshotNode struct {
	ID   string  `json:"id"`
	Name string  `json:"name,omitempty"`
	Kind string  `json:"kind"`
	Path string  `json:"path,omitempty"`
	Lang string  `json:"lang,omitempty"`
	Line int     `json:"line,omitempty"`
	Comm int     `json:"comm,omitempty"`
	PR   float64 `json:"pr,omitempty"`
	God  int     `json:"god,omitempty"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type SnapshotEdge struct {
	Src  string `json:"src"`
	Dst  string `json:"dst"`
	Kind string `json:"kind"`
	Conf string `json:"conf,omitempty"`
}

type SnapshotCommunity struct {
	Label string  `json:"label"`
	ID    int     `json:"id"`
	Size  int     `json:"size"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type SnapshotProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Entry string `json:"entry"`
	Label string `json:"label"`
}

type SnapshotStats struct {
	Nodes         int `json:"nodes"`
	Edges         int `json:"edges"`
	Communities   int `json:"communities"`
	Processes     int `json:"processes"`
	FilteredEdges int `json:"filtered_edges,omitempty"`
}

type SnapshotResult struct {
	Nodes       []SnapshotNode      `json:"nodes"`
	Edges       []SnapshotEdge      `json:"edges"`
	Communities []SnapshotCommunity `json:"communities"`
	Processes   []SnapshotProcess   `json:"processes"`
	Stats       SnapshotStats       `json:"stats"`
	ElapsedMs   int                 `json:"elapsed_ms"`
}

type SnapshotOpts struct {
	IncludeExternal bool
}

func (d *DB) Snapshot(ctx context.Context, opts SnapshotOpts) (SnapshotResult, error) {
	start := time.Now()
	if err := d.requireIndexed(ctx); err != nil {
		return SnapshotResult{}, err
	}
	res := SnapshotResult{}
	nodeSet, err := loadSnapshotNodes(ctx, d, &res)
	if err != nil {
		return SnapshotResult{}, err
	}
	filtered, err := loadSnapshotEdges(ctx, d, &res, opts, nodeSet)
	if err != nil {
		return SnapshotResult{}, err
	}
	if err := loadSnapshotCommunities(ctx, d, &res); err != nil {
		return SnapshotResult{}, err
	}
	if err := loadSnapshotProcesses(ctx, d, &res); err != nil {
		return SnapshotResult{}, err
	}
	finalizeSnapshot(&res, filtered, start)
	return res, nil
}

func loadSnapshotNodes(ctx context.Context, d *DB, res *SnapshotResult) (map[string]bool, error) {
	nrows, err := d.sql.QueryContext(ctx, `
		SELECT id, name, kind, path, line, lang, COALESCE(community,0),
			pagerank, godnode, x, y FROM nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer closeRows(nrows)
	nodeSet := map[string]bool{}
	for nrows.Next() {
		var sn SnapshotNode
		var god int
		if scanErr := nrows.Scan(&sn.ID, &sn.Name, &sn.Kind, &sn.Path, &sn.Line, &sn.Lang,
			&sn.Comm, &sn.PR, &god, &sn.X, &sn.Y); scanErr != nil {
			return nil, scanErr
		}
		sn.God = god
		sn.PR = round3(sn.PR)
		res.Nodes = append(res.Nodes, sn)
		nodeSet[sn.ID] = true
	}
	if err := nrows.Err(); err != nil {
		return nil, err
	}
	return nodeSet, nil
}

func loadSnapshotEdges(
	ctx context.Context, d *DB, res *SnapshotResult, opts SnapshotOpts, nodeSet map[string]bool,
) (int, error) {
	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence FROM edges ORDER BY src, dst, kind`)
	if err != nil {
		return 0, err
	}
	defer closeRows(erows)
	filtered := 0
	for erows.Next() {
		var e SnapshotEdge
		if scanErr := erows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Conf); scanErr != nil {
			return 0, scanErr
		}
		if snapshotEdgeFiltered(e, opts, nodeSet) {
			filtered++
			continue
		}
		res.Edges = append(res.Edges, e)
	}
	if err := erows.Err(); err != nil {
		return 0, err
	}
	return filtered, nil
}

func snapshotEdgeFiltered(e SnapshotEdge, opts SnapshotOpts, nodeSet map[string]bool) bool {
	if opts.IncludeExternal {
		return false
	}
	if strings.HasPrefix(e.Dst, "ext:") && !nodeSet[e.Dst] {
		return true
	}
	return strings.HasPrefix(e.Src, "ext:") && !nodeSet[e.Src]
}

func loadSnapshotCommunities(ctx context.Context, d *DB, res *SnapshotResult) error {
	crows, err := d.sql.QueryContext(ctx, `
		SELECT id, label, size, x, y FROM communities ORDER BY id`)
	if err != nil {
		return err
	}
	defer closeRows(crows)
	for crows.Next() {
		var c SnapshotCommunity
		if scanErr := crows.Scan(&c.ID, &c.Label, &c.Size, &c.X, &c.Y); scanErr != nil {
			return scanErr
		}
		res.Communities = append(res.Communities, c)
	}
	return crows.Err()
}

func loadSnapshotProcesses(ctx context.Context, d *DB, res *SnapshotResult) error {
	prows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, entry, label FROM processes ORDER BY id`)
	if err != nil {
		return err
	}
	defer closeRows(prows)
	for prows.Next() {
		var p SnapshotProcess
		if scanErr := prows.Scan(&p.ID, &p.Kind, &p.Entry, &p.Label); scanErr != nil {
			return scanErr
		}
		res.Processes = append(res.Processes, p)
	}
	return prows.Err()
}

func finalizeSnapshot(res *SnapshotResult, filtered int, start time.Time) {
	if res.Nodes == nil {
		res.Nodes = []SnapshotNode{}
	}
	if res.Edges == nil {
		res.Edges = []SnapshotEdge{}
	}
	if res.Communities == nil {
		res.Communities = []SnapshotCommunity{}
	}
	if res.Processes == nil {
		res.Processes = []SnapshotProcess{}
	}
	res.Stats = SnapshotStats{
		Nodes:         len(res.Nodes),
		Edges:         len(res.Edges),
		Communities:   len(res.Communities),
		Processes:     len(res.Processes),
		FilteredEdges: filtered,
	}
	res.ElapsedMs = int(time.Since(start).Milliseconds())
}
