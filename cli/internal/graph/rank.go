package graph

import (
	"context"
	"math"
	"sort"
	"strings"
)

// rankFlowKinds are the edge kinds that carry PageRank and community
// flow (spec 3.3): calls, imports, references, member weighted by
// edge.weight. contains/inherits/implements are structural-only (kept
// for traversal, excluded from rank flow).
//
//nolint:gochecknoglobals // lookup table, intentionally package-level.
var rankFlowKinds = []string{"calls", "imports", "references", "member"}

// PageRank constants (spec 3.3): 20 iterations, damping 0.85.
const (
	rankIterations = 20
	rankDamping    = 0.85
)

// computePageRank runs weighted PageRank over rank-flow edges in memory
// (no recursive SQL) and persists nodes.pagerank. godnode=1 when total
// degree (in+out) exceeds p98 with degree >= 6, or pagerank exceeds p99
// with degree >= 4. Degrees count distinct rank-flow neighbors.
func (d *DB) computePageRank(ctx context.Context) error {
	ids, err := loadRankIDs(ctx, d)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	rankData, err := loadRankGraph(ctx, d)
	if err != nil {
		return err
	}
	pr := iteratePageRank(ids, rankData)
	return persistPageRank(ctx, d, ids, pr, rankData)
}

type rankGraph struct {
	inAdj  map[string][]rankLink
	outW   map[string]float64
	outSet map[string]map[string]bool
	inSet  map[string]map[string]bool
}

type rankLink struct {
	u string
	w float64
}

func loadRankIDs(ctx context.Context, d *DB) ([]string, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id FROM nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var ids []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			return nil, scanErr
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

func loadRankGraph(ctx context.Context, d *DB) (*rankGraph, error) {
	ph := strings.Repeat("?,", len(rankFlowKinds))
	ph = strings.TrimSuffix(ph, ",")
	args := make([]any, 0, len(rankFlowKinds))
	for _, k := range rankFlowKinds {
		args = append(args, k)
	}
	//nolint:gosec // G202: ph is a generated placeholder list.
	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, weight FROM edges WHERE kind IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer closeRows(erows)
	g := &rankGraph{
		inAdj:  map[string][]rankLink{},
		outW:   map[string]float64{},
		outSet: map[string]map[string]bool{},
		inSet:  map[string]map[string]bool{},
	}
	for erows.Next() {
		var src, dst string
		var w float64
		if scanErr := erows.Scan(&src, &dst, &w); scanErr != nil {
			return nil, scanErr
		}
		g.inAdj[dst] = append(g.inAdj[dst], rankLink{src, w})
		g.outW[src] += w
		if g.outSet[src] == nil {
			g.outSet[src] = map[string]bool{}
		}
		g.outSet[src][dst] = true
		if g.inSet[dst] == nil {
			g.inSet[dst] = map[string]bool{}
		}
		g.inSet[dst][src] = true
	}
	if err := erows.Err(); err != nil {
		return nil, err
	}
	for v := range g.inAdj {
		l := g.inAdj[v]
		sort.Slice(l, func(i, j int) bool { return l[i].u < l[j].u })
		g.inAdj[v] = l
	}
	return g, nil
}

func iteratePageRank(ids []string, g *rankGraph) map[string]float64 {
	n := float64(len(ids))
	pr := make(map[string]float64, len(ids))
	for _, id := range ids {
		pr[id] = 1 / n
	}
	next := make(map[string]float64, len(ids))
	for it := 0; it < rankIterations; it++ {
		dangling := rankDangling(ids, pr, g.outW)
		base := (1-rankDamping)/n + rankDamping*dangling/n
		for _, id := range ids {
			acc := 0.0
			for _, l := range g.inAdj[id] {
				if g.outW[l.u] > 0 {
					acc += pr[l.u] * l.w / g.outW[l.u]
				}
			}
			next[id] = base + rankDamping*acc
		}
		pr, next = next, pr
	}
	return pr
}

func rankDangling(ids []string, pr map[string]float64, outW map[string]float64) float64 {
	dangling := 0.0
	for _, id := range ids {
		if outW[id] == 0 {
			dangling += pr[id]
		}
	}
	return dangling
}

func persistPageRank(
	ctx context.Context, d *DB, ids []string, pr map[string]float64, g *rankGraph,
) error {
	totalDegs := make([]int, 0, len(ids))
	prVals := make([]float64, 0, len(ids))
	for _, id := range ids {
		totalDegs = append(totalDegs, len(g.outSet[id])+len(g.inSet[id]))
		prVals = append(prVals, pr[id])
	}
	totalP98 := p98Threshold(totalDegs)
	prP99 := p99FloatThreshold(prVals)

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `UPDATE nodes SET pagerank = ?, godnode = ? WHERE id = ?`)
	if err != nil {
		rollbackTx(tx)
		return err
	}
	defer closeStmt(stmt)
	for _, id := range ids {
		god := rankGodFlag(id, pr[id], len(g.outSet[id])+len(g.inSet[id]), totalP98, prP99)
		if _, execErr := stmt.ExecContext(ctx, pr[id], god, id); execErr != nil {
			rollbackTx(tx)
			return execErr
		}
	}
	return tx.Commit()
}

func rankGodFlag(id string, prVal float64, tot, totalP98 int, prP99 float64) int {
	_ = id
	if tot >= 6 && tot > totalP98 {
		return 1
	}
	if tot >= 4 && prVal > prP99 {
		return 1
	}
	return 0
}

func p98Threshold(vals []int) int {
	return pQuantileThreshold(vals, 0.98)
}

func p99FloatThreshold(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	idx := int(math.Ceil(0.99*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx]
}

// pQuantileThreshold returns the p-th quantile (ceil(p*n)-th smallest,
// 0-based). Strictly-greater comparison against it flags outliers.
func pQuantileThreshold(vals []int, p float64) int {
	if len(vals) == 0 {
		return 0
	}
	s := append([]int(nil), vals...)
	sort.Ints(s)
	idx := int(math.Ceil(p*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx]
}
