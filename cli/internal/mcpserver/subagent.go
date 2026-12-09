package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

type subagentRunIn struct {
	Agent       string `json:"agent"`
	Prompt      string `json:"prompt"`
	Description string `json:"description,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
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
	runIn.Env = &canvasapi.SubagentEnvOverride{
		SubagentDepth:       cfg.SubagentDepth,
		HasSubagentDepth:    cfg.HasSubagentDepth,
		AllowedSubagents:    cfg.AllowedSubagents,
		HasAllowedSubagents: cfg.HasAllowedSubagents,
		AccessMode:          cfg.AccessMode,
		SubagentModels:      cfg.SubagentModels,
		ParentProvider:      cfg.ParentProvider,
		ParentAgent:         cfg.ParentAgent,
		FastModel:           cfg.FastModel,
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
// slow/offline host only loses events, never the subagent run.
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
			reqCtx, cancel := context.WithTimeout(postCtx, 250*time.Millisecond)
			//nolint:errcheck // best-effort progress forwarding; a missing host is not a run failure.
			_, _, _ = client.Post(reqCtx, "/v1/subagent/event", raw)
			cancel()
		}
	}()
	var once sync.Once
	closeSink := func() {
		once.Do(func() {
			close(events)
			select {
			case <-done:
			case <-time.After(500 * time.Millisecond):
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

func handleSubagentRun(ctx context.Context,
	_ *mcp.CallToolRequest, in subagentRunIn) (*mcp.CallToolResult, canvasapi.SubagentRunOut, error) {
	out, err := SubagentRun(ctx, in)
	if err != nil {
		return nil, out, err
	}
	return nil, out, nil
}
