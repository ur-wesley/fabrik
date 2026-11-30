package canvasstore

import (
	"context"
	"errors"
	"math"
	"strings"
)

// Canonical card geometry and spacing aligned with the Graph frontend
// (edge-geometry.ts: 240x150 cards, graph-background.tsx: 24px grid, RIGHT flow).
const (
	DefaultCardWidth  = 240.0
	DefaultCardHeight = 150.0
	MinClearanceX     = 264.0 // 240 + 24px gap
	MinClearanceY     = 180.0 // 150 + 30px gap
	PlacementStepX    = 312.0 // 13 * 24px
	PlacementStepY    = 216.0 // 9 * 24px
	PlacementOriginX  = 48.0  // 2 * 24px (matches ELK padding)
	PlacementOriginY  = 48.0
)

// PlacementHint steers where a newly created or split node prefers to land
// while still guaranteeing no overlap with existing board nodes.
type PlacementHint struct {
	AnchorThoughtID string
	PreferredX      *float64
	PreferredY      *float64
	ExcludeID       string
	Direction       string // "" / "right" (default) or "down"
}

// BoardLayoutBounds summarizes occupied canvas coordinates and the next
// collision-free origin slot for agents inspecting board state.
type BoardLayoutBounds struct {
	CardWidth      float64 `json:"card_width"`
	CardHeight     float64 `json:"card_height"`
	MinClearanceX  float64 `json:"min_clearance_x"`
	MinClearanceY  float64 `json:"min_clearance_y"`
	OccupiedCount  int     `json:"occupied_count"`
	MinX           float64 `json:"min_x"`
	MaxX           float64 `json:"max_x"`
	MinY           float64 `json:"min_y"`
	MaxY           float64 `json:"max_y"`
	SuggestedNextX float64 `json:"suggested_next_x"`
	SuggestedNextY float64 `json:"suggested_next_y"`
}

// FindFreePosition returns a non-overlapping (x, y) coordinate for a new
// thought on boardID, honoring hint when possible.
func FindFreePosition(ctx context.Context, boardID string, hint PlacementHint) (float64, float64, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return 0, 0, errors.New("fabrik: board id is required")
	}
	occupied, posByID, err := occupiedBoardPositions(ctx, boardID, strings.TrimSpace(hint.ExcludeID))
	if err != nil {
		return 0, 0, err
	}
	x, y := findFreeSlot(occupied, posByID, hint)
	return x, y, nil
}

// PlaceThought computes a collision-free coordinate for thoughtID on boardID
// and persists it to canvas_layout.
func PlaceThought(ctx context.Context, boardID, thoughtID string, hint PlacementHint) (Position, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	hint.ExcludeID = thoughtID
	x, y, err := FindFreePosition(ctx, boardID, hint)
	if err != nil {
		return Position{}, err
	}
	return SetPosition(ctx, thoughtID, x, y)
}

// BoardLayoutSummary computes bounds and the next collision-free slot for boardID.
func BoardLayoutSummary(ctx context.Context, boardID string) (BoardLayoutBounds, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return BoardLayoutBounds{}, errors.New("fabrik: board id is required")
	}
	occupied, posByID, err := occupiedBoardPositions(ctx, boardID, "")
	if err != nil {
		return BoardLayoutBounds{}, err
	}
	sx, sy := findFreeSlot(occupied, posByID, PlacementHint{})
	out := BoardLayoutBounds{
		CardWidth:      DefaultCardWidth,
		CardHeight:     DefaultCardHeight,
		MinClearanceX:  MinClearanceX,
		MinClearanceY:  MinClearanceY,
		OccupiedCount:  len(occupied),
		SuggestedNextX: sx,
		SuggestedNextY: sy,
	}
	if len(occupied) == 0 {
		return out, nil
	}
	minX, maxX := occupied[0].X, occupied[0].X
	minY, maxY := occupied[0].Y, occupied[0].Y
	for _, p := range occupied[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	out.MinX = minX
	out.MaxX = maxX
	out.MinY = minY
	out.MaxY = maxY
	return out, nil
}

func occupiedBoardPositions(ctx context.Context, boardID, excludeID string) ([]Position, map[string]Position, error) {
	thoughts, err := ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	layout, err := ListLayout(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	rawLayout := make(map[string]Position, len(layout))
	for _, p := range layout {
		rawLayout[p.ThoughtID] = p
	}
	occupied := make([]Position, 0, len(thoughts))
	posByID := make(map[string]Position, len(thoughts))
	slot := 0
	for _, th := range thoughts {
		if strings.TrimSpace(th.ArchivedAt) != "" {
			continue
		}
		curSlot := slot
		slot++
		if th.ID == excludeID {
			continue
		}
		pos, ok := rawLayout[th.ID]
		if !ok {
			// Mirror graph-view.tsx fallbackPosById for legacy unpositioned active thoughts.
			pos = Position{
				ThoughtID: th.ID,
				X:         float64(curSlot%4) * 300.0,
				Y:         float64(curSlot/4) * 230.0,
			}
		}
		occupied = append(occupied, pos)
		posByID[th.ID] = pos
	}
	return occupied, posByID, nil
}

func collidesAny(x, y float64, occupied []Position) bool {
	for _, p := range occupied {
		if math.Abs(x-p.X) < MinClearanceX && math.Abs(y-p.Y) < MinClearanceY {
			return true
		}
	}
	return false
}

func findFreeSlot(occupied []Position, posByID map[string]Position, hint PlacementHint) (float64, float64) {
	if hint.PreferredX != nil && hint.PreferredY != nil {
		return searchFromSeed(occupied, *hint.PreferredX, *hint.PreferredY, hint.Direction)
	}
	if anchorID := strings.TrimSpace(hint.AnchorThoughtID); anchorID != "" {
		if anchor, ok := posByID[anchorID]; ok {
			if strings.EqualFold(strings.TrimSpace(hint.Direction), "down") {
				return searchFromSeed(occupied, anchor.X, anchor.Y+PlacementStepY, "down")
			}
			return searchFromSeed(occupied, anchor.X+PlacementStepX, anchor.Y, "right")
		}
	}
	if len(occupied) == 0 {
		return PlacementOriginX, PlacementOriginY
	}
	minX, minY, maxY := occupied[0].X, occupied[0].Y, occupied[0].Y
	for _, p := range occupied[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	maxRows := len(occupied) + 64
	for row := 0; row <= maxRows; row++ {
		y := minY + float64(row)*PlacementStepY
		for col := 0; col < 4; col++ {
			x := minX + float64(col)*PlacementStepX
			if !collidesAny(x, y, occupied) {
				return x, y
			}
		}
	}
	return minX, maxY + PlacementStepY
}

func searchFromSeed(occupied []Position, baseX, baseY float64, direction string) (float64, float64) {
	if !collidesAny(baseX, baseY, occupied) {
		return baseX, baseY
	}
	if strings.EqualFold(strings.TrimSpace(direction), "down") {
		maxRows := len(occupied) + 16
		for row := 0; row <= maxRows; row++ {
			y := baseY + float64(row)*PlacementStepY
			if !collidesAny(baseX, y, occupied) {
				return baseX, y
			}
			for k := 1; k <= 8; k++ {
				xRight := baseX + float64(k)*PlacementStepX
				if !collidesAny(xRight, y, occupied) {
					return xRight, y
				}
				xLeft := baseX - float64(k)*PlacementStepX
				if !collidesAny(xLeft, y, occupied) {
					return xLeft, y
				}
			}
		}
		return baseX, baseY + float64(maxRows+1)*PlacementStepY
	}
	maxCols := len(occupied) + 16
	for col := 0; col <= maxCols; col++ {
		x := baseX + float64(col)*PlacementStepX
		for row := 0; row < 12; row++ {
			y := baseY + float64(row)*PlacementStepY
			if !collidesAny(x, y, occupied) {
				return x, y
			}
		}
	}
	return baseX + float64(maxCols+1)*PlacementStepX, baseY
}
