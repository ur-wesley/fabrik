package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

type subagentRunIn struct {
	Agent       string `json:"agent"`
	Prompt      string `json:"prompt"`
	Description string `json:"description,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	Target      string `json:"target,omitempty"`
	RepoPath    string `json:"repo_path,omitempty"`
	BoardID     string `json:"board_id,omitempty"`
}

// withSessionSubagentEnv forwards the session's subagent policy (recursion
// depth, allowlist, access mode, provider/model hints) into the canvasapi
// runner, so concurrent MCP sessions stay isolated from the process
// environment. Without a SessionConfig in ctx the runner reads FABRIK_* as
// before.
func withSessionSubagentEnv(ctx context.Context, in subagentRunIn) canvasapi.SubagentRunInput {
	runIn := canvasapi.SubagentRunInput{
		Agent:       in.Agent,
		Prompt:      in.Prompt,
		Description: in.Description,
		Provider:    in.Provider,
		Model:       in.Model,
		Target:      in.Target,
		RepoPath:    in.RepoPath,
		BoardID:     in.BoardID,
	}
	cfg, ok := SessionConfigFromContext(ctx)
	if !ok {
		return runIn
	}
	if runIn.RepoPath == "" {
		runIn.RepoPath = cfg.RepoPath
	}
	if runIn.BoardID == "" {
		runIn.BoardID = cfg.BoardID
	}
	allowed, hasAllowed := cfg.AllowedSubagents, cfg.HasAllowedSubagents
	if !hasAllowed {
		// No user allowlist: delegate to the full default build list. The build
		// agent's role default (scouts only) shapes its native subagent config
		// and prompt text, never this tool, so an explicit run of a builder or
		// tester still works.
		allowed = append([]string(nil), agentdef.DefaultBuildSubagents...)
		hasAllowed = true
	}
	runIn.Env = &canvasapi.SubagentEnvOverride{
		SubagentDepth:       cfg.SubagentDepth,
		HasSubagentDepth:    cfg.HasSubagentDepth,
		AllowedSubagents:    allowed,
		HasAllowedSubagents: hasAllowed,
		AccessMode:          cfg.AccessMode,
		SubagentModels:      cfg.SubagentModels,
		ParentProvider:      cfg.ParentProvider,
		ParentAgent:         cfg.ParentAgent,
		FastModel:           cfg.FastModel,
		HostToken:           cfg.HostToken,
		SessionID:           cfg.SessionID,
		TurnID:              cfg.TurnID,
		BoardID:             cfg.BoardID,
	}
	return runIn
}

// SubagentRun delegates one task to a Fabrik subagent on a (possibly
// cross-provider) target. It shares the canvasapi runner with the queue and
// workflow paths so recursion/permission/env rules stay identical.
func SubagentRun(ctx context.Context, in subagentRunIn) (canvasapi.SubagentRunOut, error) {
	runIn := withSessionSubagentEnv(ctx, in)
	onEvent, closeSink := newHostSubagentEventSink(ctx)
	defer closeSink()
	runIn.OnEvent = onEvent
	return canvasapi.RunSubagent(ctx, runIn)
}

// newHostSubagentEventSink returns a callback that forwards a child run's
// progress events to the live host control plane over hostipc, plus a close
// function that stops the worker and waits for it to drain. Without a host
// token, or with no reachable host descriptor, it returns (nil, no-op) so a
// standalone `fabrik mcp` keeps running exactly as before.
//
// The callback never blocks: events go into a buffered channel and a
// slow/offline host only loses events, never the subagent run. Terminal child
// outcomes (final result or failure) get a small bounded retry (3 attempts,
// short backoff) so a host 5xx on the persist path still leads to delivery
// via the host's tail-dedupe; progress chatter stays best-effort (1 attempt).
func newHostSubagentEventSink(ctx context.Context) (func(canvasacp.PatchEvent), func()) {
	noop := func() {}
	cfg := sessionConfigOrEnv(ctx)
	token := strings.TrimSpace(cfg.HostToken)
	if token == "" {
		return nil, noop
	}
	c, err := hostipc.LoadClient("")
	if err != nil {
		return nil, noop
	}
	client := c.WithToken(token)
	postCtx := context.WithoutCancel(ctx)
	turnID := strings.TrimSpace(cfg.TurnID)
	events := make(chan canvasacp.PatchEvent, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ev := range events {
			raw, merr := json.Marshal(map[string]any{"turn_id": turnID, "event": ev})
			if merr != nil {
				continue
			}
			attempts := 1
			if isTerminalSubagentEvent(ev) {
				attempts = 3
			}
			for attempt := 1; attempt <= attempts; attempt++ {
				reqCtx, cancel := context.WithTimeout(postCtx, 250*time.Millisecond)
				_, status, perr := client.Post(reqCtx, "/v1/subagent/event", raw)
				cancel()
				if perr == nil && status >= 200 && status < 300 {
					break
				}
				if attempt == attempts {
					break
				}
				time.Sleep(time.Duration(attempt) * 50 * time.Millisecond)
			}
		}
	}()
	var once sync.Once
	closeSink := func() {
		once.Do(func() {
			close(events)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		})
	}
	onEvent := func(ev canvasacp.PatchEvent) {
		select {
		case events <- ev:
		default:
		}
	}
	return onEvent, closeSink
}

// isTerminalSubagentEvent reports whether a child run event carries a final
// outcome worth persisting (error, or activity done/failed/finish). Only
// terminal events are retried on host 5xx; the host persists them via
// tail-dedupe while progress chatter stays best-effort.
func isTerminalSubagentEvent(ev canvasacp.PatchEvent) bool {
	if ev.Kind == canvasacp.EventKindError {
		return true
	}
	if ev.Kind != canvasacp.EventKindActivity {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(ev.Status)) {
	case "done", "failed", "finish":
		return true
	default:
		return false
	}
}

func handleSubagentRun(ctx context.Context,
	_ *mcp.CallToolRequest, in subagentRunIn) (*mcp.CallToolResult, canvasapi.SubagentRunOut, error) {
	out, err := SubagentRun(ctx, in)
	if err != nil {
		return subagentErrorResult(out, err), out, nil
	}
	return nil, out, nil
}

// subagentErrorResult renders a rejected run as a tool error that keeps the
// typed payload: the machine code and the "did you mean" suggestions stay in the
// structured result, so a host can retry with a valid target instead of guessing
// from a bare message.
func subagentErrorResult(out canvasapi.SubagentRunOut, err error) *mcp.CallToolResult {
	msg := err.Error()
	if code := strings.TrimSpace(out.ErrorCode); code != "" {
		msg = code + ": " + msg
	}
	if len(out.Suggestions) > 0 {
		msg += " (suggestions: " + strings.Join(out.Suggestions, ", ") + ")"
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}
}

// SubagentTargets lists the targets a subagent run may address: the built-in
// ACP providers plus the effective agent instances, with their driver, health
// and model ids.
func SubagentTargets(ctx context.Context) []canvasapi.SubagentTarget {
	return canvasapi.SubagentTargets(ctx)
}

func handleSubagentTargets(ctx context.Context,
	_ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []canvasapi.SubagentTarget, error) {
	return nil, SubagentTargets(ctx), nil
}
