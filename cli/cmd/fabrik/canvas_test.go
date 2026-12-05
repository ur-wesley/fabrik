package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func useTempCanvasCLI(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func decodeEnvelope(t *testing.T, out string) map[string]any {
	t.Helper()
	idx := strings.Index(out, "{")
	require.GreaterOrEqual(t, idx, 0, "expected JSON envelope in %q", out)
	var env map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out[idx:])).Decode(&env))
	return env
}

func TestCanvasJSONEnvelopeParses(t *testing.T) {
	useTempCanvasCLI(t)

	out, err := run(t, "canvas", "project", "create", "--title", "CLI parity", "--json")
	require.NoError(t, err)
	env := decodeEnvelope(t, out)
	assert.Equal(t, true, env["ok"])
	require.Contains(t, env, "data")

	out, err = run(t, "canvas", "project", "list", "--json")
	require.NoError(t, err)
	env = decodeEnvelope(t, out)
	assert.Equal(t, true, env["ok"])
	data, ok := env["data"].([]any)
	require.True(t, ok, "lists must be [] never null, got %T", env["data"])
	assert.Len(t, data, 1)
}

func TestCanvasVirtualPromoteRefuses(t *testing.T) {
	useTempCanvasCLI(t)
	ctx := context.Background()

	p, err := canvasstore.CreateProject(ctx, "virtual brainstorm", "")
	require.NoError(t, err)
	require.Nil(t, p.RepoPath)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board V")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "winner", "", "")
	require.NoError(t, err)

	out, err := run(t, "canvas", "promote", "plan",
		"--board", b.ID, "--winner", br.ID, "--epic", "Epic V",
		"--features", `[{"title":"F1","tasks":[{"title":"T1"}]}]`,
		"--json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "virtual project - link repo first")
	env := decodeEnvelope(t, out)
	assert.Equal(t, false, env["ok"])
	require.Contains(t, env, "error")
	assert.Contains(t, env["error"], "virtual project - link repo first")
}

func TestCanvasDryRunWritesNothing(t *testing.T) {
	useTempCanvasCLI(t)
	ctx := context.Background()
	repo := t.TempDir()

	p, err := canvasstore.CreateProject(ctx, "P01 CLI", "")
	require.NoError(t, err)
	_, err = canvasstore.LinkRepo(ctx, p.ID, repo)
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board P01")
	require.NoError(t, err)
	winner, err := canvasstore.CreateBranch(ctx, b.ID, "winner", "", "")
	require.NoError(t, err)

	out, err := run(t, "canvas", "promote", "run",
		"--board", b.ID, "--winner", winner.ID, "--epic", "Dry epic",
		"--features", `[{"title":"F1","tasks":[{"title":"T1"},{"title":"T2"}]}]`,
		"--dry-run", "--json")
	require.NoError(t, err)
	env := decodeEnvelope(t, out)
	assert.Equal(t, true, env["ok"])
	data, ok := env["data"].(map[string]any)
	require.True(t, ok, "promote data must be an object, got %T", env["data"])
	assert.Equal(t, true, data["dry_run"])

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(st)
	all, err := st.List(ctx, "")
	require.NoError(t, err)
	assert.Empty(t, all, "dry-run writes nothing")
}

func TestCanvasDecideClassifyAndScoreWithModel(t *testing.T) {
	useTempCanvasCLI(t)
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSONBestEffort(w, map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"noul": 0.9},
				"door_type": map[string]any{"choice": "type1", "confidence": 0.91},
				"score_0": map[string]any{
					"score": 0.8,
					"probabilities": map[string]any{
						"Simplicity / KISS": 0.85,
					},
				},
			},
		})
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	jev := cfg.Decision.Models[canvasstore.DecisionModelJev]
	jev.Enabled = true
	jev.Endpoint = srv.URL
	jev.APIKey = "cli-jev-key"
	cfg.Decision.Models[canvasstore.DecisionModelJev] = jev
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	p, err := canvasstore.CreateProject(ctx, "Decide CLI", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board D")
	require.NoError(t, err)
	_, err = canvasstore.CreateBranch(ctx, b.ID, "opt-1", "", "")
	require.NoError(t, err)
	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "decision", Title: "Migrate auth", Body: "Evaluate hosted decision model",
	})
	require.NoError(t, err)

	out, err := run(t, "canvas", "decide", "classify", "--thought", th.ID, "--model", "jev", "--json")
	require.NoError(t, err)
	env := decodeEnvelope(t, out)
	assert.Equal(t, true, env["ok"])
	data, ok := env["data"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "type1", data["reversibility"])
	sigs, sigsOK := data["signals"].(map[string]any)
	require.True(t, sigsOK, "signals must be an object, got %T", data["signals"])
	assert.Equal(t, "jev", sigs["model_used"])

	out, err = run(t, "canvas", "decide", "score", "--thought", th.ID, "--model", "jev", "--json")
	require.NoError(t, err)
	env = decodeEnvelope(t, out)
	assert.Equal(t, true, env["ok"])
	items, ok := env["data"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
}
