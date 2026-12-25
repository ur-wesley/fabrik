//go:build !server && !headless

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/chatgate"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ChatGateStatus is the readiness snapshot of the T3 chat gate.
type ChatGateStatus struct {
	// State is one of ready, no-web-build, t3-not-installed, t3-stopped,
	// version-mismatch or error.
	State      string `json:"state"`
	Message    string `json:"message"`
	T3Version  string `json:"t3Version"`
	WebVersion string `json:"webVersion"`
	// WebDir is the T3 web build folder in use (FABRIK_T3_WEB_DIR or the setting).
	WebDir string `json:"webDir"`
}

// T3Project is a project in T3's shared project list.
type T3Project struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

// ChatGateService exposes the desktop chat gate to the frontend. It is always a
// local Wails service: the gate is Fabrik-only and never remote-callable.
type ChatGateService struct {
	ctx     context.Context
	backend *t3engine.Backend
	engine  chatgate.Engine

	webDir        func() string
	parentOrigins func() []string
	gateDir       func() (string, error)

	mu   sync.Mutex
	gate *chatgate.Gate
}

// t3BackendEngine adapts the desktop T3 backend's supervisor to chatgate.Engine.
type t3BackendEngine struct{ backend *t3engine.Backend }

func (e t3BackendEngine) supervisor() *t3engine.Supervisor {
	if e.backend == nil {
		return nil
	}
	return e.backend.Supervisor()
}

func (e t3BackendEngine) Status() t3engine.EngineStatus {
	sup := e.supervisor()
	if sup == nil {
		return t3engine.EngineStatus{
			State:     t3engine.StateNotInstalled,
			LastError: "T3 engine is not configured",
		}
	}
	return sup.Status()
}

func (e t3BackendEngine) CurrentEndpoint() (t3engine.Endpoint, bool) {
	if sup := e.supervisor(); sup != nil {
		return sup.CurrentEndpoint()
	}
	return t3engine.Endpoint{}, false
}

func (e t3BackendEngine) EnsureRunning(ctx context.Context) (t3engine.Endpoint, error) {
	sup := e.supervisor()
	if sup == nil {
		return t3engine.Endpoint{}, errors.New("T3 engine is not configured")
	}
	return sup.EnsureRunning(ctx)
}

func (e t3BackendEngine) IssueSessionToken(ctx context.Context, opts t3engine.SessionIssueOptions) (t3engine.IssuedSessionToken, error) {
	sup := e.supervisor()
	if sup == nil {
		return t3engine.IssuedSessionToken{}, errors.New("T3 engine is not configured")
	}
	return sup.IssueSessionToken(ctx, opts)
}

// resolveChatWebDir returns FABRIK_T3_WEB_DIR when set, else the
// [chat_gate] web_dir setting from Fabrik's settings.toml.
func resolveChatWebDir() string {
	if env := strings.TrimSpace(os.Getenv(chatgate.WebDirEnv)); env != "" {
		return chatgate.ExpandHome(env)
	}
	dir, err := settingsfile.NewStore(nil).ChatGateWebDir()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(dir)
}

func newChatGateService(ctx context.Context, backend *t3engine.Backend) *ChatGateService {
	if ctx == nil {
		ctx = context.Background()
	}
	return &ChatGateService{
		ctx:           ctx,
		backend:       backend,
		engine:        t3BackendEngine{backend: backend},
		webDir:        resolveChatWebDir,
		parentOrigins: chatGateParentOrigins,
		gateDir: func() (string, error) {
			dir, err := serverDir()
			if err != nil {
				return "", err
			}
			return filepath.Join(dir, "chatgate"), nil
		},
	}
}

// ensureGateLocked starts the gate once. A failure is not remembered, so Retry works.
func (s *ChatGateService) ensureGateLocked() (*chatgate.Gate, error) {
	if s.gate != nil {
		return s.gate, nil
	}
	dir, err := s.gateDir()
	if err != nil {
		return nil, err
	}
	gate, err := chatgate.New(chatgate.Options{
		Dir:           dir,
		WebDir:        s.webDir,
		ParentOrigins: s.parentOrigins(),
		Engine:        s.engine,
	})
	if err != nil {
		return nil, err
	}
	if err := gate.Start(); err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = gate.Shutdown(ctx)
		cancel()
		return nil, err
	}
	s.gate = gate
	if s.ctx != nil {
		go func(g *chatgate.Gate) {
			<-s.ctx.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = g.Shutdown(ctx)
		}(gate)
	}
	return gate, nil
}

// Status reports whether the chat frame can load.
func (s *ChatGateService) Status() ChatGateStatus {
	s.mu.Lock()
	_, gateErr := s.ensureGateLocked()
	s.mu.Unlock()
	if gateErr != nil {
		return ChatGateStatus{State: chatgate.StateError, Message: "chat gate: " + gateErr.Error(), WebDir: s.webDir()}
	}
	webDir := s.webDir()
	st := chatgate.Diagnose(s.engine, webDir)
	return ChatGateStatus{
		State:      st.State,
		Message:    st.Message,
		T3Version:  st.T3Version,
		WebVersion: st.WebVersion,
		WebDir:     webDir,
	}
}

// SetWebDir saves the T3 web build folder in Fabrik's settings.toml. An empty
// path clears it. FABRIK_T3_WEB_DIR still wins while it is set.
func (s *ChatGateService) SetWebDir(path string) error {
	return settingsfile.NewStore(nil).SetChatGateWebDir(path)
}

// FrameURL returns the one-time login URL for the chat iframe and starts T3 and
// the gate when needed. Callers must never log the returned URL.
func (s *ChatGateService) FrameURL() (string, error) {
	s.mu.Lock()
	gate, err := s.ensureGateLocked()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := gate.Prepare(ctx); err != nil {
		return "", err
	}
	return gate.LoginURL(), nil
}

// T3Projects returns T3's shared project list.
func (s *ChatGateService) T3Projects() ([]T3Project, error) {
	if s.backend == nil {
		return nil, errors.New("T3 engine is not configured")
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	snap, err := s.backend.ShellSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]T3Project, 0, len(snap.Projects))
	for _, p := range snap.Projects {
		out = append(out, t3ProjectFromShell(p))
	}
	return out, nil
}

// EnsureT3Project resolves path to a T3 project, creating it when missing. It
// never deletes T3 projects.
func (s *ChatGateService) EnsureT3Project(path string) (T3Project, error) {
	if s.backend == nil {
		return T3Project{}, errors.New("T3 engine is not configured")
	}
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return T3Project{}, errors.New("project path is required")
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	id, err := s.backend.EnsureProject(ctx, cleaned)
	if err != nil {
		return T3Project{}, err
	}
	project := T3Project{ID: id, Title: filepath.Base(filepath.Clean(cleaned)), Path: cleaned}
	if snap, serr := s.backend.ShellSnapshot(ctx); serr == nil {
		for _, p := range snap.Projects {
			if p.ID == id {
				project = t3ProjectFromShell(p)
				break
			}
		}
	}
	return project, nil
}

func t3ProjectFromShell(p t3engine.ProjectShell) T3Project {
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = filepath.Base(filepath.Clean(p.WorkspaceRoot))
	}
	return T3Project{ID: p.ID, Title: title, Path: p.WorkspaceRoot}
}

// chatGateServices returns the desktop-only Wails services owned by this file.
func (a *App) chatGateServices() []application.Service {
	svc := newChatGateService(a.ctx, a.core.t3)
	return []application.Service{application.NewService(svc)}
}
