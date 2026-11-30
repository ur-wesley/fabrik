package graph

import (
	"context"
	"encoding/json"
	"strings"
)

// WikiFileRow captures indexed file metadata for wiki provenance and grouping.
type WikiFileRow struct {
	Path string `json:"path"`
	Lang string `json:"lang"`
	Hash string `json:"hash"`
	Pkg  string `json:"pkg,omitempty"`
	Size int64  `json:"size"`
}

// WikiCommunityRow captures a Louvain community summary.
type WikiCommunityRow struct {
	ID        int     `json:"id"`
	Label     string  `json:"label"`
	Size      int     `json:"size"`
	Cohesion  float64 `json:"cohesion"`
	GodNodeID string  `json:"godnode_id,omitempty"`
}

// WikiProcessRow captures an entry-point process and its ordered symbol IDs.
type WikiProcessRow struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Entry string   `json:"entry"`
	Label string   `json:"label"`
	Steps []string `json:"steps"`
}

// WikiGraphData holds the structural snapshot extracted from graph.db for wiki generation.
type WikiGraphData struct {
	Files       []WikiFileRow      `json:"files"`
	Communities []WikiCommunityRow `json:"communities"`
	Symbols     []Node             `json:"symbols"`
	Edges       []Edge             `json:"edges"`
	Processes   []WikiProcessRow   `json:"processes"`
	Routes      []RouteRow         `json:"routes"`
}

// WikiSnapshot reads files, communities, symbols, edges, processes, and routes from graph.db.
func (d *DB) WikiSnapshot(ctx context.Context) (WikiGraphData, error) {
	if err := d.requireIndexed(ctx); err != nil {
		return WikiGraphData{}, err
	}
	var out WikiGraphData

	frows, err := d.sql.QueryContext(ctx, `SELECT path, lang, hash, pkg, size FROM files ORDER BY path`)
	if err != nil {
		return WikiGraphData{}, err
	}
	for frows.Next() {
		var r WikiFileRow
		if err := frows.Scan(&r.Path, &r.Lang, &r.Hash, &r.Pkg, &r.Size); err != nil {
			frows.Close()
			return WikiGraphData{}, err
		}
		out.Files = append(out.Files, r)
	}
	frows.Close()
	if err := frows.Err(); err != nil {
		return WikiGraphData{}, err
	}

	crows, err := d.sql.QueryContext(ctx, `SELECT id, label, size, cohesion, godnode_id FROM communities ORDER BY size DESC, id ASC`)
	if err != nil {
		return WikiGraphData{}, err
	}
	for crows.Next() {
		var c WikiCommunityRow
		if err := crows.Scan(&c.ID, &c.Label, &c.Size, &c.Cohesion, &c.GodNodeID); err != nil {
			crows.Close()
			return WikiGraphData{}, err
		}
		out.Communities = append(out.Communities, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return WikiGraphData{}, err
	}

	srows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, name, path, signature, lang, line, endline, doc, COALESCE(community, 0), pagerank, godnode
		FROM nodes
		WHERE kind != 'file'
		ORDER BY pagerank DESC, path ASC, line ASC`)
	if err != nil {
		return WikiGraphData{}, err
	}
	for srows.Next() {
		var n Node
		if err := srows.Scan(&n.ID, &n.Kind, &n.Name, &n.Path, &n.Signature, &n.Lang, &n.Line, &n.Endline, &n.Doc, &n.Community, &n.Pagerank, &n.Godnode); err != nil {
			srows.Close()
			return WikiGraphData{}, err
		}
		out.Symbols = append(out.Symbols, n)
	}
	srows.Close()
	if err := srows.Err(); err != nil {
		return WikiGraphData{}, err
	}

	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, weight, candidates, line
		FROM edges
		WHERE kind IN ('calls', 'imports', 'references', 'inherits', 'implements')
		  AND dst NOT LIKE 'ext:%'
		  AND src NOT LIKE 'ext:%'
		ORDER BY src, dst, kind`)
	if err != nil {
		return WikiGraphData{}, err
	}
	for erows.Next() {
		var e Edge
		if err := erows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); err != nil {
			erows.Close()
			return WikiGraphData{}, err
		}
		out.Edges = append(out.Edges, e)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return WikiGraphData{}, err
	}

	prows, err := d.sql.QueryContext(ctx, `SELECT id, kind, entry, label, steps FROM processes ORDER BY id`)
	if err != nil {
		return WikiGraphData{}, err
	}
	for prows.Next() {
		var p WikiProcessRow
		var stepsRaw string
		if err := prows.Scan(&p.ID, &p.Kind, &p.Entry, &p.Label, &stepsRaw); err != nil {
			prows.Close()
			return WikiGraphData{}, err
		}
		_ = json.Unmarshal([]byte(stepsRaw), &p.Steps)
		out.Processes = append(out.Processes, p)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return WikiGraphData{}, err
	}

	rrows, err := d.sql.QueryContext(ctx, `SELECT path_pattern, method, handler_id, framework FROM routes ORDER BY path_pattern, method`)
	if err == nil {
		for rrows.Next() {
			var rr RouteRow
			if err := rrows.Scan(&rr.Pattern, &rr.Method, &rr.Handler, &rr.Framework); err == nil {
				for _, p := range d.procsForNode(ctx, rr.Handler) {
					rr.Process = p.ID
					break
				}
				rr.Handler = strings.TrimSpace(rr.Handler)
				out.Routes = append(out.Routes, rr)
			}
		}
		rrows.Close()
	}

	return out, nil
}
