// Child-session MCP wiring and permission policy for delegated subagent runs.
//
// A subagent session is a first-class Fabrik session: it gets the built-in
// Fabrik MCP server (so board, issue, and memory tools work on every driver)
// and it answers its own permission prompts, because a delegated run is
// headless and has nobody to ask.
package canvasapi

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

// subagentChildFabrikMCPServers is the single MCP server a child session
// receives: the built-in Fabrik server the parent chat uses, scoped to the
// child's board, repo, depth, and access mode.
func subagentChildFabrikMCPServers(
	ctx context.Context, in subagentSessionStart,
) []canvasacp.RuntimeMCPServer {
	root := ""
	if repo := strings.TrimSpace(in.repoPath); repo != "" {
		root = connectors.FabrikRepoRootContext(ctx, repo)
	}
	for _, target := range buildMCPProbeTargets(root, nil) {
		if !strings.EqualFold(strings.TrimSpace(target.Name), "fabrik") {
			continue
		}
		transport := strings.TrimSpace(target.Transport)
		if transport == "" {
			transport = "stdio"
		}
		return []canvasacp.RuntimeMCPServer{{
			Name:      "fabrik",
			Transport: transport,
			Command:   append([]string(nil), target.Command...),
			Env:       subagentChildMCPEnv(in),
			Enabled:   true,
		}}
	}
	return nil
}

// subagentChildMCPEnv is the `fabrik mcp` environment of a child session. It
// scopes the child's own board, repo, depth, and access mode, and carries the
// host callback context (FABRIK_HOST_TOKEN and friends) the process running the
// parent's MCP server already holds, so child tool calls reach the live host.
func subagentChildMCPEnv(in subagentSessionStart) map[string]string {
	env := map[string]string{
		"FABRIK_MCP_TOOLS":          "all",
		canvasacp.FabrikMCPAgentEnv: "1",
	}
	if board := strings.TrimSpace(in.boardID); board != "" {
		env["FABRIK_BOARD_ID"] = board
	}
	if repo := strings.TrimSpace(in.repoPath); repo != "" {
		env["FABRIK_REPO_PATH"] = repo
	}
	env["FABRIK_SUBAGENT_DEPTH"] = strconv.Itoa(in.depth + 1)
	if mode := strings.TrimSpace(in.accessMode); mode != "" {
		env["FABRIK_ACCESS_MODE"] = mode
	}
	if provider := strings.TrimSpace(in.provider); provider != "" {
		env["FABRIK_PARENT_PROVIDER"] = provider
	}
	if agent := strings.TrimSpace(in.agent); agent != "" {
		env["FABRIK_PARENT_AGENT"] = agent
	}
	for _, key := range []string{
		"FABRIK_HOST_TOKEN", "FABRIK_SESSION_ID", "FABRIK_TURN_ID", "FABRIK_CANVAS_DIR",
	} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			env[key] = value
		}
	}
	return env
}

// subagentChildPermissionDecision answers one child permission request: a
// read-only child never writes or executes, and every other request is allowed
// once so the headless child keeps moving.
func subagentChildPermissionDecision(accessMode string, perm *canvasacp.PermissionRequest) (string, string) {
	if subagentChildReadOnly(accessMode) && subagentPermissionNeedsWrite(perm) {
		return "reject", "fabrik: subagent session is read-only"
	}
	return "once", ""
}

// subagentChildReadOnly reports whether a child session may only read.
func subagentChildReadOnly(accessMode string) bool {
	mode := strings.ToLower(strings.TrimSpace(accessMode))
	return mode == canvasstore.AccessModeReadOnly || mode == "readonly"
}

// subagentPermissionNeedsWrite reports whether a permission request mutates the
// workspace or runs a command. It covers the action names the ACP, opencode, and
// claude drivers emit.
func subagentPermissionNeedsWrite(perm *canvasacp.PermissionRequest) bool {
	if perm == nil {
		return false
	}
	if perm.Edit != nil || strings.TrimSpace(perm.Command) != "" {
		return true
	}
	action := strings.ToLower(strings.TrimSpace(perm.Action))
	for _, stem := range []string{
		"edit", "write", "exec", "bash", "shell", "command", "delete", "move",
		"create", "patch", "apply", "rm ", "terminal",
	} {
		if strings.Contains(action, stem) {
			return true
		}
	}
	return false
}

// streamSubagentChildReply drains one child turn, answering the child's
// permission requests by its own access mode and forwarding its questions to
// the parent chat (safe default when unanswered) before the shared subagent
// stream helper sees them.
func streamSubagentChildReply(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ch <-chan canvasacp.PatchEvent,
	onEvent func(canvasacp.PatchEvent),
	forward subagentPromptForwarder,
) (reply string, tokensIn, tokensOut int, err error) {
	relay := subagentChildEventRelay(ctx, interactive, handle, ch)
	return streamSubagentReplyWithEvents(ctx, interactive, handle, relay, onEvent, forward)
}

// subagentChildEventRelay answers the child's permission prompts and forwards
// every other event downstream. A subagent is headless: forwarding a prompt
// would park the turn until the provider times out.
func subagentChildEventRelay(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ch <-chan canvasacp.PatchEvent,
) <-chan canvasacp.PatchEvent {
	out := make(chan canvasacp.PatchEvent)
	go func() {
		defer close(out)
		for ev := range ch {
			if replySubagentChildPermission(ctx, interactive, handle, ev) {
				continue
			}
			select {
			case out <- ev:
			case <-ctx.Done():
				// The consumer stopped: drain the provider stream so it can
				// finish its turn instead of blocking on an abandoned channel.
				for range ch { //nolint:revive // draining an abandoned provider stream.
				}
				return
			}
		}
	}()
	return out
}

// replySubagentChildPermission answers one permission event and reports whether
// it consumed the event.
func replySubagentChildPermission(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ev canvasacp.PatchEvent,
) bool {
	if ev.Kind != canvasacp.EventKindPermission || ev.Permission == nil || interactive == nil {
		return false
	}
	permID := strings.TrimSpace(ev.Permission.ID)
	if permID == "" {
		return false
	}
	decision, message := subagentChildPermissionDecision(handle.AccessMode, ev.Permission)
	//nolint:errcheck,gosec // best-effort headless reply; a failed write surfaces as a provider stream error.
	interactive.ReplyPermission(ctx, handle, permID, decision, message)
	return true
}
