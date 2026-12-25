//go:build !server && !headless

package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/chatgate"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

type fakeChatEngine struct {
	mu          sync.Mutex
	status      t3engine.EngineStatus
	endpoint    t3engine.Endpoint
	hasEndpoint bool
	ensureCalls int
	issueCalls  int
	issueErr    error
	ensureErr   error
	scopes      []string
	token       string
}

func (f *fakeChatEngine) Status() t3engine.EngineStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeChatEngine) CurrentEndpoint() (t3engine.Endpoint, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.endpoint, f.hasEndpoint
}

func (f *fakeChatEngine) EnsureRunning(context.Context) (t3engine.Endpoint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensureCalls++
	if f.ensureErr != nil {
		return t3engine.Endpoint{}, f.ensureErr
	}
	f.status.State = t3engine.StateRunning
	f.endpoint = t3engine.Endpoint{Origin: "http://127.0.0.1:4321"}
	f.hasEndpoint = true
	return f.endpoint, nil
}

func (f *fakeChatEngine) IssueSessionToken(_ context.Context, opts t3engine.SessionIssueOptions) (t3engine.IssuedSessionToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issueCalls++
	if f.issueErr != nil {
		return t3engine.IssuedSessionToken{}, f.issueErr
	}
	f.scopes = append([]string(nil), opts.Scopes...)
	f.token = "t3-token-secret"
	return t3engine.IssuedSessionToken{Token: f.token, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func newTestChatGateService(t *testing.T, engine chatgate.Engine, webDir string) *ChatGateService {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dir := filepath.Join(t.TempDir(), "chatgate")
	return &ChatGateService{
		ctx:           ctx,
		engine:        engine,
		webDir:        func() string { return webDir },
		parentOrigins: func() []string { return []string{"http://127.0.0.1:4567"} },
		gateDir:       func() (string, error) { return dir, nil },
	}
}

func writeServiceTestWeb(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := writeFileForTest(filepath.Join(dir, "index.html"), "<html><head></head><body></body></html>"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestChatGateServiceStatusAndFrameURL(t *testing.T) {
	web := writeServiceTestWeb(t)
	engine := &fakeChatEngine{status: t3engine.EngineStatus{State: t3engine.StateStopped, Version: "0.1.17"}}
	svc := newTestChatGateService(t, engine, web)

	st := svc.Status()
	if st.State != chatgate.StateT3Stopped || st.T3Version != "0.1.17" || st.WebVersion != "" {
		t.Fatalf("stopped status = %+v", st)
	}
	frameURL, err := svc.FrameURL()
	if err != nil {
		t.Fatalf("FrameURL: %v", err)
	}
	if engine.ensureCalls == 0 || engine.issueCalls == 0 {
		t.Fatalf("FrameURL did not start T3/issue token: ensure=%d issue=%d", engine.ensureCalls, engine.issueCalls)
	}
	u, err := url.Parse(frameURL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != chatgate.LoginPath || u.Query().Get("token") == "" {
		t.Fatalf("FrameURL shape = %q", frameURL)
	}
	if strings.Contains(frameURL, "t3-token-secret") {
		t.Fatal("FrameURL leaked the T3 token")
	}
	for _, s := range engine.scopes {
		if s == "access:write" || s == "relay:write" || s == "relay:configure" {
			t.Fatalf("chat session requested forbidden scope %q", s)
		}
	}
	st = svc.Status()
	if st.State != chatgate.StateReady {
		t.Fatalf("ready status = %+v", st)
	}
	// Gate files are this gate's own.
	dir, _ := svc.gateDir()
	for _, name := range []string{chatgate.SecretFile, chatgate.PortFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("gate file %s missing: %v", name, err)
		}
	}
}

func TestChatGateServiceStatusStates(t *testing.T) {
	web := writeServiceTestWeb(t)
	engine := &fakeChatEngine{status: t3engine.EngineStatus{State: t3engine.StateNotInstalled}}
	svc := newTestChatGateService(t, engine, web)
	if st := svc.Status(); st.State != chatgate.StateT3NotInstalled {
		t.Fatalf("not installed = %+v", st)
	}
	engine.mu.Lock()
	engine.status = t3engine.EngineStatus{State: t3engine.StateError, LastError: "boom"}
	engine.mu.Unlock()
	if st := svc.Status(); st.State != chatgate.StateError || st.Message != "boom" {
		t.Fatalf("error = %+v", st)
	}
	engine.mu.Lock()
	engine.status = t3engine.EngineStatus{State: t3engine.StateRunning, Version: "0.1.17"}
	engine.mu.Unlock()
	if st := svc.Status(); st.State != chatgate.StateReady {
		t.Fatalf("ready = %+v", st)
	}

	svcNoWeb := newTestChatGateService(t, engine, filepath.Join(t.TempDir(), "missing"))
	if st := svcNoWeb.Status(); st.State != chatgate.StateNoWebBuild || st.Message == "" {
		t.Fatalf("no web build = %+v", st)
	}
	if _, err := svcNoWeb.FrameURL(); err == nil {
		t.Fatal("FrameURL succeeded without a web build")
	}
}

func TestChatGateServiceFrameURLErrors(t *testing.T) {
	web := writeServiceTestWeb(t)
	engine := &fakeChatEngine{
		status:    t3engine.EngineStatus{State: t3engine.StateStopped},
		ensureErr: errors.New("t3 serve failed"),
	}
	svc := newTestChatGateService(t, engine, web)
	if _, err := svc.FrameURL(); err == nil || !strings.Contains(err.Error(), "t3 serve failed") {
		t.Fatalf("FrameURL ensure error = %v", err)
	}
	engine2 := &fakeChatEngine{
		status:   t3engine.EngineStatus{State: t3engine.StateStopped},
		issueErr: fmt.Errorf("auth issue failed"),
	}
	svc2 := newTestChatGateService(t, engine2, web)
	if _, err := svc2.FrameURL(); err == nil || !strings.Contains(err.Error(), "auth issue failed") {
		t.Fatalf("FrameURL issue error = %v", err)
	}
}

func TestT3ProjectConversionAndNilBackend(t *testing.T) {
	p := t3ProjectFromShell(t3engine.ProjectShell{ID: "id1", WorkspaceRoot: "/repo/name"})
	if p.ID != "id1" || p.Title != "name" || p.Path != "/repo/name" {
		t.Fatalf("project conversion = %+v", p)
	}
	p2 := t3ProjectFromShell(t3engine.ProjectShell{ID: "id2", Title: "Custom", WorkspaceRoot: "/repo/x"})
	if p2.Title != "Custom" {
		t.Fatalf("custom title lost: %+v", p2)
	}
	svc := newTestChatGateService(t, &fakeChatEngine{}, writeServiceTestWeb(t))
	if _, err := svc.T3Projects(); err == nil {
		t.Fatal("T3Projects without backend should fail")
	}
	if _, err := svc.EnsureT3Project(""); err == nil {
		t.Fatal("EnsureT3Project with empty path should fail")
	}
}

func TestChatGateServiceRetriesAfterGateStartFailure(t *testing.T) {
	engine := &fakeChatEngine{status: t3engine.EngineStatus{State: t3engine.StateStopped}}
	svc := newTestChatGateService(t, engine, writeServiceTestWeb(t))
	goodDir := svc.gateDir
	svc.gateDir = func() (string, error) { return "", errors.New("port busy") }
	if st := svc.Status(); st.State != chatgate.StateError {
		t.Fatalf("state = %q, want error", st.State)
	}
	svc.gateDir = goodDir
	if _, err := svc.FrameURL(); err != nil {
		t.Fatalf("retry after a start failure: %v", err)
	}
}
