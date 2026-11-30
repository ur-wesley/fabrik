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
	Line int     `json:"line,omitempty"`
	Lang string  `json:"lang,omitempty"`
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
	ID    int     `json:"id"`
	Label string  `json:"label"`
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
	Nodes       []SnapshotNode       `json:"nodes"`
	Edges       []SnapshotEdge       `json:"edges"`
	Communities []SnapshotCommunity  `json:"communities"`
	Processes   []SnapshotProcess    `json:"processes"`
	Stats       SnapshotStats        `json:"stats"`
	ElapsedMs   int                  `json:"elapsed_ms"`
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
	nrows, err := d.sql.QueryContext(ctx, `
		SELECT id, name, kind, path, line, lang, COALESCE(community,0),
			pagerank, godnode, x, y FROM nodes ORDER BY id`)
	if err != nil {
		return SnapshotResult{}, err
	}
	nodeSet := map[string]bool{}
	for nrows.Next() {
		var sn SnapshotNode
		var god int
		if err := nrows.Scan(&sn.ID, &sn.Name, &sn.Kind, &sn.Path, &sn.Line, &sn.Lang,
			&sn.Comm, &sn.PR, &god, &sn.X, &sn.Y); err != nil {
			nrows.Close()
			return SnapshotResult{}, err
		}
		sn.God = god
		sn.PR = round3(sn.PR)
		res.Nodes = append(res.Nodes, sn)
		nodeSet[sn.ID] = true
	}
	nrows.Close()
	if err := nrows.Err(); err != nil {
		return SnapshotResult{}, err
	}

	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence FROM edges ORDER BY src, dst, kind`)
	if err != nil {
		return SnapshotResult{}, err
	}
	filtered := 0
	for erows.Next() {
		var e SnapshotEdge
		if err := erows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Conf); err != nil {
			erows.Close()
			return SnapshotResult{}, err
		}
		if !opts.IncludeExternal {
			if strings.HasPrefix(e.Dst, "ext:") && !nodeSet[e.Dst] {
				filtered++
				continue
			}
			if strings.HasPrefix(e.Src, "ext:") && !nodeSet[e.Src] {
				filtered++
				continue
			}
		}
		res.Edges = append(res.Edges, e)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return SnapshotResult{}, err
	}

	crows, err := d.sql.QueryContext(ctx, `
		SELECT id, label, size, x, y FROM communities ORDER BY id`)
	if err != nil {
		return SnapshotResult{}, err
	}
	for crows.Next() {
		var c SnapshotCommunity
		if err := crows.Scan(&c.ID, &c.Label, &c.Size, &c.X, &c.Y); err != nil {
			crows.Close()
			return SnapshotResult{}, err
		}
		res.Communities = append(res.Communities, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return SnapshotResult{}, err
	}

	prows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, entry, label FROM processes ORDER BY id`)
	if err != nil {
		return SnapshotResult{}, err
	}
	for prows.Next() {
		var p SnapshotProcess
		if err := prows.Scan(&p.ID, &p.Kind, &p.Entry, &p.Label); err != nil {
			prows.Close()
			return SnapshotResult{}, err
		}
		res.Processes = append(res.Processes, p)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return SnapshotResult{}, err
	}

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
	return res, nil
}