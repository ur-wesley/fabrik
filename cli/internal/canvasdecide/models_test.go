package canvasdecide

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestMergeHostedClassificationUsesNoulThreshold(t *testing.T) {
	local := Classification{Reversibility: Type2, Confidence: 60, Signals: map[string]any{}}
	hosted := hostedAnswers{IsType1Prob: 0.8, DoorChoice: "type2", Confidence: 0.82}
	cfg := canvasstore.DecisionModelConfig{NoulType1Threshold: 0.65}
	out := mergeHostedClassification(local, hosted, cfg, "jev")
	assert.Equal(t, Type2, out.Reversibility)
	hosted.DoorChoice = ""
	hosted.IsType1Prob = 0.9
	out = mergeHostedClassification(local, hosted, cfg, "jev")
	assert.Equal(t, Type1, out.Reversibility)
}

func TestCallJevViaHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test", r.Header.Get("Authorization"))
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1": map[string]any{"noul": 0.2},
				"door_type": map[string]any{
					"choice":     "type2",
					"confidence": 0.88,
				},
			},
		}))
	}))
	defer srv.Close()
	cfg := canvasstore.DecisionModelConfig{
		ModelID: "jev-latest", Endpoint: srv.URL, APIKey: "test", TimeoutMS: 5000,
	}
	hosted, err := callJev(context.Background(), cfg, "sample state", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "type2", hosted.DoorChoice)
	assert.InDelta(t, 0.2, hosted.IsType1Prob, 0.001)
}

func TestCallGeminiDecisionViaHTTP(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NotEmpty(t, r.Header.Get("x-goog-api-key"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"noul": 0.12},
				"door_type": map[string]any{"selected_option": "type2", "confidence": 0.75},
			},
		}))
	}))
	defer srv.Close()
	cfg := canvasstore.DecisionModelConfig{
		ModelID: "gemini-decision-2", Endpoint: srv.URL, APIKey: "gkey", TimeoutMS: 5000,
	}
	hosted, err := callGeminiDecision(context.Background(), cfg, "input text", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "gemini-decision-2", gotBody["model"])
	assert.Equal(t, "input text", gotBody["input"])
	assert.Equal(t, "type2", hosted.DoorChoice)
}

func TestPostHostedDecisionDoorTypeValueFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"door_type": map[string]any{"value": "Type1", "confidence": 0.9},
		}))
	}))
	defer srv.Close()
	hosted, err := postHostedDecision(context.Background(), DecisionPostRequest{
		Endpoint: srv.URL, APIKey: "k", Flavor: "gemini", TimeoutMS: 5000,
		Body: map[string]any{"model": "gemini-decision-2"},
	})
	require.NoError(t, err)
	assert.Equal(t, "type1", hosted.DoorChoice)
	assert.InDelta(t, 0.9, hosted.Confidence, 0.001)
}

func TestEvaluateThoughtLegacyGeminiAlias(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"value": 0.1},
				"door_type": map[string]any{"choice": "type2", "confidence": 0.8},
			},
		}))
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Decision.AutoFallbackToLocal = false
	gm := cfg.Decision.Models[canvasstore.DecisionModelGemini]
	gm.ModelID = "gemini-decision-2"
	gm.Endpoint = srv.URL
	gm.APIKey = "gkey"
	gm.Enabled = true
	cfg.Decision.Models[canvasstore.DecisionModelGemini] = gm

	out, err := EvaluateThought(context.Background(), EvaluateInput{
		Thought:       canvasstore.Thought{Title: "Add schema migration", Body: "Alter the auth table."},
		ModelOverride: "gemini-decision-1",
		Config:        cfg,
	})
	require.NoError(t, err)
	assert.Equal(t, Type2, out.Reversibility)
	assert.Equal(t, canvasstore.DecisionModelGemini, out.Signals["model_used"])
	assert.Equal(t, "gemini-decision-2", gotBody["model"])
	assert.Contains(t, gotBody, "input")

	res, err := TestDecisionModel(context.Background(), cfg, "gemini-decision-1")
	require.NoError(t, err)
	assert.Equal(t, canvasstore.DecisionModelGemini, res.ModelKey)
	assert.True(t, res.OK, res.Message)
	assert.Equal(t, "gemini-decision-2", gotBody["model"])
}

func TestScoreOptionsWithModelAcceptsZeroProbability(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"score_0": map[string]any{
					"probabilities": map[string]any{
						"A": 0.0,
						"B": 1.0,
					},
				},
			},
		}))
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	gm := cfg.Decision.Models[canvasstore.DecisionModelGemini]
	gm.Endpoint = srv.URL
	gm.APIKey = "gkey"
	gm.Enabled = true
	cfg.Decision.Models[canvasstore.DecisionModelGemini] = gm
	cfg.Rubric.DefaultCriteria = []canvasstore.RubricCriterion{
		{Name: "A", Weight: 1},
		{Name: "B", Weight: 1},
	}
	cfg.Rubric.ScoreScaleMin = 1
	cfg.Rubric.ScoreScaleMax = 5

	scored, err := ScoreOptionsWithModel(context.Background(), ScoreOptionsInput{
		Thought:  canvasstore.Thought{Title: "Pick", Body: "Option"},
		ModelKey: "gemini-decision-1",
		Options:  []OptionInput{{BranchID: "b1", Label: "One"}},
		Config:   cfg,
	})
	require.NoError(t, err)
	require.Len(t, scored, 1)
	assert.InDelta(t, 1.0, scored[0].Scores["A"], 0.001, "0.0 maps to min scale")
	assert.InDelta(t, 5.0, scored[0].Scores["B"], 0.001, "1.0 maps to max scale")
}
