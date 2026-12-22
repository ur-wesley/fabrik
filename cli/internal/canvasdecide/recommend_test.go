package canvasdecide

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestRecommendQuestionWithJev(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{
			"answers": {
				"loc": {
					"choice": "fabrik_wiki",
					"confidence": 0.88,
					"probabilities": {"fabrik_wiki": 0.88, "docs_wiki": 0.12}
				},
				"auto": {
					"noul": 0.82
				}
			}
		}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()

	t.Setenv("JEV_TEST_KEY", "secret-jev")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Decision.Models[canvasstore.DecisionModelJev] = canvasstore.DecisionModelConfig{
		Enabled:   true,
		ModelID:   "jev-latest",
		Endpoint:  srv.URL,
		APIKeyEnv: "JEV_TEST_KEY",
		TimeoutMS: 5000,
	}

	q := canvasacp.QuestionRequest{
		ID:    "form-1",
		Title: "Wiki Setup",
		Fields: []canvasacp.QuestionField{
			{
				Key:   "loc",
				Title: "Wiki location",
				Type:  "string",
				Options: []canvasacp.QuestionOption{
					{Value: "fabrik_wiki", Label: ".fabrik/wiki/"},
					{Value: "docs_wiki", Label: "docs/wiki/"},
				},
			},
			{
				Key:   "auto",
				Title: "Auto regenerate?",
				Type:  "boolean",
			},
		},
	}

	rec, err := RecommendQuestion(context.Background(), cfg, "Board: Auto Wiki", q)
	require.NoError(t, err)
	assert.Equal(t, "Bearer secret-jev", gotAuth)
	assert.Equal(t, "jev-latest", gotBody["model"])
	assert.Equal(t, canvasstore.DecisionModelJev, rec.ModelKey)
	assert.Equal(t, "fabrik_wiki", rec.Fields["loc"].RecommendedValue)
	assert.InDelta(t, 0.88, rec.Fields["loc"].Confidence, 0.001)
	assert.Equal(t, "true", rec.Fields["auto"].RecommendedValue)
	assert.InDelta(t, 0.82, rec.Fields["auto"].Confidence, 0.001)
}

func TestRecommendQuestionWithGeminiDecision2(t *testing.T) {
	var gotBody map[string]any
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{
			"answers": {
				"loc": {
					"selected_option": "docs_wiki",
					"confidence": 0.91
				},
				"auto": {
					"value": 0.0
				}
			}
		}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	for k, mc := range cfg.Decision.Models {
		mc.Enabled = k == canvasstore.DecisionModelGemini
		cfg.Decision.Models[k] = mc
	}
	gm := cfg.Decision.Models[canvasstore.DecisionModelGemini]
	gm.ModelID = "gemini-decision-2"
	gm.Endpoint = srv.URL
	gm.APIKey = "gkey"
	gm.Enabled = true
	cfg.Decision.Models[canvasstore.DecisionModelGemini] = gm

	q := canvasacp.QuestionRequest{
		ID:    "form-g2",
		Title: "Wiki Setup",
		Fields: []canvasacp.QuestionField{
			{
				Key:   "loc",
				Title: "Wiki location",
				Type:  "string",
				Options: []canvasacp.QuestionOption{
					{Value: "fabrik_wiki", Label: ".fabrik/wiki/"},
					{Value: "docs_wiki", Label: "docs/wiki/"},
				},
			},
			{
				Key:   "auto",
				Title: "Auto regenerate?",
				Type:  "boolean",
			},
		},
	}

	rec, err := RecommendQuestion(context.Background(), cfg, "Board: Auto Wiki", q)
	require.NoError(t, err)
	assert.Equal(t, "gkey", gotKey)
	assert.Equal(t, "gemini-decision-2", gotBody["model"])
	assert.Contains(t, gotBody, "input")
	assert.Equal(t, canvasstore.DecisionModelGemini, rec.ModelKey)
	assert.Equal(t, "docs_wiki", rec.Fields["loc"].RecommendedValue)
	assert.InDelta(t, 0.91, rec.Fields["loc"].Confidence, 0.001)
	assert.Equal(t, "false", rec.Fields["auto"].RecommendedValue)
	assert.InDelta(t, 1.0, rec.Fields["auto"].Confidence, 0.001)
}

func TestRecommendQuestionNoHostedModelSilent(t *testing.T) {
	cfg := canvasstore.DefaultCanvasConfig()
	for k, mc := range cfg.Decision.Models {
		mc.Enabled = false
		cfg.Decision.Models[k] = mc
	}
	q := canvasacp.QuestionRequest{
		ID:    "form-2",
		Title: "Pick",
		Fields: []canvasacp.QuestionField{
			{
				Key:  "k",
				Type: "string",
				Options: []canvasacp.QuestionOption{
					{Value: "a", Label: "A"},
					{Value: "b", Label: "B"},
				},
			},
		},
	}
	rec, err := RecommendQuestion(context.Background(), cfg, "", q)
	require.NoError(t, err)
	assert.Empty(t, rec.ModelKey)
	assert.Empty(t, rec.Fields)
}

func TestRecommendQuestionNormalizesSelectAndMultiSelectTypes(t *testing.T) {
	var gotQuestions map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if qs, ok := body["questions"].(map[string]any); ok {
			gotQuestions = qs
		}
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{
			"answers": {
				"freq": {
					"choice": "Weekly",
					"confidence": 0.85
				},
				"channels": {
					"choice": "email",
					"probabilities": {"email": 0.7, "slack": 0.6},
					"confidence": 0.7
				}
			}
		}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()

	cfg := canvasstore.DefaultCanvasConfig()
	for k, mc := range cfg.Decision.Models {
		mc.Enabled = k == canvasstore.DecisionModelJev
		cfg.Decision.Models[k] = mc
	}
	cfg.Decision.Models[canvasstore.DecisionModelJev] = canvasstore.DecisionModelConfig{
		Enabled:   true,
		ModelID:   "jev-latest",
		Endpoint:  srv.URL,
		APIKey:    "secret-jev",
		TimeoutMS: 5000,
	}

	q := canvasacp.QuestionRequest{
		ID:    "form-aliases",
		Title: "Auth renewal",
		Fields: []canvasacp.QuestionField{
			{
				Key:   "freq",
				Title: "Renewal frequency",
				Type:  "select",
				Options: []canvasacp.QuestionOption{
					{Value: "", Label: "Weekly"},
					{Value: "monthly", Label: "Monthly"},
				},
			},
			{
				Key:   "channels",
				Title: "Notify channels",
				Type:  "multi_select",
				Options: []canvasacp.QuestionOption{
					{Value: "email", Label: "Email"},
					{Value: "slack", Label: "Slack"},
				},
			},
		},
	}

	rec, err := RecommendQuestion(context.Background(), cfg, "Board: Auth", q)
	require.NoError(t, err)
	assert.Contains(t, gotQuestions, "freq")
	assert.Contains(t, gotQuestions, "channels")
	assert.Equal(t, "Weekly", rec.Fields["freq"].RecommendedValue)
	assert.ElementsMatch(t, []string{"email", "slack"}, rec.Fields["channels"].RecommendedValues)
}
