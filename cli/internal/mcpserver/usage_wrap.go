package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/trim2"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
	"github.com/ur-wesley/fabrik/cli/internal/usage"
)

// wrapTool wraps one handler with the process environment as its session
// config. Prefer wrapToolWithConfig for servers built from an explicit config.
func wrapTool[T any, U any](name string,
	h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error),
) func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error) {
	return wrapToolWithConfig(name, SessionConfigFromEnv(), h)
}

// wrapToolWithConfig injects cfg into every tool call's context, so each
// handler (and the trimming/usage layers below it) resolves the working
// directory, trim mode and FABRIK_* policy from the session instead of the
// process globals.
func wrapToolWithConfig[T any, U any](name string, cfg SessionConfig,
	h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error),
) func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error) {
	return func(ctx context.Context, req *mcp.CallToolRequest, in T) (*mcp.CallToolResult, U, error) {
		ctx = WithSessionConfig(ctx, cfg)
		// Recheck at dispatch, including direct tool registrations left over
		// from an earlier runtime and the inner fabrik_call transport.
		if cfg.SessionID != "" && name != "fabrik_search" && name != "fabrik_call" {
			mode, _, err := canvasstore.ChatPolicy(ctx, cfg.SessionID, cfg.TurnID)
			if err != nil {
				var zero U
				return nil, zero, err
			}
			if mode == "read" || mode == "tools" {
				p, err := currentChatPolicy(ctx)
				if err != nil || p.turnPolicy != mode || !p.allows(name) {
					var zero U
					return nil, zero, fmt.Errorf("operation %q is unavailable for this turn", name)
				}
			}
		}
		start := time.Now()
		res, out, err := h(ctx, req, in)
		isErr := err != nil
		if res != nil && res.IsError {
			isErr = true
		}
		if err == nil && res != nil && !isErr {
			maybeTrimMCPResult(ctx, name, res)
		}
		recordMCPToolUsage(ctx, req, name, time.Since(start), isErr)
		return res, out, err
	}
}

// recordMCPToolUsage hands one usage event to the usage package's bounded
// background writer. It never blocks the tool response: when the queue is full
// the event is dropped and counted, so telemetry can never slow a tool down.
func recordMCPToolUsage(
	ctx context.Context, req *mcp.CallToolRequest, name string, elapsed time.Duration, isErr bool,
) {
	if usage.Disabled() {
		return
	}
	wd, werr := sessionCwd(ctx)
	if werr != nil {
		return
	}
	//nolint:errcheck // best-effort usage telemetry; tool results are unaffected.
	_ = usage.RecordMCPTool(ctx, name, elapsed, isErr, wd, actorFrom(req))
}

func maybeTrimMCPResult(ctx context.Context, toolName string, res *mcp.CallToolResult) {
	mode := strings.TrimSpace(sessionConfigOrEnv(ctx).Trim2Mode)
	if mode == "" || strings.EqualFold(mode, "off") {
		return
	}
	point := trimproxy.NormalizeInMode(mode)
	for _, c := range res.Content {
		tc, ok := c.(*mcp.TextContent)
		if !ok || len(tc.Text) < 512 || strings.Count(tc.Text, "\n") < 40 {
			continue
		}
		trimmed := trim2.Compress(tc.Text, toolName, trim2.Options{
			Point:           point,
			AnnotateOmitted: true,
		})
		if !trimmed.Unchanged && trimmed.RemovedLines > 0 && len(trimmed.Output) < len(tc.Text) {
			tc.Text = trimmed.Output
		}
	}
}

func addTool[T any, U any](s *mcp.Server, cfg SessionConfig, name, desc string,
	h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc}, wrapToolWithConfig(name, cfg, h))
}
