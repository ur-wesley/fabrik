package canvasapi

import "github.com/ur-wesley/fabrik/cli/internal/scheduler"

// Feature Gantt public type aliases for Wails bindings.
type (
	FeatureRootOption      = scheduler.FeatureRootOption
	FeatureGanttNode       = scheduler.FeatureGanttNode
	FeatureGanttBar        = scheduler.FeatureGanttBar
	FeatureGanttMilestone  = scheduler.FeatureGanttMilestone
	FeatureGanttDep        = scheduler.FeatureGanttDep
	FeatureGanttRunSummary = scheduler.FeatureGanttRunSummary
	FeatureGanttSnapshot   = scheduler.FeatureGanttSnapshot
)

// SchedulerFeatureGantt builds the complete past/live/projected build
// integration timeline snapshot for one Canvas root/feature/spec thought.
func SchedulerFeatureGantt(boardID, rootThoughtID string) (FeatureGanttSnapshot, error) {
	return scheduler.BuildFeatureGantt(background(), boardID, rootThoughtID)
}
