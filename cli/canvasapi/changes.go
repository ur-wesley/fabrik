package canvasapi

import (
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// CanvasChange is one entry in the per-board change outbox (store shape).
type CanvasChange = canvasstore.Change

// LatestChangeSeq returns the highest canvas_changes seq across all boards
// (0 when empty). The host changes watcher seeds from this so historical
// rows never replay.
func LatestChangeSeq() (int64, error) {
	return canvasstore.LatestChangeSeq(background())
}

// ListChangesSinceAll returns up to limit changes across all boards with
// seq > afterSeq, oldest first.
func ListChangesSinceAll(afterSeq int64, limit int) ([]CanvasChange, error) {
	return canvasstore.ListChangesSinceAll(background(), afterSeq, limit)
}

// AppendChange records a change for boardID in the outbox (and prunes past
// the retention cap). Host-side producers and tests use this to wake
// changesWatcher tails.
func AppendChange(boardID, entity, entityID, op, payloadJSON string) (CanvasChange, error) {
	return canvasstore.AppendChange(background(), boardID, entity, entityID, op, payloadJSON)
}

// CanvasDir returns FABRIK_CANVAS_DIR or the platform default global dir.
// The host control plane keeps <canvasDir>/host.json here (never in a repo).
func CanvasDir() (string, error) {
	return store.CanvasDir()
}
