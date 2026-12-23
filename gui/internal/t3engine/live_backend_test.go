//go:build t3live

package t3engine

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func liveGit(t *testing.T, repo string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	//nolint:gosec // test helper runs git with fixed test arguments.
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
}

func initLiveGitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	liveGit(t, repo, "init")
	liveGit(t, repo, "config", "user.email", "live-test@example.com")
	liveGit(t, repo, "config", "user.name", "Fabrik Live Test")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# live test\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	liveGit(t, repo, "add", "-A")
	liveGit(t, repo, "commit", "-m", "initial")
	return repo
}

func pickLiveProviderModel(t *testing.T, b *Backend, ctx context.Context) (string, string) {
	t.Helper()
	discovery, err := b.ACPDiscovery(ctx)
	if err != nil {
		t.Fatalf("ACPDiscovery: %v", err)
	}
	if discovery == nil {
		t.Fatal("ACPDiscovery returned nil slice")
	}
	t.Logf("t3 providers: %d", len(discovery))
	for _, d := range discovery {
		t.Logf("provider %q enabled=%v installed=%v defaultModel=%q models=%d",
			d.Provider, d.Enabled, d.Installed, d.DefaultModel, len(d.AvailableModels))
	}
	// Prefer enabled+installed providers, then any provider with models.
	for pass := 0; pass < 2; pass++ {
		for _, d := range discovery {
			if strings.TrimSpace(d.Provider) == "" {
				continue
			}
			if pass == 0 && (!d.Enabled || !d.Installed) {
				continue
			}
			models, merr := b.ListModels(ctx, d.Provider)
			if merr != nil {
				t.Logf("ListModels(%s): %v", d.Provider, merr)
				continue
			}
			if len(models) == 0 {
				if d.DefaultModel != "" {
					return d.Provider, d.DefaultModel
				}
				continue
			}
			model := strings.TrimSpace(d.DefaultModel)
			if model == "" {
				model = models[0].ID
			}
			return d.Provider, model
		}
	}
	t.Fatal("no t3 provider with models available")
	return "", ""
}

// TestLiveT3BackendEndToEnd boots the real pinned t3 binary on a temp
// --base-dir and exercises the Backend contract end to end.
func TestLiveT3BackendEndToEnd(t *testing.T) {
	baseDir := t.TempDir()
	sup := New(Config{BaseDir: baseDir})
	if st := sup.Status(); st.State == StateNotInstalled {
		t.Fatalf("local t3 binary not found: %s", st.LastError)
	}
	meta, err := OpenMetaStore(filepath.Join(t.TempDir(), "t3-meta.db"))
	if err != nil {
		t.Fatalf("OpenMetaStore: %v", err)
	}
	backend := NewBackend(BackendConfig{Supervisor: sup, Meta: meta})
	t.Cleanup(func() {
		if err := backend.Close(); err != nil {
			t.Errorf("backend.Close: %v", err)
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	provider, model := pickLiveProviderModel(t, backend, ctx)
	t.Logf("using provider=%s model=%s", provider, model)

	repo := initLiveGitRepo(t)
	projectID, err := backend.EnsureProject(ctx, repo)
	if err != nil {
		t.Fatalf("EnsureProject: %v", err)
	}
	if strings.TrimSpace(projectID) == "" {
		t.Fatal("EnsureProject returned empty project id")
	}
	projectID2, err := backend.EnsureProject(ctx, repo)
	if err != nil {
		t.Fatalf("EnsureProject (cached): %v", err)
	}
	if projectID2 != projectID {
		t.Fatalf("EnsureProject cached id = %q, want %q", projectID2, projectID)
	}
	t.Logf("project id=%s", projectID)

	sess, err := backend.StartSession(ctx, StartSessionInput{
		BoardID:         "board-live",
		RepoPath:        repo,
		Title:           "Live smoke",
		Provider:        provider,
		Model:           model,
		ScopeJSON:       `{"thoughts":["t-live"]}`,
		ToolsConfigJSON: `{"linked_issues":["ticket-live-1"]}`,
		Agent:           "general",
		ThinkingLevel:   "high",
		AccessMode:      "full",
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if sess == nil || strings.TrimSpace(sess.ID) == "" {
		t.Fatalf("StartSession returned invalid session: %+v", sess)
	}
	if sess.BoardID != "board-live" {
		t.Fatalf("session board = %q, want board-live", sess.BoardID)
	}
	sessionID := sess.ID
	t.Logf("session id=%s provider=%s model=%s", sessionID, sess.Provider, sess.Model)

	sessions, err := backend.ListSessions(ctx, "board-live", repo)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	found := false
	for _, s := range sessions {
		if s.ID == sessionID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ListSessions did not include new session %s (got %d sessions)", sessionID, len(sessions))
	}

	renamed, err := backend.Rename(ctx, sessionID, "Live smoke renamed")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed == nil || renamed.Title != "Live smoke renamed" {
		t.Fatalf("Rename returned title %q, want Live smoke renamed", func() string {
			if renamed == nil {
				return "<nil>"
			}
			return renamed.Title
		}())
	}

	toolsJSON := `{"linked_issues":[{"id":"ticket-live-1"},"ticket-live-2"],"mcp":{"fabrik":true}}`
	updated, err := backend.SetSessionTools(ctx, sessionID, repo, toolsJSON)
	if err != nil {
		t.Fatalf("SetSessionTools: %v", err)
	}
	if updated == nil || !strings.Contains(updated.ToolsConfigJSON, "ticket-live-2") {
		t.Fatalf("SetSessionTools returned tools %q", func() string {
			if updated == nil {
				return "<nil>"
			}
			return updated.ToolsConfigJSON
		}())
	}
	issues, err := meta.ListIssuesForThread(sessionID)
	if err != nil {
		t.Fatalf("ListIssuesForThread: %v", err)
	}
	if len(issues) != 2 || issues[0] != "ticket-live-1" || issues[1] != "ticket-live-2" {
		t.Fatalf("ListIssuesForThread = %v, want [ticket-live-1 ticket-live-2]", issues)
	}
	threads, err := meta.ListThreadsForIssue(repo, "ticket-live-1")
	if err != nil {
		t.Fatalf("ListThreadsForIssue: %v", err)
	}
	hasThread := false
	for _, id := range threads {
		if id == sessionID {
			hasThread = true
			break
		}
	}
	if !hasThread {
		t.Fatalf("ListThreadsForIssue(%q, ticket-live-1) = %v, want %s", repo, threads, sessionID)
	}

	archived, err := backend.Archive(ctx, sessionID, true)
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if archived == nil || strings.TrimSpace(archived.ArchivedAt) == "" {
		t.Fatalf("Archive returned archivedAt=%q", func() string {
			if archived == nil {
				return "<nil>"
			}
			return archived.ArchivedAt
		}())
	}

	if _, err := backend.CloseSession(ctx, sessionID); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if _, gerr := meta.Get(sessionID); !errors.Is(gerr, sql.ErrNoRows) {
		t.Fatalf("meta row after CloseSession = %v, want sql.ErrNoRows", gerr)
	}

	port := sup.Status().Port
	if err := backend.Close(); err != nil {
		t.Fatalf("Backend.Close: %v", err)
	}
	if got := sup.Status().State; got != StateStopped {
		t.Fatalf("supervisor state after Close = %q, want stopped", got)
	}
	if port > 0 {
		deadline := time.Now().Add(10 * time.Second)
		for {
			conn, derr := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 200*time.Millisecond)
			if derr != nil {
				break
			}
			_ = conn.Close()
			if time.Now().After(deadline) {
				t.Fatalf("t3 server port %d still accepting connections after Backend.Close", port)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}
