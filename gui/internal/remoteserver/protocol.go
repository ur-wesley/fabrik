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

// Client kinds a hello frame may declare. An empty client kind is treated as
// desktop, so existing desktop clients keep the strict version rule.
const (
	ClientKindDesktop = "desktop"
	ClientKindMobile  = "mobile"
)

// Hello is exchanged once at the start of a connection. The client sends its
// protocol, app version and, optionally, SinceSeq: the server replays events
// after that sequence (or sends resync) before any other frame. 0 means live
// events only. The server's reply leaves SinceSeq unset.
//
// ClientKind is sent only by clients that opt in (currently "mobile"). An
// empty or "desktop" value keeps the strict major.minor version check. A
// "mobile" client speaking protocol 1 with a non-empty AppVersion may connect
// across desktop minor/dev version differences; the server still reports its
// own AppVersion in the hello reply.
type Hello struct {
	Type       string `json:"type"`
	Protocol   int    `json:"protocol"`
	AppVersion string `json:"app_version"`
	ClientKind string `json:"client_kind,omitempty"`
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

// HelloAcceptable reports whether a client's hello may proceed on this server.
// Protocol must match exactly. Desktop clients (empty ClientKind or "desktop")
// keep the strict CompatibleVersions rule. Mobile clients speaking the current
// protocol with a non-empty AppVersion are accepted across minor and dev
// version differences, so an Android app release can talk to any protocol-1
// host.
func HelloAcceptable(h Hello, serverVersion string) bool {
	if h.Protocol != ProtocolVersion {
		return false
	}
	if CompatibleVersions(h.AppVersion, serverVersion) {
		return true
	}
	return h.ClientKind == ClientKindMobile && strings.TrimSpace(h.AppVersion) != ""
}

// PermissionsMethod is the builtin call that returns the caller's effective permissions (PermissionsView).
// Every device may call it; it is answered by the server, not dispatched.
const PermissionsMethod = "$server.Permissions"
