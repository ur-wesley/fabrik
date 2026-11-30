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
	rows, err := d.sql.QueryContext(ctx, `SELECT id FROM nodes ORDER BY id`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}

	ph := strings.Repeat("?,", len(rankFlowKinds))
	ph = strings.TrimSuffix(ph, ",")
	args := make([]any, 0, len(rankFlowKinds))
	for _, k := range rankFlowKinds {
		args = append(args, k)
	}
	erows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, weight FROM edges WHERE kind IN (`+ph+`)`, args...)
	if err != nil {
		return err
	}
	defer erows.Close()
	type link struct {
		u string
		w float64
	}
	inAdj := map[string][]link{}
	outW := map[string]float64{}
	outSet := map[string]map[string]bool{}
	inSet := map[string]map[string]bool{}
	for erows.Next() {
		var src, dst string
		var w float64
		if err := erows.Scan(&src, &dst, &w); err != nil {
			return err
		}
		inAdj[dst] = append(inAdj[dst], link{src, w})
		outW[src] += w
		if outSet[src] == nil {
			outSet[src] = map[string]bool{}
		}
		outSet[src][dst] = true
		if inSet[dst] == nil {
			inSet[dst] = map[string]bool{}
		}
		inSet[dst][src] = true
	}
	if err := erows.Err(); err != nil {
		return err
	}
	for v := range inAdj {
		l := inAdj[v]
		sort.Slice(l, func(i, j int) bool { return l[i].u < l[j].u })
		inAdj[v] = l
	}

	n := float64(len(ids))
	pr := make(map[string]float64, len(ids))
	for _, id := range ids {
		pr[id] = 1 / n
	}
	next := make(map[string]float64, len(ids))
	for it := 0; it < rankIterations; it++ {
		dangling := 0.0
		for _, id := range ids {
			if outW[id] == 0 {
				dangling += pr[id]
			}
		}
		base := (1-rankDamping)/n + rankDamping*dangling/n
		for _, id := range ids {
			acc := 0.0
			for _, l := range inAdj[id] {
				if outW[l.u] > 0 {
					acc += pr[l.u] * l.w / outW[l.u]
				}
			}
			next[id] = base + rankDamping*acc
		}
		pr, next = next, pr
	}

	outDeg := make([]int, 0, len(ids))
	inDeg := make([]int, 0, len(ids))
	for _, id := range ids {
		outDeg = append(outDeg, len(outSet[id]))
		inDeg = append(inDeg, len(inSet[id]))
	}
	totalDegs := make([]int, 0, len(ids))
	prVals := make([]float64, 0, len(ids))
	for _, id := range ids {
		totalDegs = append(totalDegs, len(outSet[id])+len(inSet[id]))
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
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, id := range ids {
		god := 0
		tot := len(outSet[id]) + len(inSet[id])
		if tot >= 6 && tot > totalP98 {
			god = 1
		} else if tot >= 4 && pr[id] > prP99 {
			god = 1
		}
		if _, err := stmt.ExecContext(ctx, pr[id], god, id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func p98Threshold(vals []int) int {
	return pQuantileThreshold(vals, 0.98)
}

func p99Threshold(vals []int) int {
	return pQuantileThreshold(vals, 0.99)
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
