package graph

import (
	"context"
	"math"
	"sort"
)

const (
	layoutCommIters = 80
	goldenAngle     = 2.39996322972865332
)

func layoutSpacingK(nCommunities, largestCommunity int) float64 {
	k := 18 * math.Sqrt(float64(largestCommunity))
	if k < 48 {
		k = 48
	}
	return k
}

type layoutNode struct {
	id   string
	kind string
	comm int
	pr   float64
}

func (d *DB) computeLayout(ctx context.Context) error {
	nodes, byComm, err := loadLayoutNodes(ctx, d)
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return nil
	}
	commIDs, largest := layoutCommunities(byComm)
	idIdx := layoutIDIndex(nodes)
	cw, err := loadLayoutWeights(ctx, d, nodes, idIdx)
	if err != nil {
		return err
	}
	k := layoutSpacingK(len(commIDs), largest)
	commPos := fruchtermanReingold(commIDs, cw, k)
	nodeX, nodeY := placeCommunityMembers(nodes, byComm, commIDs, commPos, k)
	return persistLayout(ctx, d, nodes, commIDs, commPos, nodeX, nodeY)
}

func loadLayoutNodes(ctx context.Context, d *DB) ([]layoutNode, map[int][]int, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, COALESCE(community, 0), pagerank FROM nodes ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	defer closeRows(rows)
	var nodes []layoutNode
	byComm := map[int][]int{}
	for rows.Next() {
		var n layoutNode
		if scanErr := rows.Scan(&n.id, &n.kind, &n.comm, &n.pr); scanErr != nil {
			return nil, nil, scanErr
		}
		idx := len(nodes)
		nodes = append(nodes, n)
		byComm[n.comm] = append(byComm[n.comm], idx)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return nodes, byComm, nil
}

func layoutCommunities(byComm map[int][]int) ([]int, int) {
	commIDs := make([]int, 0, len(byComm))
	largest := 1
	for c, members := range byComm {
		commIDs = append(commIDs, c)
		if len(members) > largest {
			largest = len(members)
		}
	}
	sort.Ints(commIDs)
	return commIDs, largest
}

func layoutIDIndex(nodes []layoutNode) map[string]int {
	idIdx := map[string]int{}
	for i, n := range nodes {
		idIdx[n.id] = i
	}
	return idIdx
}

func loadLayoutWeights(
	ctx context.Context, d *DB, nodes []layoutNode, idIdx map[string]int,
) (map[[2]int]float64, error) {
	cw := map[[2]int]float64{}
	crows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, weight FROM edges
		WHERE kind IN ('calls','imports','references','member')`)
	if err != nil {
		return nil, err
	}
	defer closeRows(crows)
	for crows.Next() {
		var src, dst string
		var w float64
		if scanErr := crows.Scan(&src, &dst, &w); scanErr != nil {
			return nil, scanErr
		}
		si, okS := idIdx[src]
		di, okD := idIdx[dst]
		if !okS || !okD {
			continue
		}
		cs, cd := nodes[si].comm, nodes[di].comm
		if cs == cd {
			continue
		}
		key := [2]int{cs, cd}
		if cs > cd {
			key = [2]int{cd, cs}
		}
		cw[key] += w
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}
	return cw, nil
}

func placeCommunityMembers(
	nodes []layoutNode, byComm map[int][]int, commIDs []int, commPos map[int][2]float64, k float64,
) ([]float64, []float64) {
	nodeX := make([]float64, len(nodes))
	nodeY := make([]float64, len(nodes))
	diskR := 0.42 * k
	for _, c := range commIDs {
		members := byComm[c]
		cx, cy := commPos[c][0], commPos[c][1]
		sort.Slice(members, func(i, j int) bool {
			a, b := nodes[members[i]], nodes[members[j]]
			if a.pr != b.pr {
				return a.pr > b.pr
			}
			return a.id < b.id
		})
		step := layoutDiskStep(diskR, countLayoutSymbols(nodes, members))
		sym := 0
		for _, idx := range members {
			n := nodes[idx]
			if n.kind == "file" {
				nodeX[idx], nodeY[idx] = cx, cy
				continue
			}
			nodeX[idx], nodeY[idx] = layoutSpiral(cx, cy, diskR, step, sym)
			sym++
		}
	}
	return nodeX, nodeY
}

func countLayoutSymbols(nodes []layoutNode, members []int) int {
	nSym := 0
	for _, idx := range members {
		if nodes[idx].kind != "file" {
			nSym++
		}
	}
	return nSym
}

func layoutDiskStep(diskR float64, nSym int) float64 {
	return diskR / math.Max(1, math.Sqrt(float64(nSym)))
}

func layoutSpiral(cx, cy, diskR, step float64, sym int) (float64, float64) {
	angle := float64(sym) * goldenAngle
	radius := step * math.Sqrt(float64(sym)+1)
	if radius > diskR {
		radius = diskR
	}
	return cx + radius*math.Cos(angle), cy + radius*math.Sin(angle)
}

func persistLayout(
	ctx context.Context, d *DB, nodes []layoutNode, commIDs []int,
	commPos map[int][2]float64, nodeX, nodeY []float64,
) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	nupd, err := tx.PrepareContext(ctx, `UPDATE nodes SET x = ?, y = ? WHERE id = ?`)
	if err != nil {
		rollbackTx(tx)
		return err
	}
	defer closeStmt(nupd)
	for i, n := range nodes {
		if _, execErr := nupd.ExecContext(ctx, nodeX[i], nodeY[i], n.id); execErr != nil {
			rollbackTx(tx)
			return execErr
		}
	}
	cupd, err := tx.PrepareContext(ctx, `UPDATE communities SET x = ?, y = ? WHERE id = ?`)
	if err != nil {
		rollbackTx(tx)
		return err
	}
	defer closeStmt(cupd)
	for _, c := range commIDs {
		p := commPos[c]
		if _, execErr := cupd.ExecContext(ctx, p[0], p[1], c); execErr != nil {
			rollbackTx(tx)
			return execErr
		}
	}
	return tx.Commit()
}

func fruchtermanReingold(commIDs []int, cw map[[2]int]float64, k float64) map[int][2]float64 {
	pos := initCirclePositions(commIDs, k)
	n := float64(len(commIDs))
	if n == 0 {
		return pos
	}
	for iter := 0; iter < layoutCommIters; iter++ {
		disp := initDisplacements(commIDs)
		applyRepulsion(commIDs, pos, disp, k)
		applyAttraction(cw, pos, disp, k)
		applyGravity(commIDs, pos, disp)
		applyDisplacement(commIDs, pos, disp, k, n, iter)
	}
	centerLayoutPositions(pos, commIDs)
	return pos
}

func initCirclePositions(commIDs []int, k float64) map[int][2]float64 {
	pos := map[int][2]float64{}
	n := float64(len(commIDs))
	if n == 0 {
		return pos
	}
	r0 := k * math.Sqrt(n)
	for i, c := range commIDs {
		angle := 2 * math.Pi * float64(i) / n
		pos[c] = [2]float64{r0 * math.Cos(angle), r0 * math.Sin(angle)}
	}
	return pos
}

func initDisplacements(commIDs []int) map[int][2]float64 {
	disp := map[int][2]float64{}
	for _, v := range commIDs {
		disp[v] = [2]float64{0, 0}
	}
	return disp
}

func applyRepulsion(commIDs []int, pos, disp map[int][2]float64, k float64) {
	for i, v := range commIDs {
		for j := i + 1; j < len(commIDs); j++ {
			u := commIDs[j]
			dx := pos[v][0] - pos[u][0]
			dy := pos[v][1] - pos[u][1]
			dist := math.Max(math.Hypot(dx, dy), 1e-6)
			force := (k * k) / dist
			fx, fy := force*dx/dist, force*dy/dist
			disp[v] = [2]float64{disp[v][0] + fx, disp[v][1] + fy}
			disp[u] = [2]float64{disp[u][0] - fx, disp[u][1] - fy}
		}
	}
}

func applyAttraction(cw map[[2]int]float64, pos, disp map[int][2]float64, k float64) {
	for key, weight := range cw {
		a, b := key[0], key[1]
		dx := pos[a][0] - pos[b][0]
		dy := pos[a][1] - pos[b][1]
		dist := math.Max(math.Hypot(dx, dy), 1e-6)
		mult := 1.0 + math.Min(3.0, math.Log1p(weight)*0.4)
		force := math.Min((dist*dist)/k*mult, k*mult)
		fx, fy := force*dx/dist, force*dy/dist
		disp[a] = [2]float64{disp[a][0] - fx, disp[a][1] - fy}
		disp[b] = [2]float64{disp[b][0] + fx, disp[b][1] + fy}
	}
}

func applyGravity(commIDs []int, pos, disp map[int][2]float64) {
	// Central gravity keeps disconnected components in a bounded halo around
	// the connected core rather than drifting to extreme outlier coordinates.
	for _, v := range commIDs {
		dist0 := math.Hypot(pos[v][0], pos[v][1])
		if dist0 < 1e-6 {
			continue
		}
		gForce := 0.45 * dist0
		disp[v] = [2]float64{
			disp[v][0] - gForce*pos[v][0]/dist0,
			disp[v][1] - gForce*pos[v][1]/dist0,
		}
	}
}

func applyDisplacement(
	commIDs []int, pos, disp map[int][2]float64, k, n float64, iter int,
) {
	t := (k * math.Sqrt(n)) / float64(iter+1)
	for _, v := range commIDs {
		dx, dy := disp[v][0], disp[v][1]
		dist := math.Hypot(dx, dy)
		if dist > t {
			dx, dy = dx*t/dist, dy*t/dist
		}
		pos[v] = [2]float64{pos[v][0] + dx, pos[v][1] + dy}
	}
}

func centerLayoutPositions(pos map[int][2]float64, ids []int) {
	if len(ids) == 0 {
		return
	}
	var cx, cy float64
	for _, id := range ids {
		cx += pos[id][0]
		cy += pos[id][1]
	}
	cx /= float64(len(ids))
	cy /= float64(len(ids))
	for _, id := range ids {
		p := pos[id]
		pos[id] = [2]float64{p[0] - cx, p[1] - cy}
	}
}

func layoutBoundingDiagonal(pos map[int][2]float64, ids []int) float64 {
	if len(ids) == 0 {
		return 0
	}
	minX, maxX := pos[ids[0]][0], pos[ids[0]][0]
	minY, maxY := pos[ids[0]][1], pos[ids[0]][1]
	for _, id := range ids[1:] {
		x, y := pos[id][0], pos[id][1]
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	return math.Hypot(maxX-minX, maxY-minY)
}
