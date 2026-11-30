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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NotEmpty(t, r.Header.Get("x-goog-api-key"))
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"answers": map[string]any{
				"is_type1":  map[string]any{"noul": 0.12},
				"door_type": map[string]any{"choice": "type2", "confidence": 0.75},
			},
		}))
	}))
	defer srv.Close()
	cfg := canvasstore.DecisionModelConfig{
		ModelID: "gemini-decision-1", Endpoint: srv.URL, APIKey: "gkey", TimeoutMS: 5000,
	}
	hosted, err := callGeminiDecision(context.Background(), cfg, "input text", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "type2", hosted.DoorChoice)
}
