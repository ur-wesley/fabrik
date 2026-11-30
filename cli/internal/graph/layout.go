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

func (d *DB) computeLayout(ctx context.Context) error {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, kind, COALESCE(community, 0), pagerank FROM nodes ORDER BY id`)
	if err != nil {
		return err
	}
	type node struct {
		id   string
		kind string
		comm int
		pr   float64
	}
	var nodes []node
	byComm := map[int][]int{}
	for rows.Next() {
		var n node
		if err := rows.Scan(&n.id, &n.kind, &n.comm, &n.pr); err != nil {
			rows.Close()
			return err
		}
		idx := len(nodes)
		nodes = append(nodes, n)
		byComm[n.comm] = append(byComm[n.comm], idx)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(nodes) == 0 {
		return nil
	}

	commIDs := make([]int, 0, len(byComm))
	largest := 1
	for c, members := range byComm {
		commIDs = append(commIDs, c)
		if len(members) > largest {
			largest = len(members)
		}
	}
	sort.Ints(commIDs)

	idIdx := map[string]int{}
	for i, n := range nodes {
		idIdx[n.id] = i
	}
	cw := map[[2]int]float64{}
	crows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, weight FROM edges
		WHERE kind IN ('calls','imports','references','member')`)
	if err != nil {
		return err
	}
	for crows.Next() {
		var src, dst string
		var w float64
		if err := crows.Scan(&src, &dst, &w); err != nil {
			crows.Close()
			return err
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
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}

	k := layoutSpacingK(len(commIDs), largest)
	commPos := fruchtermanReingold(commIDs, cw, k)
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
		nSym := 0
		for _, idx := range members {
			if nodes[idx].kind != "file" {
				nSym++
			}
		}
		step := diskR / math.Max(1, math.Sqrt(float64(nSym)))
		sym := 0
		for _, idx := range members {
			n := nodes[idx]
			if n.kind == "file" {
				nodeX[idx], nodeY[idx] = cx, cy
				continue
			}
			angle := float64(sym) * goldenAngle
			radius := step * math.Sqrt(float64(sym)+1)
			if radius > diskR {
				radius = diskR
			}
			nodeX[idx] = cx + radius*math.Cos(angle)
			nodeY[idx] = cy + radius*math.Sin(angle)
			sym++
		}
	}

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	nupd, err := tx.PrepareContext(ctx, `UPDATE nodes SET x = ?, y = ? WHERE id = ?`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer nupd.Close()
	for i, n := range nodes {
		if _, err := nupd.ExecContext(ctx, nodeX[i], nodeY[i], n.id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	cupd, err := tx.PrepareContext(ctx, `UPDATE communities SET x = ?, y = ? WHERE id = ?`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer cupd.Close()
	for _, c := range commIDs {
		p := commPos[c]
		if _, err := cupd.ExecContext(ctx, p[0], p[1], c); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func fruchtermanReingold(commIDs []int, cw map[[2]int]float64, k float64) map[int][2]float64 {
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
	for iter := 0; iter < layoutCommIters; iter++ {
		disp := map[int][2]float64{}
		for _, v := range commIDs {
			disp[v] = [2]float64{0, 0}
		}
		for i, v := range commIDs {
			for j := i + 1; j < len(commIDs); j++ {
				u := commIDs[j]
				dx := pos[v][0] - pos[u][0]
				dy := pos[v][1] - pos[u][1]
				dist := math.Hypot(dx, dy)
				if dist < 1e-6 {
					dist = 1e-6
				}
				force := (k * k) / dist
				disp[v] = [2]float64{disp[v][0] + force*dx/dist, disp[v][1] + force*dy/dist}
				disp[u] = [2]float64{disp[u][0] - force*dx/dist, disp[u][1] - force*dy/dist}
			}
		}
		for key, weight := range cw {
			a, b := key[0], key[1]
			dx := pos[a][0] - pos[b][0]
			dy := pos[a][1] - pos[b][1]
			dist := math.Hypot(dx, dy)
			if dist < 1e-6 {
				dist = 1e-6
			}
			mult := 1.0 + math.Min(3.0, math.Log1p(weight)*0.4)
			force := ((dist * dist) / k) * mult
			maxPull := k * mult
			if force > maxPull {
				force = maxPull
			}
			disp[a] = [2]float64{disp[a][0] - force*dx/dist, disp[a][1] - force*dy/dist}
			disp[b] = [2]float64{disp[b][0] + force*dx/dist, disp[b][1] + force*dy/dist}
		}
		// Central gravity keeps disconnected components in a bounded halo around
		// the connected core rather than drifting to extreme outlier coordinates.
		for _, v := range commIDs {
			dist0 := math.Hypot(pos[v][0], pos[v][1])
			if dist0 < 1e-6 {
				continue
			}
			gForce := 0.45 * dist0
			disp[v] = [2]float64{disp[v][0] - gForce*pos[v][0]/dist0, disp[v][1] - gForce*pos[v][1]/dist0}
		}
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
	centerLayoutPositions(pos, commIDs)
	return pos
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