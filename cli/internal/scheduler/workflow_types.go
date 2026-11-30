package scheduler

import (
	"context"
	"encoding/json"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

type WorkflowDefinition = flowcatalog.PresetDefinition

type StepOutput struct {
	NodeID     string          `json:"node_id"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Port       string          `json:"port,omitempty"`
	Payload    json.RawMessage `json:"payload"`
	Stdout     string          `json:"stdout,omitempty"`
	Stderr     string          `json:"stderr,omitempty"`
	ExitCode   int             `json:"exit_code,omitempty"`
	Error      string          `json:"error,omitempty"`
	Attempt    int             `json:"attempt,omitempty"`
	DurationMs int64           `json:"duration_ms,omitempty"`
	StartedAt  string          `json:"started_at,omitempty"`
	FinishedAt string          `json:"finished_at,omitempty"`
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
	Node           flowcatalog.PresetNode
	RepoPath       string
	IssueID        string
	CompiledPrompt string
}

// SubagentRunner executes a subagent node (typically via canvasacp).
type SubagentRunner func(ctx context.Context, req SubagentRunRequest) (StepOutput, error)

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
	RunID       string
	RepoPath    string
	IssueID     string
	TriggerRef  string
	ResumeNode  string
	ResumePort  string
	HumanChoice string
	DryRun      bool
}

// WorkflowEvent is emitted for live UI/CLI progress.
type WorkflowEvent struct {
	RunID      string     `json:"run_id"`
	NodeID     string     `json:"node_id"`
	NodeKind   string     `json:"node_kind"`
	Title      string     `json:"title,omitempty"`
	Status     string     `json:"status"`
	Attempt    int        `json:"attempt,omitempty"`
	DurationMs int64      `json:"duration_ms,omitempty"`
	Message    string     `json:"message,omitempty"`
	Output     StepOutput `json:"output,omitempty"`
}