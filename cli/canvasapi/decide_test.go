package canvasapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestDecideWithModelScoreAndCommit(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	ResetForTest()
	t.Cleanup(func() {
		ResetForTest()
		canvasstore.ResetSharedPoolForTest()
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"noul": 0.91},
				"door_type": map[string]any{"choice": "type1", "confidence": 0.93},
				"score_0": map[string]any{
					"score": 0.85,
					"probabilities": map[string]any{
						canvasdecide.CritSimplicity:  0.8,
						canvasdecide.CritBlastRadius: 0.6,
					},
				},
			},
		}); err != nil {
			assert.NoError(t, err)
		}
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	jev := cfg.Decision.Models[canvasstore.DecisionModelJev]
	jev.Enabled = true
	jev.Endpoint = srv.URL
	jev.APIKey = "test-jev-key"
	cfg.Decision.Models[canvasstore.DecisionModelJev] = jev
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	proj, err := CreateProject("Decide API", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "B1")
	require.NoError(t, err)
	br, err := CreateBranch(board.ID, "option-a", "", "")
	require.NoError(t, err)
	th, err := CreateThought(board.ID, ThoughtInput{
		Kind: "decision", Title: "Choose storage", Body: "Need decision model evaluation",
	})
	require.NoError(t, err)

	clsOut, err := DecideClassifyWithModel(th.ID, "jev")
	require.NoError(t, err)
	assert.Equal(t, canvasdecide.Type1, clsOut.Classification.Reversibility)
	assert.Equal(t, "jev", clsOut.Classification.Signals["model_used"])

	optsJSON, err := json.Marshal([]canvasdecide.OptionInput{{BranchID: br.ID, Label: br.Name}})
	require.NoError(t, err)
	scored, err := DecideScoreOptions(th.ID, "jev", string(optsJSON))
	require.NoError(t, err)
	assert.Equal(t, "jev", scored.ModelKey)
	require.Len(t, scored.Options, 1)
	assert.Greater(t, scored.Options[0].Scores[canvasdecide.CritSimplicity], 3.0)

	critJSON, err := json.Marshal([]canvasdecide.Criterion{{Name: canvasdecide.CritSimplicity, Weight: 1}})
	require.NoError(t, err)
	upOptsJSON, err := json.Marshal([]canvasdecide.OptionInput{{
		BranchID: br.ID,
		Label:    br.Name,
		Scores:   map[string]float64{canvasdecide.CritSimplicity: 4},
	}})
	require.NoError(t, err)
	wbJSON := `{"customer_problem":"slow","press_release":"fast","faq_risks":"none","reversal_cost":"high"}`
	_, err = DecideUpsert(th.ID, canvasdecide.Type1, 88, wbJSON, string(critJSON), string(upOptsJSON))
	require.NoError(t, err)

	committed, err := DecideCommit(th.ID, br.ID, "aligned", "alice", "")
	require.NoError(t, err)
	require.NotNil(t, committed.Decision.SelectedBranchID)
	assert.Equal(t, br.ID, *committed.Decision.SelectedBranchID)
	assert.NotNil(t, committed.MemoryID)
}
