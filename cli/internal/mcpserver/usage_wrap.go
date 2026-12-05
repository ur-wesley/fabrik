package mcpserver

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/trim2"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
	"github.com/ur-wesley/fabrik/cli/internal/usage"
)

func wrapTool[T any, U any](name string,
	h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error),
) func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error) {
	return func(ctx context.Context, req *mcp.CallToolRequest, in T) (*mcp.CallToolResult, U, error) {
		start := time.Now()
		res, out, err := h(ctx, req, in)
		isErr := err != nil
		if res != nil && res.IsError {
			isErr = true
		}
		if err == nil && res != nil && !isErr {
			maybeTrimMCPResult(name, res)
		}
		if wd, werr := os.Getwd(); werr == nil {
			if rerr := usage.RecordMCPTool(ctx, name, time.Since(start), isErr, wd, actorFrom(req)); rerr != nil {
				_ = rerr // Best-effort usage telemetry; tool results are unaffected.
			}
		}
		return res, out, err
	}
}

func maybeTrimMCPResult(toolName string, res *mcp.CallToolResult) {
	mode := strings.TrimSpace(os.Getenv("FABRIK_TRIM2_MODE"))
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

func addTool[T any, U any](s *mcp.Server, name, desc string,
	h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc}, wrapTool(name, h))
}
