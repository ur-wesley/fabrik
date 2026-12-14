package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/projectcreate"
)

type projectCreateIn struct {
	GitInit         *bool    `json:"git_init,omitempty"`
	FabrikInit      *bool    `json:"fabrik_init,omitempty"`
	MoveCurrentChat *bool    `json:"move_current_chat,omitempty"`
	Name            string   `json:"name"`
	ParentDir       string   `json:"parent_dir,omitempty"`
	Title           string   `json:"title,omitempty"`
	ContinuePrompt  string   `json:"continue_prompt,omitempty"`
	Apps            []string `json:"apps,omitempty"`
}

type sessionMoveProjectIn struct {
	RepoPath       string `json:"repo_path,omitempty"`
	ProjectID      string `json:"project_id,omitempty"`
	ContinuePrompt string `json:"continue_prompt,omitempty"`
}

func registerProjectTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "project_create") {
		addTool(s, cfg, "project_create",
			"Create a new local project folder (git and Fabrik init by default) and its Fabrik project/board. "+
				"In a Home chat the current chat moves into the new project by default; set move_current_chat=false "+
				"to only create. continue_prompt queues the chat's next message after the move.",
			handleProjectCreate)
	}
	if toolEnabled(enabled, "session_move_project") {
		addTool(s, cfg, "session_move_project",
			"Move this chat session into an existing project by project_id or repo_path; the next turn replays "+
				"the transcript in the target project. continue_prompt queues the chat's next message after the move.",
			handleSessionMoveProject)
	}
}

// ProjectCreate creates a new local project and registers its canvas
// project/board on the live host. When the host is offline it runs the same
// creation in-process under the caller's read-only ceiling.
func ProjectCreate(ctx context.Context, in projectCreateIn) (any, error) {
	if err := projectcreate.ValidateName(in.Name); err != nil {
		return nil, err
	}
	out, err := callHostThread(ctx, "/v1/queue/dispatch", map[string]any{
		"action":            "project.create",
		"name":              in.Name,
		"parent_dir":        in.ParentDir,
		"title":             in.Title,
		"git_init":          in.GitInit,
		"fabrik_init":       in.FabrikInit,
		"apps":              in.Apps,
		"move_current_chat": in.MoveCurrentChat,
		"continue_prompt":   strings.TrimSpace(in.ContinuePrompt),
	})
	if err == nil || !isHostOffline(err) {
		return out, err
	}
	return projectCreateOffline(ctx, in, err)
}

func projectCreateOffline(ctx context.Context, in projectCreateIn, cause error) (any, error) {
	sess, _, hasRepo, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := requireOfflineProjectWrite(ctx, sess); err != nil {
		return nil, err
	}
	moveCurrent := !hasRepo
	if in.MoveCurrentChat != nil {
		moveCurrent = *in.MoveCurrentChat
	}
	res, err := canvasapi.CreateWorkspaceProject(ctx, canvasapi.CreateWorkspaceProjectInput{
		Name:       in.Name,
		ParentDir:  in.ParentDir,
		Title:      in.Title,
		GitInit:    in.GitInit,
		FabrikInit: in.FabrikInit,
		Apps:       in.Apps,
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"ok":                 true,
		"action":             "create",
		"path":               res.Path,
		"title":              res.Title,
		"project_id":         res.ProjectID,
		"board_id":           res.BoardID,
		"git_initialized":    res.GitInitialized,
		"fabrik_initialized": res.FabrikInitialized,
		"fallback":           offlineFallback("project.create", "project_create_in_process", cause),
		"notice":             "Host offline: created the project in-process instead of on the host.",
	}
	if len(res.Warnings) > 0 {
		out["warnings"] = res.Warnings
	}
	sid := strings.TrimSpace(sess.ID)
	if moveCurrent && sid != "" {
		moved, merr := canvasapi.MoveChatSessionToBoard(ctx, sid, res.BoardID, canvasapi.MoveChatSessionOptions{
			ContinuePrompt: strings.TrimSpace(in.ContinuePrompt),
			SwitchTo:       true,
			InFlight:       true,
		})
		if merr != nil {
			return nil, fmt.Errorf("fabrik: project created at %s, but moving chat failed: %w", res.Path, merr)
		}
		out["session"] = moved.Session
		out["project_title"] = moved.ProjectTitle
		out["repo_path"] = moved.RepoPath
		out["deferred"] = moved.Deferred
		out["queued"] = moved.Queued
	}
	return out, nil
}

// SessionMoveProject moves the calling chat session into an existing project on
// the live host. When the host is offline it moves the session in-process under
// the caller's read-only ceiling.
func SessionMoveProject(ctx context.Context, in sessionMoveProjectIn) (any, error) {
	repoPath := strings.TrimSpace(in.RepoPath)
	projectID := strings.TrimSpace(in.ProjectID)
	if repoPath == "" && projectID == "" {
		return nil, fmt.Errorf("fabrik: session_move_project needs repo_path or project_id")
	}
	out, err := callHostThread(ctx, "/v1/queue/dispatch", map[string]any{
		"action":          "session.move_project",
		"repo_path":       repoPath,
		"project_id":      projectID,
		"continue_prompt": strings.TrimSpace(in.ContinuePrompt),
	})
	if err == nil || !isHostOffline(err) {
		return out, err
	}
	return sessionMoveProjectOffline(ctx, in, err)
}

func sessionMoveProjectOffline(ctx context.Context, in sessionMoveProjectIn, cause error) (any, error) {
	sess, _, _, err := offlineCallerSession(ctx)
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(sess.ID)
	if sid == "" {
		return nil, fmt.Errorf("fabrik: session_move_project needs a session (FABRIK_SESSION_ID is not set)")
	}
	if err := requireOfflineProjectWrite(ctx, sess); err != nil {
		return nil, err
	}
	opts := canvasapi.MoveChatSessionOptions{
		ContinuePrompt: strings.TrimSpace(in.ContinuePrompt),
		SwitchTo:       true,
		InFlight:       true,
	}
	var (
		moved canvasapi.MoveChatSessionResult
		merr  error
	)
	repoPath := strings.TrimSpace(in.RepoPath)
	projectID := strings.TrimSpace(in.ProjectID)
	switch {
	case repoPath != "":
		moved, merr = canvasapi.MoveChatSessionToRepo(ctx, sid, repoPath, opts)
	case projectID != "":
		proj, perr := canvasstore.GetProject(ctx, projectID)
		if perr != nil {
			return nil, perr
		}
		boards, berr := canvasstore.ListBoards(ctx, proj.ID)
		if berr != nil {
			return nil, berr
		}
		var board canvasstore.Board
		if len(boards) > 0 {
			board = boards[0]
		} else {
			board, berr = canvasstore.CreateBoard(ctx, proj.ID, "Main")
			if berr != nil {
				return nil, berr
			}
		}
		moved, merr = canvasapi.MoveChatSessionToBoard(ctx, sid, board.ID, opts)
	default:
		return nil, fmt.Errorf("fabrik: session_move_project needs repo_path or project_id")
	}
	if merr != nil {
		return nil, merr
	}
	return map[string]any{
		"ok":            true,
		"action":        "move_project",
		"session":       moved.Session,
		"project_id":    moved.ProjectID,
		"project_title": moved.ProjectTitle,
		"board_id":      moved.BoardID,
		"repo_path":     moved.RepoPath,
		"deferred":      moved.Deferred,
		"queued":        moved.Queued,
		"fallback":      offlineFallback("session.move_project", "session_move_project_in_process", cause),
		"notice":        "Host offline: moved the chat in-process instead of on the host.",
	}, nil
}

// requireOfflineProjectWrite refuses project writes from a read-only caller
// session, mirroring the host's read-only ceiling.
func requireOfflineProjectWrite(ctx context.Context, sess canvasstore.ACPSession) error {
	if strings.TrimSpace(sess.ID) == "" {
		return nil
	}
	am := strings.TrimSpace(sess.AccessMode)
	if am == "" {
		if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil {
			am = strings.TrimSpace(cfg.ACP.DefaultAccessMode)
		}
	}
	if norm, err := canvasstore.NormalizeAccessMode(am); err == nil {
		am = norm
	}
	if strings.EqualFold(am, canvasstore.AccessModeReadOnly) {
		return fmt.Errorf("fabrik: session %s is read-only", strings.TrimSpace(sess.ID))
	}
	return nil
}

func handleProjectCreate(ctx context.Context,
	_ *mcp.CallToolRequest, in projectCreateIn) (*mcp.CallToolResult, any, error) {
	out, err := ProjectCreate(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}

func handleSessionMoveProject(ctx context.Context,
	_ *mcp.CallToolRequest, in sessionMoveProjectIn) (*mcp.CallToolResult, any, error) {
	out, err := SessionMoveProject(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	return nil, out, nil
}
