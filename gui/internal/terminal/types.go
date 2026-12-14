package terminal

import "time"

const (
	// EventOutput emits coalesced UTF-8 chunks from an active PTY session.
	EventOutput = "terminal-output"
	// EventState emits session metadata updates (running task, title, exit).
	EventState = "terminal-state"

	ringBufferBytes = 256 * 1024
	flushInterval   = 16 * time.Millisecond
	maxBatchBytes   = 64 * 1024
	pollInterval    = 400 * time.Millisecond
	// procTableTTL matches the poll cadence: one manager-wide process-table
	// snapshot serves every open terminal session per tick.
	procTableTTL = pollInterval
	defaultCols     = 80
	defaultRows     = 24
)

// ShellProfile describes a shell executable available on the host.
type ShellProfile struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Command   string   `json:"command"`
	Icon      string   `json:"icon"`
	Args      []string `json:"args"`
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
	ExitCode      *int   `json:"exit_code,omitempty"`
	ActiveCommand string `json:"active_command,omitempty"`
	RepoPath      string `json:"repo_path"`
	ShellID       string `json:"shell_id"`
	ShellLabel    string `json:"shell_label"`
	Title         string `json:"title"`
	CreatedAt     string `json:"created_at"`
	ID            string `json:"id"`
	Status        string `json:"status"`
	TaskStartedAt string `json:"task_started_at,omitempty"`
	Cols          int    `json:"cols"`
	Rows          int    `json:"rows"`
	PID           int    `json:"pid"`
	RunningTask   bool   `json:"running_task"`
}

// BufferSnapshot is the replay buffer together with the sequence number of its last chunk.
type BufferSnapshot struct {
	Data string `json:"data"`
	Seq  int64  `json:"seq"`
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
