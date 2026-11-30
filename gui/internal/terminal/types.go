package terminal

import "time"

const (
	// EventOutput emits coalesced UTF-8 chunks from an active PTY session.
	EventOutput = "terminal-output"
	// EventState emits session metadata updates (running task, title, exit).
	EventState = "terminal-state"

	ringBufferBytes = 256 * 1024
	flushInterval   = 12 * time.Millisecond
	maxBatchBytes   = 64 * 1024
	pollInterval    = 400 * time.Millisecond
	defaultCols     = 80
	defaultRows     = 24
)

// ShellProfile describes a shell executable available on the host.
type ShellProfile struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	Icon      string   `json:"icon"`
	Available bool     `json:"available"`
	Default   bool     `json:"default"`
}

// CreateRequest specifies parameters to spawn a project terminal session.
type CreateRequest struct {
	RepoPath   string `json:"repo_path"`
	WorkingDir string `json:"working_dir,omitempty"`
	ShellID    string `json:"shell_id"`
	Title      string `json:"title"`
	Command    string `json:"command,omitempty"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

// SessionInfo is the serializable snapshot of one terminal PTY session.
type SessionInfo struct {
	ID            string `json:"id"`
	RepoPath      string `json:"repo_path"`
	ShellID       string `json:"shell_id"`
	ShellLabel    string `json:"shell_label"`
	Title         string `json:"title"`
	PID           int    `json:"pid"`
	Cols          int    `json:"cols"`
	Rows          int    `json:"rows"`
	Status        string `json:"status"`
	RunningTask   bool   `json:"running_task"`
	ActiveCommand string `json:"active_command,omitempty"`
	TaskStartedAt string `json:"task_started_at,omitempty"`
	ExitCode      *int   `json:"exit_code,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// OutputEvent is emitted via Wails events for coalesced PTY output.
type OutputEvent struct {
	SessionID string `json:"session_id"`
	RepoPath  string `json:"repo_path"`
	Data      string `json:"data"`
	Seq       int64  `json:"seq"`
}

// StateEvent is emitted via Wails events whenever session state changes.
type StateEvent struct {
	Session SessionInfo `json:"session"`
}
