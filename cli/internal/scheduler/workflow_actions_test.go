package scheduler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestFlattenVarsAndEvaluateIf(t *testing.T) {
	vars := map[string]json.RawMessage{
		"trigger": json.RawMessage(`{"branch":"main","files":["a.go","b.go"]}`),
		"inputs":  json.RawMessage(`{"deploy":true}`),
		"steps.n1": json.RawMessage(`{
			"status":"failed",
			"exit_code":2
		}`),
	}
	flat := FlattenVars(vars)
	require.Equal(t, "main", flat["trigger.branch"])
	require.Equal(t, "a.go,b.go", flat["trigger.files"])
	require.Equal(t, "true", flat["inputs.deploy"])
	require.Equal(t, "2", flat["steps.n1.exit_code"])

	ok, err := EvaluateIf("${{ trigger.branch == 'main' && inputs.deploy == 'true' }}", vars, false)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = EvaluateIf("failure() && contains(trigger.files, 'a.go')", vars, true)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = EvaluateIf("always()", vars, true)
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = EvaluateIf("!failure()", vars, true)
	require.NoError(t, err)
	require.False(t, ok)
}

// TestWorkflowUntrustedTriggerPayloadCannotInjectShellCommands proves the
// scheduler's app_cli and quality_gate nodes keep webhook payload values literal
// even when the template uses shell operators.
func TestWorkflowUntrustedTriggerPayloadCannotInjectShellCommands(t *testing.T) {
	payloads := []string{
		"; echo pwned > %s",
		"$(echo pwned > %s)",
		"& echo pwned > %s",
		"`echo pwned > %s`",
	}
	for _, raw := range payloads {
		marker := filepath.Join(t.TempDir(), "pwned-marker")
		payload := strings.ReplaceAll(raw, "%s", marker)
		cliCmd := "echo cli {{trigger.payload.msg}} && echo cli-done"
		gateCmd := "echo gate {{trigger.payload.msg}} && echo gate-done"
		if os.Getenv("OS") == "Windows_NT" {
			cliCmd = "cmd /c echo cli {{trigger.payload.msg}} && echo cli-done"
			gateCmd = "cmd /c echo gate {{trigger.payload.msg}} && echo gate-done"
		}
		def := flowcatalog.PresetDefinition{
			Slug: "payload-injection",
			Nodes: []flowcatalog.PresetNode{
				{ID: "t", Kind: "trigger.manual", Title: "Start"},
				{
					ID:     "n_cli",
					Kind:   "connector.app_cli",
					Title:  "Run CLI",
					Config: map[string]any{"command": cliCmd},
				},
				{
					ID:     "n_gate",
					Kind:   "control.quality_gate",
					Title:  "Gate",
					Config: map[string]any{"commands": []any{gateCmd}},
				},
			},
			Edges: []flowcatalog.PresetEdge{
				{ID: "e1", From: "t", FromPort: "out", To: "n_cli", ToPort: "in"},
				{ID: "e2", From: "n_cli", FromPort: "out", To: "n_gate", ToPort: "in"},
			},
		}
		engine := &WorkflowEngine{Pool: NewParallelPool(2)}
		err := engine.Run(context.Background(), def, WorkflowRunOptions{
			RunID:          "wr-inject",
			RepoPath:       t.TempDir(),
			TriggerKind:    "trigger.webhook_event",
			TriggerPayload: map[string]any{"msg": payload},
		})
		require.NoError(t, err, "payload %q", payload)
		require.NoFileExists(t, marker, "payload %q must not execute a shell command", payload)
	}
}

func TestWorkflowActionsMultiTriggerConditionsEnvAndStreaming(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	require.NoError(t, os.MkdirAll(sub, 0o755))

	var mu sync.Mutex
	var chunks []WorkflowLogChunk
	var notified []WorkflowNotifyEvent

	echoCmd := "echo ${{ inputs.target }}-${{ trigger.branch }}"
	if os.Getenv("OS") == "Windows_NT" {
		echoCmd = "cmd /c echo ${{ inputs.target }}-${{ trigger.branch }}"
	}
	def := flowcatalog.PresetDefinition{
		Slug: "actions-e2e",
		Env:  map[string]string{"GLOBAL_VAR": "from-flow"},
		Nodes: []flowcatalog.PresetNode{
			{ID: "n_hook", Kind: "trigger.git_hook", Title: "Git Hook"},
			{ID: "n_manual", Kind: "trigger.manual", Title: "Manual", Config: map[string]any{
				"inputs": []any{map[string]any{"name": "target", "default": "staging"}},
			}},
			{
				ID:               "n_cli",
				Kind:             "connector.app_cli",
				Title:            "Run CLI",
				WorkingDirectory: "sub",
				Env:              map[string]string{"STEP_VAR": "step-ok"},
				Config:           map[string]any{"command": echoCmd},
			},
			{
				ID:     "n_skip",
				Kind:   "connector.notify",
				Title:  "Skip Me",
				If:     "trigger.branch == 'release'",
				Config: map[string]any{"title": "Should Skip"},
			},
			{
				ID:     "n_always",
				Kind:   "connector.notify",
				Title:  "Always Notify",
				If:     "always()",
				Config: map[string]any{"title": "Done ${{ inputs.target }}", "message": "Branch ${{ trigger.branch }}"},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "n_hook", FromPort: "out", To: "n_cli", ToPort: "in"},
			{ID: "e2", From: "n_manual", FromPort: "out", To: "n_cli", ToPort: "in"},
			{ID: "e3", From: "n_cli", FromPort: "out", To: "n_skip", ToPort: "in"},
			{ID: "e4", From: "n_skip", FromPort: "out", To: "n_always", ToPort: "in"},
		},
	}

	engine := &WorkflowEngine{
		Pool: NewParallelPool(2),
		OnLog: func(ch WorkflowLogChunk) {
			mu.Lock()
			chunks = append(chunks, ch)
			mu.Unlock()
		},
		Notify: func(_ context.Context, ev WorkflowNotifyEvent) {
			mu.Lock()
			notified = append(notified, ev)
			mu.Unlock()
		},
	}

	err := engine.Run(context.Background(), def, WorkflowRunOptions{
		RunID:          "wr-actions-1",
		RepoPath:       dir,
		TriggerKind:    "trigger.manual",
		TriggerNodeID:  "n_manual",
		TriggerPayload: map[string]any{"branch": "main"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, chunks)
	var logText strings.Builder
	for _, ch := range chunks {
		logText.WriteString(ch.Chunk)
	}
	require.Contains(t, logText.String(), "staging-main")
	require.Len(t, notified, 1)
	require.Equal(t, "Done staging", notified[0].Title)
	require.Equal(t, "Branch main", notified[0].Message)
}

func TestWorkflowContinueOnErrorAndTimeout(t *testing.T) {
	failCmd := "exit 2"
	if os.Getenv("OS") == "Windows_NT" {
		failCmd = "cmd /c exit /b 2"
	}
	var notified []WorkflowNotifyEvent
	def := flowcatalog.PresetDefinition{
		Slug: "continue-on-error",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:              "n_fail",
				Kind:            "connector.app_cli",
				Title:           "Soft Fail",
				ContinueOnError: true,
				Config:          map[string]any{"command": failCmd},
			},
			{
				ID:     "n_after",
				Kind:   "connector.notify",
				Title:  "After Soft Fail",
				Config: map[string]any{"title": "Reached After", "message": "exit=${{ steps.n_fail.exit_code }}"},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "n_fail", ToPort: "in"},
			{ID: "e2", From: "n_fail", FromPort: "out", To: "n_after", ToPort: "in"},
		},
	}
	engine := &WorkflowEngine{
		Notify: func(_ context.Context, ev WorkflowNotifyEvent) {
			notified = append(notified, ev)
		},
	}
	require.NoError(t, engine.Run(context.Background(), def, WorkflowRunOptions{RunID: "wr-coe", RepoPath: t.TempDir()}))
	require.Len(t, notified, 1)
	require.Equal(t, "exit=2", notified[0].Message)
}

func TestWikiOpsForwardsAllUIOptions(t *testing.T) {
	var seen []WikiOpRequest
	engine := &WorkflowEngine{
		WikiRunner: func(_ context.Context, req WikiOpRequest) (StepOutput, error) {
			seen = append(seen, req)
			return StepOutput{Payload: json.RawMessage(`{"ok":true}`), Stdout: "wiki-ok"}, nil
		},
	}
	def := WorkflowDefinition{
		ID:    "wf-wiki-opts",
		Slug:  "wiki-opts",
		Title: "Wiki Opts",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:    "w_build",
				Kind:  "fabrik.wiki_ops",
				Title: "Build",
				Config: map[string]any{
					"op":            "build",
					"mode":          "ai",
					"provider":      "opencode",
					"model":         "gpt-5.4",
					"fresh":         false,
					"replan":        true,
					"site":          false,
					"root_llms_txt": true,
					"concurrency":   6,
					"out_dir":       ".fabrik/custom-wiki",
				},
			},
			{
				ID:    "w_export",
				Kind:  "fabrik.wiki_ops",
				Title: "Export",
				Config: map[string]any{
					"op":       "export_site",
					"out_dir":  ".fabrik/custom-wiki",
					"site_dir": ".fabrik/site-out",
				},
			},
			{
				ID:    "w_ask",
				Kind:  "fabrik.wiki_ops",
				Title: "Ask",
				Config: map[string]any{
					"op":       "ask",
					"question": "How does ${{ trigger.kind }} work?",
					"provider": "claude",
					"model":    "sonnet",
				},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "w_build", ToPort: "in"},
			{ID: "e2", From: "w_build", FromPort: "out", To: "w_export", ToPort: "in"},
			{ID: "e3", From: "w_export", FromPort: "out", To: "w_ask", ToPort: "in"},
		},
	}
	require.NoError(t, engine.Run(context.Background(), def, WorkflowRunOptions{
		RunID:       "wr-wiki",
		RepoPath:    t.TempDir(),
		TriggerKind: "trigger.manual",
	}))
	require.Len(t, seen, 3)

	buildReq := seen[0]
	require.Equal(t, "build", buildReq.Op)
	require.Equal(t, "ai", buildReq.Mode)
	require.Equal(t, "opencode", buildReq.Provider)
	require.Equal(t, "gpt-5.4", buildReq.Model)
	require.False(t, buildReq.Fresh)
	require.True(t, buildReq.Replan)
	require.False(t, buildReq.Site)
	require.True(t, buildReq.RootLLMsTxt)
	require.Equal(t, 6, buildReq.Concurrency)
	require.Equal(t, ".fabrik/custom-wiki", buildReq.OutDir)

	exportReq := seen[1]
	require.Equal(t, "export_site", exportReq.Op)
	require.Equal(t, ".fabrik/site-out", exportReq.SiteDir)

	askReq := seen[2]
	require.Equal(t, "ask", askReq.Op)
	require.Equal(t, "How does trigger.manual work?", askReq.Question)
	require.Equal(t, "claude", askReq.Provider)
	require.Equal(t, "sonnet", askReq.Model)

	// Headless fallback with fail_if_stale must fail when wiki has not been built yet.
	staleEngine := &WorkflowEngine{}
	err := staleEngine.Run(context.Background(), WorkflowDefinition{
		ID:    "wf-wiki-stale",
		Slug:  "wiki-stale",
		Title: "Wiki Stale",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:     "w_status",
				Kind:   "fabrik.wiki_ops",
				Title:  "Status",
				Config: map[string]any{"op": "status", "fail_if_stale": true},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "w_status", ToPort: "in"},
		},
	}, WorkflowRunOptions{RunID: "wr-stale", RepoPath: t.TempDir()})
	require.Error(t, err)
	require.Contains(t, err.Error(), "exists=false")
}

func TestIssueOpsCreateNoteUnclaimDepClose(t *testing.T) {
	repo := t.TempDir()
	ctx := context.Background()
	db, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	blocker, err := db.Create(ctx, issuestore.CreateInput{
		Title: "Blocker issue",
		Kind:  "task",
	})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	engine := &WorkflowEngine{}
	def := WorkflowDefinition{
		ID:    "wf-issue-ops",
		Slug:  "issue-ops",
		Title: "Issue Ops",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:    "i_create",
				Kind:  "fabrik.issue_ops",
				Title: "Create",
				Config: map[string]any{
					"op":         "create",
					"title":      "Flow issue for ${{ trigger.branch }}",
					"kind":       "bug",
					"priority":   1,
					"acceptance": "All checks pass",
					"labels":     []string{"ci", "auto"},
				},
			},
			{
				ID:     "i_note",
				Kind:   "fabrik.issue_ops",
				Title:  "Note",
				Config: map[string]any{"op": "note", "reason": "Created during test"},
			},
			{
				ID:    "i_dep",
				Kind:  "fabrik.issue_ops",
				Title: "Dep",
				Config: map[string]any{
					"op":         "dep",
					"blocker_id": blocker.ID,
					"dep_kind":   "blocks",
				},
			},
			{
				ID:     "i_close",
				Kind:   "fabrik.issue_ops",
				Title:  "Close",
				Config: map[string]any{"op": "close", "reason": "Done", "force": true},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "i_create", ToPort: "in"},
			{ID: "e2", From: "i_create", FromPort: "out", To: "i_note", ToPort: "in"},
			{ID: "e3", From: "i_note", FromPort: "out", To: "i_dep", ToPort: "in"},
			{ID: "e4", From: "i_dep", FromPort: "out", To: "i_close", ToPort: "in"},
		},
	}
	require.NoError(t, engine.Run(ctx, def, WorkflowRunOptions{
		RunID:          "wr-issues",
		RepoPath:       repo,
		TriggerPayload: map[string]any{"branch": "main"},
	}))

	db2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer func() {
		if cerr := db2.Close(); cerr != nil {
			t.Errorf("close db2: %v", cerr)
		}
	}()
	all, err := db2.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, all, 2)
	var created issuestore.Issue
	for _, iss := range all {
		if iss.ID != blocker.ID {
			created = iss
		}
	}
	require.Equal(t, "Flow issue for main", created.Title)
	require.Equal(t, "bug", created.Kind)
	require.Equal(t, 1, created.Priority)
	require.Equal(t, "done", created.Status)
}

func TestConditionOperatorsAndHTTPStatusChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/created" {
			w.WriteHeader(http.StatusCreated)
			if _, werr := w.Write([]byte("created-ok")); werr != nil {
				t.Errorf("write created-ok: %v", werr)
			}
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		if _, werr := w.Write([]byte("boom")); werr != nil {
			t.Errorf("write boom: %v", werr)
		}
	}))
	defer srv.Close()

	var notified []WorkflowNotifyEvent
	engine := &WorkflowEngine{
		Notify: func(_ context.Context, ev WorkflowNotifyEvent) {
			notified = append(notified, ev)
		},
	}
	def := WorkflowDefinition{
		ID:    "wf-cond-http",
		Slug:  "cond-http",
		Title: "Cond HTTP",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:    "h_ok",
				Kind:  "connector.http_request",
				Title: "Create",
				Config: map[string]any{
					"method":          "POST",
					"url":             srv.URL + "/created",
					"expected_status": 201,
				},
			},
			{
				ID:    "c_expr",
				Kind:  "control.condition",
				Title: "Check Expr",
				Config: map[string]any{
					"op":   "expr",
					"expr": "${{ contains(steps.h_ok.stdout, 'created-ok') }}",
				},
			},
			{
				ID:     "n_true",
				Kind:   "connector.notify",
				Title:  "Matched",
				Config: map[string]any{"title": "HTTP+Expr OK"},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "h_ok", ToPort: "in"},
			{ID: "e2", From: "h_ok", FromPort: "out", To: "c_expr", ToPort: "in"},
			{ID: "e3", From: "c_expr", FromPort: "true", To: "n_true", ToPort: "in"},
		},
	}
	require.NoError(t, engine.Run(context.Background(), def, WorkflowRunOptions{RunID: "wr-ok", RepoPath: t.TempDir()}))
	require.Len(t, notified, 1)

	err := engine.Run(context.Background(), WorkflowDefinition{
		ID:    "wf-http-fail",
		Slug:  "http-fail",
		Title: "HTTP Fail",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{
				ID:    "h_bad",
				Kind:  "connector.http_request",
				Title: "Fail",
				Config: map[string]any{
					"method":               "GET",
					"url":                  srv.URL + "/err",
					"fail_on_error_status": true,
				},
			},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "h_bad", ToPort: "in"},
		},
	}, WorkflowRunOptions{RunID: "wr-fail", RepoPath: t.TempDir()})
	require.Error(t, err)
	require.Contains(t, err.Error(), "http error status 500")
}
