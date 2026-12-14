package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/projectcreate"
)

// Wire homeapi's project creation to the Canvas control-plane event so a
// project created from the Home API updates GUI workspaces the same way as one
// created through CreateWorkspaceProject, without an import cycle.
func init() {
	homeapi.SetProjectAddedHook(func(ev homeapi.ProjectAddedEvent) {
		emitControlEvent(CanvasEventWorkspaceProjectAdded, ev.BoardID, "", map[string]any{
			"repo_path":  ev.RepoPath,
			"project_id": ev.ProjectID,
			"board_id":   ev.BoardID,
			"title":      ev.Title,
			"open_tab":   true,
			"switch_to":  ev.SwitchTo,
		})
	})
}

// CreateWorkspaceProjectInput is the request to create a new local project
// folder (and its canvas project/board). Nil booleans default to true.
type CreateWorkspaceProjectInput struct {
	Name       string   `json:"name"`
	ParentDir  string   `json:"parent_dir,omitempty"`
	Title      string   `json:"title,omitempty"`
	GitInit    *bool    `json:"git_init,omitempty"`
	FabrikInit *bool    `json:"fabrik_init,omitempty"`
	Apps       []string `json:"apps,omitempty"`
	SwitchTo   *bool    `json:"switch_to,omitempty"`
}

// CreateWorkspaceProjectResult reports the new project folder and its canvas
// project/board ids.
type CreateWorkspaceProjectResult struct {
	Path              string   `json:"path"`
	Title             string   `json:"title"`
	ProjectID         string   `json:"project_id"`
	BoardID           string   `json:"board_id"`
	GitInitialized    bool     `json:"git_initialized"`
	FabrikInitialized bool     `json:"fabrik_initialized"`
	Warnings          []string `json:"warnings,omitempty"`
}

// ValidateProjectName reports whether name is a safe single folder name for a
// new project.
func ValidateProjectName(name string) error {
	return projectcreate.ValidateName(name)
}

// DefaultProjectsDir picks the default parent folder for a new project: the
// parent of the first existing recent repo in workspace GUI state, else the
// user's home directory.
func DefaultProjectsDir(ctx context.Context) string {
	if raw, ok, err := canvasstore.GetGUIState(ctx, "fabrik.workspace.v1"); err == nil && ok && strings.TrimSpace(raw) != "" {
		var env struct {
			Recents []string `json:"recents"`
			Context struct {
				Recents []string `json:"recents"`
			} `json:"context"`
		}
		if json.Unmarshal([]byte(raw), &env) == nil {
			paths := env.Context.Recents
			if len(paths) == 0 {
				paths = env.Recents
			}
			for _, p := range paths {
				clean := strings.TrimSpace(p)
				if clean == "" {
					continue
				}
				abs, aerr := filepath.Abs(clean)
				if aerr != nil {
					continue
				}
				if info, serr := os.Stat(abs); serr == nil && info.IsDir() {
					return filepath.Dir(abs)
				}
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}

// CreateWorkspaceProject creates a new project folder with optional git and
// Fabrik initialization, links a canvas project/board to it, and announces the
// new project to the workspace.
func CreateWorkspaceProject(ctx context.Context, in CreateWorkspaceProjectInput) (CreateWorkspaceProjectResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	parent := strings.TrimSpace(in.ParentDir)
	if parent == "" {
		parent = DefaultProjectsDir(ctx)
	}
	gitInit := true
	if in.GitInit != nil {
		gitInit = *in.GitInit
	}
	fabrikInit := true
	if in.FabrikInit != nil {
		fabrikInit = *in.FabrikInit
	}
	switchTo := true
	if in.SwitchTo != nil {
		switchTo = *in.SwitchTo
	}

	created, err := projectcreate.Create(ctx, projectcreate.CreateOptions{
		Name:       in.Name,
		ParentDir:  parent,
		Title:      in.Title,
		GitInit:    gitInit,
		FabrikInit: fabrikInit,
		Apps:       in.Apps,
	})
	if err != nil {
		return CreateWorkspaceProjectResult{}, err
	}
	proj, board, err := canvasstore.EnsureProjectBoardForRepo(ctx, created.Title, created.Path)
	if err != nil {
		return CreateWorkspaceProjectResult{}, fmt.Errorf("fabrik: register project %q: %w", created.Path, err)
	}
	emitControlEvent(CanvasEventWorkspaceProjectAdded, board.ID, "", map[string]any{
		"repo_path":  created.Path,
		"project_id": proj.ID,
		"board_id":   board.ID,
		"title":      proj.Title,
		"open_tab":   true,
		"switch_to":  switchTo,
	})
	title := proj.Title
	if strings.TrimSpace(title) == "" {
		title = created.Title
	}
	return CreateWorkspaceProjectResult{
		Path:              created.Path,
		Title:             title,
		ProjectID:         proj.ID,
		BoardID:           board.ID,
		GitInitialized:    created.GitInitialized,
		FabrikInitialized: created.FabrikInitialized,
		Warnings:          created.Warnings,
	}, nil
}
