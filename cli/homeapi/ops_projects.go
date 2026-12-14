package homeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/projectcreate"
)

// ProjectAddedEvent describes a project folder created through projects.create.
// The Canvas host installs ProjectAddedHook so GUI workspaces update their
// tabs without homeapi importing canvasapi (which would form an import cycle).
type ProjectAddedEvent struct {
	BoardID   string
	ProjectID string
	Title     string
	RepoPath  string
	SwitchTo  bool
}

//nolint:gochecknoglobals // process-wide hook installed once by the Canvas host.
var projectAddedHook = struct {
	fn func(ProjectAddedEvent)
	mu sync.RWMutex
}{}

// SetProjectAddedHook installs the callback projects.create runs after it
// registers a canvas project/board. Nil clears the hook.
func SetProjectAddedHook(fn func(ProjectAddedEvent)) {
	projectAddedHook.mu.Lock()
	projectAddedHook.fn = fn
	projectAddedHook.mu.Unlock()
}

func notifyProjectAdded(ev ProjectAddedEvent) {
	projectAddedHook.mu.RLock()
	fn := projectAddedHook.fn
	projectAddedHook.mu.RUnlock()
	if fn == nil {
		return
	}
	defer func() { _ = recover() }()
	fn(ev)
}

type projectView struct {
	RepoPath *string `json:"repo_path"`
	ID       string  `json:"id"`
	Title    string  `json:"title"`
}

type projectCreateArgs struct {
	GitInit    *bool    `json:"git_init"`
	FabrikInit *bool    `json:"fabrik_init"`
	Name       string   `json:"name"`
	ParentDir  string   `json:"parent_dir"`
	Title      string   `json:"title"`
	Apps       []string `json:"apps"`
}

type projectCreateView struct {
	Path              string   `json:"path"`
	Title             string   `json:"title"`
	ProjectID         string   `json:"project_id"`
	BoardID           string   `json:"board_id"`
	Warnings          []string `json:"warnings,omitempty"`
	GitInitialized    bool     `json:"git_initialized"`
	FabrikInitialized bool     `json:"fabrik_initialized"`
}

// defaultProjectsDir mirrors canvasapi.DefaultProjectsDir without importing
// canvasapi (which imports homeapi). It returns the parent of the first
// existing recent repo in workspace GUI state, else the user's home folder.
func defaultProjectsDir(ctx context.Context) string {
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

func registerProjects(r *Registry) {
	r.Register(Op{
		Namespace: "projects", Name: "list", Signature: "list(): {id: string; title: string; repo_path: string | null}[]",
		Doc: "list canvas projects", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			projects, err := canvasstore.ListProjects(ctx)
			if err != nil {
				return nil, nil, err
			}
			out := make([]projectView, 0, len(projects))
			for _, p := range projects {
				out = append(out, projectView{ID: p.ID, Title: p.Title, RepoPath: p.RepoPath})
			}
			return out, nil, nil
		},
	})
	r.Register(Op{
		Namespace: "projects", Name: "defaultParent", Signature: "defaultParent(): string",
		Doc: "default parent folder for a new project (first recent repo's parent, else home)", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			return defaultProjectsDir(ctx), nil, nil
		},
	})
	r.Register(Op{
		Namespace: "projects", Name: "create",
		Signature: "create(args: {name: string; parent_dir?: string; title?: string; git_init?: boolean; " +
			"fabrik_init?: boolean; apps?: string[]}): {path: string; title: string; project_id: string; " +
			"board_id: string; git_initialized: boolean; fabrik_initialized: boolean; warnings?: string[]}",
		Doc:  "create a new local project folder and register its canvas project/board",
		Risk: RiskAdditive,
		Validate: func(raw json.RawMessage) error {
			var a projectCreateArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			return projectcreate.ValidateName(a.Name)
		},
		Summarize: func(raw json.RawMessage) string {
			var a projectCreateArgs
			if decodeArgs(raw, &a) != nil {
				return "Projects › create"
			}
			return fmt.Sprintf("Projects › create %q", a.Name)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a projectCreateArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if err := projectcreate.ValidateName(a.Name); err != nil {
				return nil, nil, err
			}
			parent := strings.TrimSpace(a.ParentDir)
			if parent == "" {
				parent = defaultProjectsDir(ctx)
			}
			gitInit := true
			if a.GitInit != nil {
				gitInit = *a.GitInit
			}
			fabrikInit := true
			if a.FabrikInit != nil {
				fabrikInit = *a.FabrikInit
			}
			created, err := projectcreate.Create(ctx, projectcreate.CreateOptions{
				Name:       a.Name,
				ParentDir:  parent,
				Title:      a.Title,
				GitInit:    gitInit,
				FabrikInit: fabrikInit,
				Apps:       a.Apps,
			})
			if err != nil {
				return nil, nil, err
			}
			proj, board, err := canvasstore.EnsureProjectBoardForRepo(ctx, created.Title, created.Path)
			if err != nil {
				return nil, nil, err
			}
			title := proj.Title
			if strings.TrimSpace(title) == "" {
				title = created.Title
			}
			notifyProjectAdded(ProjectAddedEvent{
				BoardID:   board.ID,
				ProjectID: proj.ID,
				Title:     title,
				RepoPath:  created.Path,
				SwitchTo:  true,
			})
			return projectCreateView{
				Path:              created.Path,
				Title:             title,
				ProjectID:         proj.ID,
				BoardID:           board.ID,
				GitInitialized:    created.GitInitialized,
				FabrikInitialized: created.FabrikInitialized,
				Warnings:          created.Warnings,
			}, nil, nil
		},
	})
}
