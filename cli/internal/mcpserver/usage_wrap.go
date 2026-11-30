package mcpserver

import (
	"context"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ur-wesley/fabrik/cli/internal/usage"
)

func wrapTool[T any, U any](name string, h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error)) func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error) {
	return func(ctx context.Context, req *mcp.CallToolRequest, in T) (*mcp.CallToolResult, U, error) {
		start := time.Now()
		res, out, err := h(ctx, req, in)
		isErr := err != nil
		if res != nil && res.IsError {
			isErr = true
		}
		wd, _ := os.Getwd()
		_ = usage.RecordMCPTool(ctx, name, time.Since(start), isErr, wd, actorFrom(req))
		return res, out, err
	}
}

func addTool[T any, U any](s *mcp.Server, name, desc string, h func(context.Context, *mcp.CallToolRequest, T) (*mcp.CallToolResult, U, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc}, wrapTool(name, h))
}
