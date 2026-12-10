// Loop Factory façade (docs/CANVAS.md §5): re-exports canvasstore Drop,
// Outcome, Queue and Improve types plus background-context wrappers so
// gui binds in-process without importing internal packages.
package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

// Public Loop Factory type aliases: identical JSON shapes to the store structs.
type (
	DropItem         = canvasstore.DropItem
	DropItemInput    = canvasstore.DropItemInput
	Outcome          = canvasstore.Outcome
	OutcomeInput     = canvasstore.OutcomeInput
	QueueJob         = canvasstore.QueueJob
	QueueJobInput    = canvasstore.QueueJobInput
	QueueJobUpdate   = canvasstore.QueueJobUpdate
	ImproveItem      = canvasstore.ImproveItem
	ImproveItemInput = canvasstore.ImproveItemInput
)

// Loop Factory status/kind/lane/category constants (mirrors).
const (
	DropStatusUnsorted = canvasstore.DropStatusUnsorted
	DropStatusTriaged  = canvasstore.DropStatusTriaged
	DropStatusArchived = canvasstore.DropStatusArchived

	OutcomeStatusPending   = canvasstore.OutcomeStatusPending
	OutcomeStatusRolledUp  = canvasstore.OutcomeStatusRolledUp
	OutcomeStatusDiscarded = canvasstore.OutcomeStatusDiscarded

	QueueKindBuild      = canvasstore.QueueKindBuild
	QueueKindVerify     = canvasstore.QueueKindVerify
	QueueKindDiscuss    = canvasstore.QueueKindDiscuss
	QueueKindThread     = canvasstore.QueueKindThread
	QueueKindImprove    = canvasstore.QueueKindImprove
	QueueKindDropTriage = canvasstore.QueueKindDropTriage

	QueueLaneSequential = canvasstore.QueueLaneSequential
	QueueLaneParallel   = canvasstore.QueueLaneParallel

	QueueStatusQueued    = canvasstore.QueueStatusQueued
	QueueStatusRunning   = canvasstore.QueueStatusRunning
	QueueStatusDone      = canvasstore.QueueStatusDone
	QueueStatusFailed    = canvasstore.QueueStatusFailed
	QueueStatusCancelled = canvasstore.QueueStatusCancelled

	ImproveCategoryTests       = canvasstore.ImproveCategoryTests
	ImproveCategorySecurity    = canvasstore.ImproveCategorySecurity
	ImproveCategoryTechDebt    = canvasstore.ImproveCategoryTechDebt
	ImproveCategoryPerformance = canvasstore.ImproveCategoryPerformance

	ImproveStatusOpen      = canvasstore.ImproveStatusOpen
	ImproveStatusImported  = canvasstore.ImproveStatusImported
	ImproveStatusDismissed = canvasstore.ImproveStatusDismissed

	ThoughtKindRoot       = canvasstore.ThoughtKindRoot
	ThoughtKindThread     = canvasstore.ThoughtKindThread
	ThoughtKindDiscuss    = canvasstore.ThoughtKindDiscuss
	ThoughtKindTask       = canvasstore.ThoughtKindTask
	ThoughtKindBuild      = canvasstore.ThoughtKindBuild
	ThoughtKindSpec       = canvasstore.ThoughtKindSpec
	ThoughtKindVerify     = canvasstore.ThoughtKindVerify
	ThoughtKindContext    = canvasstore.ThoughtKindContext
	ThoughtKindConstraint = canvasstore.ThoughtKindConstraint
	ThoughtKindNote       = canvasstore.ThoughtKindNote

	EdgeKindRollup  = canvasstore.EdgeKindRollup
	EdgeKindContext = canvasstore.EdgeKindContext
)

// ---------------------------------------------------------------------------
// Drop items
// ---------------------------------------------------------------------------

// CreateDropItem inserts a scratchpad item under a project.
func CreateDropItem(projectID string, in DropItemInput) (DropItem, error) {
	return canvasstore.CreateDropItem(background(), projectID, in)
}

// GetDropItem fetches a drop item by id.
func GetDropItem(id string) (DropItem, error) {
	return canvasstore.GetDropItem(background(), id)
}

// ListDropItems returns all drop items of a project.
func ListDropItems(projectID string) ([]DropItem, error) {
	return canvasstore.ListDropItems(background(), projectID)
}

// ListDropItemsByBoard returns drop items of one board.
func ListDropItemsByBoard(boardID string) ([]DropItem, error) {
	return canvasstore.ListDropItemsByBoard(background(), boardID)
}

// UpdateDropItem rewrites a drop item.
func UpdateDropItem(id string, in DropItemInput) (DropItem, error) {
	return canvasstore.UpdateDropItem(background(), id, in)
}

// DeleteDropItem removes a drop item.
func DeleteDropItem(id string) error {
	return canvasstore.DeleteDropItem(background(), id)
}

// ---------------------------------------------------------------------------
// Outcomes
// ---------------------------------------------------------------------------

// CreateOutcome inserts a discuss/thread outcome on a board.
func CreateOutcome(boardID string, in OutcomeInput) (Outcome, error) {
	return canvasstore.CreateOutcome(background(), boardID, in)
}

// GetOutcome fetches an outcome by id.
func GetOutcome(id string) (Outcome, error) {
	return canvasstore.GetOutcome(background(), id)
}

// ListOutcomes returns all outcomes of a board.
func ListOutcomes(boardID string) ([]Outcome, error) {
	return canvasstore.ListOutcomes(background(), boardID)
}

// UpdateOutcome rewrites an outcome.
func UpdateOutcome(id string, in OutcomeInput) (Outcome, error) {
	return canvasstore.UpdateOutcome(background(), id, in)
}

// DeleteOutcome removes an outcome.
func DeleteOutcome(id string) error {
	return canvasstore.DeleteOutcome(background(), id)
}

// ---------------------------------------------------------------------------
// Queue jobs
// ---------------------------------------------------------------------------

// CreateQueueJob enqueues one job on a board.
func CreateQueueJob(boardID string, in QueueJobInput) (QueueJob, error) {
	return canvasstore.CreateQueueJob(background(), boardID, in)
}

// GetQueueJob fetches a queue job by id, enriching blank titles.
func GetQueueJob(id string) (QueueJob, error) {
	ctx := background()
	j, err := canvasstore.GetQueueJob(ctx, id)
	if err != nil {
		return QueueJob{}, err
	}
	return scheduler.EnrichQueueJobTitles(ctx, []QueueJob{j})[0], nil
}

// ListQueueJobs returns all jobs of a board (position order), enriching blank titles.
func ListQueueJobs(boardID string) ([]QueueJob, error) {
	return listQueueJobs(background(), boardID)
}

// listQueueJobs is the context-aware form for callers that already hold a ctx.
func listQueueJobs(ctx context.Context, boardID string) ([]QueueJob, error) {
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return nil, err
	}
	return scheduler.EnrichQueueJobTitles(ctx, jobs), nil
}

// UpdateQueueJob patches a queue job.
func UpdateQueueJob(id string, in QueueJobUpdate) (QueueJob, error) {
	return canvasstore.UpdateQueueJob(background(), id, in)
}

// DeleteQueueJob removes a queue job.
func DeleteQueueJob(id string) error {
	return canvasstore.DeleteQueueJob(background(), id)
}

// ReorderQueueJobs sets position = index for orderedIDs (same board only).
func ReorderQueueJobs(boardID string, orderedIDs []string) ([]QueueJob, error) {
	return canvasstore.ReorderQueueJobs(background(), boardID, orderedIDs)
}

// ---------------------------------------------------------------------------
// Improve items
// ---------------------------------------------------------------------------

// CreateImproveItem inserts one async-improve suggestion on a board.
func CreateImproveItem(boardID string, in ImproveItemInput) (ImproveItem, error) {
	return canvasstore.CreateImproveItem(background(), boardID, in)
}

// GetImproveItem fetches an improve item by id.
func GetImproveItem(id string) (ImproveItem, error) {
	return canvasstore.GetImproveItem(background(), id)
}

// ListImproveItems returns all improve items of a board.
func ListImproveItems(boardID string) ([]ImproveItem, error) {
	return canvasstore.ListImproveItems(background(), boardID)
}

// UpdateImproveItem rewrites an improve item.
func UpdateImproveItem(id string, in ImproveItemInput) (ImproveItem, error) {
	return canvasstore.UpdateImproveItem(background(), id, in)
}

// DeleteImproveItem removes an improve item.
func DeleteImproveItem(id string) error {
	return canvasstore.DeleteImproveItem(background(), id)
}
