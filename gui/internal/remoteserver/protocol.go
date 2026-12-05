package remoteserver

import (
	"encoding/json"
	"strings"
)

// ProtocolVersion is the wire protocol version spoken by this server.
const ProtocolVersion = 1

// Frame types. Every frame is a JSON object whose "type" field is one of these.
const (
	FrameHello  = "hello"
	FrameCall   = "call"
	FrameResult = "result"
	FrameCancel = "cancel"
	FrameEvent  = "event"
	FrameResync = "resync"
	FrameBye    = "bye"
	// frameResume is no longer a client frame. Resume is part of hello, so a
	// resume frame after hello is a protocol error.
	frameResume = "resume"
)

// Bye reasons.
const (
	ByeRevoked         = "revoked"
	ByeVersionMismatch = "version-mismatch"
	ByeShutdown        = "shutdown"
	ByeProtocolError   = "protocol-error"
)

// Hello is exchanged once at the start of a connection. The client sends its
// protocol, app version and, optionally, SinceSeq: the server replays events
// after that sequence (or sends resync) before any other frame. 0 means live
// events only. The server's reply leaves SinceSeq unset.
type Hello struct {
	Type       string `json:"type"`
	Protocol   int    `json:"protocol"`
	AppVersion string `json:"app_version"`
	ServerID   string `json:"server_id"`
	// BootID is random per server instance. A client that sees it change knows
	// the sequence numbers restarted and must resync.
	BootID   string `json:"boot_id,omitempty"`
	SinceSeq uint64 `json:"since_seq,omitempty"`
}

// Call invokes a dispatchable method. ID correlates the Result.
type Call struct {
	Type   string            `json:"type"`
	ID     string            `json:"id"`
	Method string            `json:"method"`
	Args   []json.RawMessage `json:"args"`
}

// Result answers a Call. Value is set when OK; Error when not OK.
type Result struct {
	Type  string          `json:"type"`
	ID    string          `json:"id"`
	OK    bool            `json:"ok"`
	Value json.RawMessage `json:"value,omitempty"`
	Error string          `json:"error,omitempty"`
}

// Cancel asks the server to cancel the in-flight call with ID.
type Cancel struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// EventFrame carries one broadcast event.
type EventFrame struct {
	Type string          `json:"type"`
	Seq  uint64          `json:"seq"`
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
}

// Resync tells the client that events after its sequence were discarded, so it
// must reload state. LastSeq is the newest sequence the server has.
type Resync struct {
	Type    string `json:"type"`
	LastSeq uint64 `json:"last_seq"`
}

// Bye is the last frame the server sends before closing for a reason.
type Bye struct {
	Type       string `json:"type"`
	Reason     string `json:"reason"`
	AppVersion string `json:"app_version,omitempty"`
}

// envelope peeks the frame type before the full frame is decoded.
type envelope struct {
	Type string `json:"type"`
}

// CompatibleVersions reports whether two app versions may talk to each other:
// the major.minor parts must be equal. "dev" matches only "dev".
func CompatibleVersions(a, b string) bool {
	if a == "dev" || b == "dev" {
		return a == b
	}
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	if len(pa) < 2 || len(pb) < 2 {
		return false
	}
	return pa[0] == pb[0] && pa[1] == pb[1]
}

// PermissionsMethod is the builtin call that returns the caller's effective permissions (PermissionsView).
// Every device may call it; it is answered by the server, not dispatched.
const PermissionsMethod = "$server.Permissions"
