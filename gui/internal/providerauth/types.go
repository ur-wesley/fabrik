package providerauth

import "time"

const (
	// EventOutput emits PTY output chunks from an active provider-auth session.
	EventOutput = "provider-auth-output"
	// EventState emits session metadata updates (running, exit).
	EventState = "provider-auth-state"

	ringBufferBytes = 256 * 1024
	flushInterval   = 16 * time.Millisecond
	maxBatchBytes   = 64 * 1024
	defaultCols     = 80
	defaultRows     = 24

	// defaultExitPruneGrace keeps an exited session addressable long enough for a connected client to read its
	// exit code and last output, then drops it so a client that never calls Close cannot leak sessions.
	defaultExitPruneGrace = time.Minute
)

// SessionInfo is the serializable snapshot of one provider-auth PTY session.
type SessionInfo struct {
	ID        string `json:"id"`
	Provider  string `json:"provider"`
	Mode      string `json:"mode"`
	Status    string `json:"status"`
	ExitCode  *int   `json:"exit_code,omitempty"`
	Cols      int    `json:"cols"`
	Rows      int    `json:"rows"`
	CreatedAt string `json:"created_at"`
	Error     string `json:"error,omitempty"`
}

// OutputEvent is emitted via Wails events for PTY output.
type OutputEvent struct {
	SessionID string `json:"session_id"`
	Provider  string `json:"provider"`
	Data      string `json:"data"`
	Seq       int64  `json:"seq"`
}

// StateEvent is emitted via Wails events whenever session state changes.
type StateEvent struct {
	Session SessionInfo `json:"session"`
}
