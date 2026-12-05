package scheduler

import (
	"context"
	"encoding/json"

	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

type WorkflowDefinition = flowcatalog.PresetDefinition

type StepOutput struct {
	Stderr     string          `json:"stderr,omitempty"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Port       string          `json:"port,omitempty"`
	Stdout     string          `json:"stdout,omitempty"`
	NodeID     string          `json:"node_id"`
	Error      string          `json:"error,omitempty"`
	StartedAt  string          `json:"started_at,omitempty"`
	FinishedAt string          `json:"finished_at,omitempty"`
	Payload    json.RawMessage `json:"payload"`
	ExitCode   int             `json:"exit_code,omitempty"`
	Attempt    int             `json:"attempt,omitempty"`
	DurationMs int64           `json:"duration_ms,omitempty"`
}

const (
	StepStatusPending      = "pending"
	StepStatusRunning      = "running"
	StepStatusPassed       = "passed"
	StepStatusFailed       = "failed"
	StepStatusWaitingHuman = "waiting_human"
	StepStatusSkipped      = "skipped"
)

// SubagentRunRequest passes compiled prompt and node context to a real ACP executor.
type SubagentRunRequest struct {
	RunID          string
	RepoPath       string
	IssueID        string
	CompiledPrompt string
	Node           flowcatalog.PresetNode
}

// SubagentRunner executes a subagent node (typically via canvasacp).
type SubagentRunner func(ctx context.Context, req SubagentRunRequest) (StepOutput, error)

// WikiOpRequest passes configured Wiki UI options from fabrik.wiki_ops to a WikiRunner.
type WikiOpRequest struct {
	OnLog       func(stream, chunk string)
	Model       string
	SiteDir     string
	Mode        string
	Provider    string
	Op          string
	Question    string
	OutDir      string
	RepoPath    string
	Concurrency int
	Fresh       bool
	RootLLMsTxt bool
	FailIfStale bool
	Site        bool
	Replan      bool
}

// WorkflowNotifyEvent carries desktop/UI notification info emitted by connector.notify.
type WorkflowNotifyEvent struct {
	RunID    string `json:"run_id"`
	NodeID   string `json:"node_id"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Level    string `json:"level,omitempty"`
	RepoPath string `json:"repo_path,omitempty"`
}

// WorkflowRunOptions starts a workflow execution.
type WorkflowRunOptions struct {
	RTK            *connectors.ShellRTKOptions
	TriggerPayload map[string]any
	Inputs         map[string]any
	TriggerRef     string
	TriggerKind    string
	TriggerNodeID  string
	IssueID        string
	ResumeNode     string
	ResumePort     string
	HumanChoice    string
	RepoPath       string
	RunID          string
	Depth          int
	DryRun         bool
}

// WorkflowLogChunk carries incremental stdout/stderr from a running step.
type WorkflowLogChunk struct {
	RunID     string `json:"run_id"`
	NodeID    string `json:"node_id"`
	Stream    string `json:"stream"`
	Chunk     string `json:"chunk"`
	Timestamp string `json:"timestamp"`
}

// WorkflowEvent is emitted for live UI/CLI progress.
type WorkflowEvent struct {
	RunID      string     `json:"run_id"`
	RepoPath   string     `json:"repo_path,omitempty"`
	NodeID     string     `json:"node_id"`
	NodeKind   string     `json:"node_kind"`
	Title      string     `json:"title,omitempty"`
	Status     string     `json:"status"`
	Message    string     `json:"message,omitempty"`
	Output     StepOutput `json:"output,omitempty"`
	Attempt    int        `json:"attempt,omitempty"`
	DurationMs int64      `json:"duration_ms,omitempty"`
}
