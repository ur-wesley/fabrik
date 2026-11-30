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
	Label     string  `json:"label"`
	GodNodeID string  `json:"godnode_id,omitempty"`
	ID        int     `json:"id"`
	Size      int     `json:"size"`
	Cohesion  float64 `json:"cohesion"`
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
	if err := loadWikiFiles(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	if err := loadWikiCommunities(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	if err := loadWikiSymbols(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	if err := loadWikiEdges(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	if err := loadWikiProcesses(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	if err := loadWikiRoutes(ctx, d, &out); err != nil {
		return WikiGraphData{}, err
	}
	return out, nil
}

func loadWikiFiles(ctx context.Context, d *DB, out *WikiGraphData) error {
	frows, err := d.sql.QueryContext(ctx, `SELECT path, lang, hash, pkg, size FROM files ORDER BY path`)
	if err != nil {
		return err
	}
	defer closeRows(frows)
	for frows.Next() {
		var r WikiFileRow
		if scanErr := frows.Scan(&r.Path, &r.Lang, &r.Hash, &r.Pkg, &r.Size); scanErr != nil {
			return scanErr
		}
		out.Files = append(out.Files, r)
	}
	return frows.Err()
}

func loadWikiCommunities(ctx context.Context, d *DB, out *WikiGraphData) error {
	crows, err := d.sql.QueryContext(
		ctx, `SELECT id, label, size, cohesion, godnode_id FROM communities ORDER BY size DESC, id ASC`,
	)
	if err != nil {
		return err
	}
	defer closeRows(crows)
	for crows.Next() {
		var c WikiCommunityRow
		if scanErr := crows.Scan(&c.ID, &c.Label, &c.Size, &c.Cohesion, &c.GodNodeID); scanErr != nil {
			return scanErr
		}
		out.Communities = append(out.Communities, c)
	}
	return crows.Err()
}

func loadWikiSymbols(ctx context.Context, d *DB, out *WikiGraphData) error {
	srows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, name, path, signature, lang, line, endline, doc, COALESCE(community, 0), pagerank, godnode
		FROM nodes
		WHERE kind != 'file'
		ORDER BY pagerank DESC, path ASC, line ASC`)
	if err != nil {
		return err
	}
	defer closeRows(srows)
	for srows.Next() {
		var n Node
		if scanErr := srows.Scan(
			&n.ID, &n.Kind, &n.Name, &n.Path, &n.Signature, &n.Lang,
			&n.Line, &n.Endline, &n.Doc, &n.Community, &n.Pagerank, &n.Godnode,
		); scanErr != nil {
			return scanErr
		}
		out.Symbols = append(out.Symbols, n)
	}
	return srows.Err()
}

func loadWikiEdges(ctx context.Context, d *DB, out *WikiGraphData) error {
	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, weight, candidates, line
		FROM edges
		WHERE kind IN ('calls', 'imports', 'references', 'inherits', 'implements')
		  AND dst NOT LIKE 'ext:%'
		  AND src NOT LIKE 'ext:%'
		ORDER BY src, dst, kind`)
	if err != nil {
		return err
	}
	defer closeRows(erows)
	for erows.Next() {
		var e Edge
		if scanErr := erows.Scan(&e.Src, &e.Dst, &e.Kind, &e.Confidence, &e.Weight, &e.Candidates, &e.Line); scanErr != nil {
			return scanErr
		}
		out.Edges = append(out.Edges, e)
	}
	return erows.Err()
}

func loadWikiProcesses(ctx context.Context, d *DB, out *WikiGraphData) error {
	prows, err := d.sql.QueryContext(ctx, `SELECT id, kind, entry, label, steps FROM processes ORDER BY id`)
	if err != nil {
		return err
	}
	defer closeRows(prows)
	for prows.Next() {
		var p WikiProcessRow
		var stepsRaw string
		if scanErr := prows.Scan(&p.ID, &p.Kind, &p.Entry, &p.Label, &stepsRaw); scanErr != nil {
			return scanErr
		}
		if unmarshalErr := json.Unmarshal([]byte(stepsRaw), &p.Steps); unmarshalErr != nil {
			p.Steps = nil
		}
		out.Processes = append(out.Processes, p)
	}
	return prows.Err()
}

func loadWikiRoutes(ctx context.Context, d *DB, out *WikiGraphData) error {
	rrows, err := d.sql.QueryContext(
		ctx, `SELECT path_pattern, method, handler_id, framework FROM routes ORDER BY path_pattern, method`,
	)
	if err != nil {
		return err
	}
	defer closeRows(rrows)
	for rrows.Next() {
		var rr RouteRow
		if scanErr := rrows.Scan(&rr.Pattern, &rr.Method, &rr.Handler, &rr.Framework); scanErr != nil {
			return scanErr
		}
		for _, p := range d.procsForNode(ctx, rr.Handler) {
			rr.Process = p.ID
			break
		}
		rr.Handler = strings.TrimSpace(rr.Handler)
		out.Routes = append(out.Routes, rr)
	}
	return rrows.Err()
}
