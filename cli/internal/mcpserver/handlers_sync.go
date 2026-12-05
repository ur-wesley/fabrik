package mcpserver

import (
	"context"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type syncStatusIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
}

type syncImportIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	From        *string `json:"from,omitempty"`
	Force       *bool   `json:"force,omitempty"`
}

func handleSyncStatus(ctx context.Context, _ *mcp.CallToolRequest,
	in syncStatusIn) (*mcp.CallToolResult, export.RepoSyncStatus, error) {
	root, err := syncRepoRootFor(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, export.RepoSyncStatus{}, err
	}
	status, err := export.SyncRepoStatus(ctx, root)
	if err != nil {
		return nil, export.RepoSyncStatus{}, err
	}
	return nil, status, nil
}

func handleSyncImport(ctx context.Context, _ *mcp.CallToolRequest,
	in syncImportIn) (*mcp.CallToolResult, export.RepoImportResult, error) {
	root, err := syncRepoRootFor(ctx, strVal(in.ProjectPath))
	if err != nil {
		return nil, export.RepoImportResult{}, err
	}
	var res export.RepoImportResult
	if from := strVal(in.From); from != "" {
		res, err = export.ImportRepoFrom(ctx, from, root)
	} else if in.Force != nil && *in.Force {
		res, err = export.ImportRepoFrom(ctx, root, root)
	} else {
		res, err = export.ImportRepoIfChanged(ctx, root)
	}
	if err != nil {
		return nil, export.RepoImportResult{}, err
	}
	return nil, res, nil
}

func syncRepoRootFor(ctx context.Context, projectPath string) (string, error) {
	start := projectPath
	if start == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = wd
	}
	root, ok := store.RepoRootContext(ctx, start)
	if !ok {
		return "", store.ErrNoStore
	}
	return root, nil
}
