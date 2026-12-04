package graph

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFruchtermanReingoldSpread700(t *testing.T) {
	ids := make([]int, 700)
	for i := range ids {
		ids[i] = i + 1
	}
	largest := 50
	k := layoutSpacingK(len(ids), largest)
	pos := fruchtermanReingold(ids, map[[2]int]float64{}, k)
	n := float64(len(ids))
	diag := layoutBoundingDiagonal(pos, ids)
	minWant := k * math.Sqrt(n) / 2
	assert.Greater(t, diag, minWant, "layout should span at least k*sqrt(n)/2, got diag=%v want>%v", diag, minWant)
}

func TestLayoutSpacingKMinimum(t *testing.T) {
	assert.Equal(t, 48.0, layoutSpacingK(10, 1))
	k := layoutSpacingK(100, 100)
	assert.Greater(t, k, 48.0)
}

func TestFruchtermanReingoldBoundedDisconnectedOutliers(t *testing.T) {
	ids := make([]int, 74)
	for i := range ids {
		ids[i] = i + 1
	}
	cw := map[[2]int]float64{}
	// Connect communities 1..57 in a dense core, leave 58..74 disconnected.
	for i := 1; i < 57; i++ {
		cw[[2]int{i, i + 1}] = 3
		if i+5 <= 57 {
			cw[[2]int{i, i + 5}] = 2
		}
	}
	k := layoutSpacingK(len(ids), 800)
	pos := fruchtermanReingold(ids, cw, k)
	r0 := k * math.Sqrt(float64(len(ids)))

	var maxR float64
	for _, id := range ids {
		r := math.Hypot(pos[id][0], pos[id][1])
		if r > maxR {
			maxR = r
		}
	}
	assert.Less(t, maxR, 2.5*r0, "disconnected components must stay in bounded halo, got maxR=%v r0=%v", maxR, r0)
}
