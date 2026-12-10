package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// sessionSwitchOrchestratorAlias is the build-queue orchestrator name as agents
// ask for it. A chat session's orchestrator is the canvas agent: it shapes and
// delegates board work and never edits code, so the alias resolves there.
const sessionSwitchOrchestratorAlias = "orchestrator"

// SessionAgentSwitch is an agent-initiated request to switch this chat
// session's primary agent for the next turn.
type SessionAgentSwitch struct { //nolint:govet // fieldalignment: JSON shape mirrors the MCP tool input.
	Agent          string `json:"agent"`
	Reason         string `json:"reason,omitempty"`
	ContinuePrompt string `json:"continue_prompt,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
}

// SessionAgentSwitchResult reports the applied switch: the agent the next turn
// runs as and whether a continue prompt was queued.
type SessionAgentSwitchResult struct {
	Agent  string `json:"agent"`
	OK     bool   `json:"ok"`
	Queued bool   `json:"queued"`
}

// normalizeSessionSwitchAgent resolves a requested primary agent to the
// canonical chat agent name, accepting the build-queue orchestrator as an alias
// of the chat-side (canvas) orchestrator.
func normalizeSessionSwitchAgent(agent string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(agent), sessionSwitchOrchestratorAlias) {
		return canvasstore.CanvasAgentCanvas, nil
	}
	return canvasstore.NormalizeCanvasAgent(agent)
}

// switchAgentNeedsWrite reports whether a primary agent edits the repository on
// its own, so a read-only session refuses the switch instead of silently
// running a downgraded agent.
func switchAgentNeedsWrite(agent string) bool {
	switch agent {
	case canvasstore.CanvasAgentGeneral, canvasstore.CanvasAgentCanvas, canvasstore.CanvasAgentBuild:
		return true
	default:
		return false
	}
}

// sessionSwitchAccessMode resolves the access mode a session actually runs
// with, falling back to the configured default like hydrateHandle does.
func sessionSwitchAccessMode(ctx context.Context, sess canvasstore.ACPSession) string {
	am := strings.TrimSpace(sess.AccessMode)
	if am == "" {
		if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil &&
			strings.TrimSpace(cfg.ACP.DefaultAccessMode) != "" {
			am = cfg.ACP.DefaultAccessMode
		} else {
			am = canvasstore.AccessModeFull
		}
	}
	if norm, err := canvasstore.NormalizeAccessMode(am); err == nil {
		return norm
	}
	return am
}

// sessionSwitchTitle renders the activity line for a switch and the reason that
// prompted it.
func sessionSwitchTitle(agent, reason string) string {
	title := "Switched to " + agent
	if r := strings.TrimSpace(reason); r != "" {
		title += ": " + r
	}
	return title
}

// sessionSwitchActivityJSON renders the persisted activity marker the chat feed
// replays after a reload.
func sessionSwitchActivityJSON(agent, reason string) string {
	raw, err := json.Marshal([]PatchEvent{{
		Kind:   canvasacp.EventKindActivity,
		Title:  sessionSwitchTitle(agent, reason),
		Status: "done",
		TS:     time.Now().UnixMilli(),
	}})
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// SwitchSessionAgent applies an agent-initiated primary-agent switch to a chat
// session. It records the new agent on the session through the same path the
// chat UI uses (so the provider adapter reports agentChanged and the next turn
// runs as that agent), records an activity entry naming the switch, and enqueues
// continue_prompt as the next user turn so the flow continues without the user
// retyping.
//
// A read-only session refuses agents that write to the repository; the error
// names the agents it may still switch to.
func SwitchSessionAgent(sessionID string, req SessionAgentSwitch) (SessionAgentSwitchResult, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		sid = strings.TrimSpace(req.SessionID)
	}
	if sid == "" {
		return SessionAgentSwitchResult{}, errors.New("fabrik: session id is required")
	}
	if strings.TrimSpace(req.Agent) == "" {
		return SessionAgentSwitchResult{}, errors.New("fabrik: session_switch_agent needs an agent")
	}
	agent, err := normalizeSessionSwitchAgent(req.Agent)
	if err != nil {
		return SessionAgentSwitchResult{}, err
	}
	ctx := background()
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return SessionAgentSwitchResult{}, err
	}
	if sessionSwitchAccessMode(ctx, sess) == canvasstore.AccessModeReadOnly && switchAgentNeedsWrite(agent) {
		return SessionAgentSwitchResult{}, fmt.Errorf(
			"fabrik: session %s is read-only: cannot switch to agent %q "+
				"(read-only sessions can switch to %s or %s)",
			sid, agent, canvasstore.CanvasAgentDiscuss, canvasstore.CanvasAgentArchitect,
		)
	}
	if _, serr := SetChatAgent(sid, agent); serr != nil {
		return SessionAgentSwitchResult{}, serr
	}
	recordSessionSwitchActivity(ctx, sid, sess.BoardID, agent, req.Reason)

	res := SessionAgentSwitchResult{OK: true, Agent: agent}
	prompt := strings.TrimSpace(req.ContinuePrompt)
	if prompt == "" {
		return res, nil
	}
	if _, qerr := canvasstore.EnqueueChatMessage(ctx, sid, prompt, ""); qerr != nil {
		return res, qerr
	}
	res.Queued = true
	// The agent asks for the switch from inside its own turn, so the queue
	// normally drains when that turn ends. An idle session needs the wake.
	if !GetActiveChatTurn(sid).Active {
		if cont := controlContinuation(); cont.triggerDrain != nil {
			cont.triggerDrain(strings.TrimSpace(sess.BoardID), sid)
		}
	}
	return res, nil
}

// recordSessionSwitchActivity records the switch in the activity feed: a live
// synthetic event when a turn is streaming, plus a persisted marker message so
// the feed shows it across reloads.
func recordSessionSwitchActivity(ctx context.Context, sessionID, boardID, agent, reason string) {
	title := sessionSwitchTitle(agent, reason)
	sid := strings.TrimSpace(sessionID)
	defaultActiveTurns.emitSynthetic(sid, "", PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Title:  title,
		Status: "done",
		TS:     time.Now().UnixMilli(),
	})
	if _, err := canvasstore.AppendChatMessage(ctx, sid, "assistant", "", "",
		sessionSwitchActivityJSON(agent, reason)); err != nil {
		log.Printf("canvasapi: record agent switch for session %s: %v", sid, err)
	}
	emitControlEvent(CanvasEventBoardChanged, boardID, sid, map[string]any{
		"agent": agent, "reason": strings.TrimSpace(reason), "switched_by": "agent",
	})
}

// switchAgent handles the host dispatch action session.switch_agent: the agent
// running the caller's chat turn asks to continue as another primary agent. The
// non-admin caller's session is the one the token names; an admin caller may
// name any session in the body.
func (in queueAction) switchAgent() (int, any) {
	return HostSessionAgentSwitch(strings.TrimSpace(in.sess.ID), in.admin, SessionAgentSwitch{
		Agent:          in.req.Agent,
		Reason:         in.req.Reason,
		ContinuePrompt: in.req.ContinuePrompt,
		SessionID:      in.req.SessionID,
	})
}

// HostSessionAgentSwitch serves the host control-plane action a `fabrik mcp`
// subprocess uses to switch its own chat session's agent. The caller's session
// comes from the verified token claim; an admin token may name any session.
func HostSessionAgentSwitch(sessionID string, admin bool, req SessionAgentSwitch) (int, any) {
	sid := strings.TrimSpace(sessionID)
	if admin {
		if explicit := strings.TrimSpace(req.SessionID); explicit != "" {
			sid = explicit
		}
	}
	req.SessionID = sid
	res, err := SwitchSessionAgent(sid, req)
	if err == nil {
		return http.StatusOK, map[string]any{"ok": res.OK, "agent": res.Agent, "queued": res.Queued}
	}
	status := http.StatusBadRequest
	if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "unknown session") {
		status = http.StatusUnauthorized
	} else if strings.Contains(err.Error(), "is read-only") {
		status = http.StatusForbidden
	}
	return status, map[string]any{"ok": false, "error": err.Error()}
}
