package scheduler

import (
	"context"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	defaultBuildDurationSec  = 60
	defaultVerifyDurationSec = 30
	minDurationSampleSec     = 5
	maxDurationSampleSec     = 7200
)

// FeatureRootOption identifies a root/feature/spec node on the board that can
// serve as the entry point for a Feature Build Gantt view.
type FeatureRootOption struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	ArchivedAt string `json:"archived_at,omitempty"`
}

// FeatureGanttNode represents one lane/node in the feature subtree (including
// archived historical nodes and synthetic orphan lanes for deleted nodes).
type FeatureGanttNode struct {
	ID         string `json:"id"`
	ParentID   string `json:"parent_id,omitempty"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	IssueID    string `json:"issue_id,omitempty"`
	ArchivedAt string `json:"archived_at,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	Depth      int    `json:"depth"`
	Archived   bool   `json:"archived"`
}

// FeatureGanttBar represents a past, live, queued, planned, or instant-blocked
// execution bar on the feature Gantt timeline.
type FeatureGanttBar struct {
	ThoughtID      string `json:"thought_id,omitempty"`
	IssueID        string `json:"issue_id,omitempty"`
	Title          string `json:"title"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	RunID          string `json:"run_id,omitempty"`
	LaneID         string `json:"lane_id"`
	ID             string `json:"id"`
	DurationSource string `json:"duration_source"`
	JobID          string `json:"job_id,omitempty"`
	Provider       string `json:"provider,omitempty"`
	Model          string `json:"model,omitempty"`
	StartAt        string `json:"start_at"`
	EndAt          string `json:"end_at"`
	DependsOnJobID string `json:"depends_on_job_id,omitempty"`
	ErrorText      string `json:"error_text,omitempty"`
	StepIndex      int    `json:"step_index"`
	TokensIn       int    `json:"tokens_in"`
	TokensOut      int    `json:"tokens_out"`
	DurationSec    int    `json:"duration_sec"`
	IsMilestone    bool   `json:"is_milestone"`
	IsCritical     bool   `json:"is_critical"`
	IsProjected    bool   `json:"is_projected"`
	IsLive         bool   `json:"is_live"`
	HasDiff        bool   `json:"has_diff"`
	Archived       bool   `json:"archived"`
}

// FeatureGanttMilestone marks a non-queue lifecycle event (creation, chat,
// decision, rollup outcome, issue created/claimed/closed) on the timeline.
type FeatureGanttMilestone struct {
	ID         string `json:"id"`
	ThoughtID  string `json:"thought_id,omitempty"`
	LaneID     string `json:"lane_id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle,omitempty"`
	StartAt    string `json:"start_at"`
	EndAt      string `json:"end_at"`
	EntityKind string `json:"entity_kind,omitempty"`
	EntityID   string `json:"entity_id,omitempty"`
}

// FeatureGanttDep links two bars by execution or task blocking dependency.
type FeatureGanttDep struct {
	FromBarID  string `json:"from_bar_id"`
	ToBarID    string `json:"to_bar_id"`
	Kind       string `json:"kind"`
	IsCritical bool   `json:"is_critical"`
}

// FeatureGanttRunSummary aggregates a run_id batch (or ad-hoc/planned group).
type FeatureGanttRunSummary struct {
	StartAt      string `json:"start_at,omitempty"`
	Label        string `json:"label"`
	Status       string `json:"status"`
	RunID        string `json:"run_id"`
	EndAt        string `json:"end_at,omitempty"`
	StepCount    int    `json:"step_count"`
	RunningCount int    `json:"running_count"`
	QueuedCount  int    `json:"queued_count"`
	PlannedCount int    `json:"planned_count"`
	FailedCount  int    `json:"failed_count"`
	DoneCount    int    `json:"done_count"`
	TokensIn     int    `json:"tokens_in"`
	TokensOut    int    `json:"tokens_out"`
}

// FeatureGanttSnapshot is the complete backend payload for FeatureGanttView.
type FeatureGanttSnapshot struct {
	RootThought        canvasstore.Thought      `json:"root_thought"`
	ProjectedFinishAt  string                   `json:"projected_finish_at,omitempty"`
	BoardID            string                   `json:"board_id"`
	GeneratedAt        string                   `json:"generated_at"`
	CycleWarning       string                   `json:"cycle_warning,omitempty"`
	AvailableRoots     []FeatureRootOption      `json:"available_roots"`
	Nodes              []FeatureGanttNode       `json:"nodes"`
	Bars               []FeatureGanttBar        `json:"bars"`
	Milestones         []FeatureGanttMilestone  `json:"milestones"`
	Dependencies       []FeatureGanttDep        `json:"dependencies"`
	Runs               []FeatureGanttRunSummary `json:"runs"`
	EstimatedBuildSec  int                      `json:"estimated_build_sec"`
	CriticalPathSec    int                      `json:"critical_path_sec"`
	AheadEstimatedSec  int                      `json:"ahead_estimated_sec"`
	AheadInQueueCount  int                      `json:"ahead_in_queue_count"`
	EstimatedVerifySec int                      `json:"estimated_verify_sec"`
	HasDependencyCycle bool                     `json:"has_dependency_cycle"`
}

// BuildFeatureGantt aggregates past, live, queued, and planned build
// integration timeline data for a single root/feature/spec thought.
func BuildFeatureGantt(ctx context.Context, boardID, rootThoughtID string) (FeatureGanttSnapshot, error) {
	return buildFeatureGanttAt(ctx, boardID, rootThoughtID, time.Now().UTC())
}
