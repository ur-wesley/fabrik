package flowcatalog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateDefinitionBuiltinPresetsAreValid(t *testing.T) {
	for _, p := range BuiltinPresets() {
		rep := ValidateDefinition(p)
		require.True(t, rep.Valid, "preset %s should validate cleanly: %+v", p.Slug, rep.Errors)
		require.Empty(t, rep.Errors)
	}
}

func TestValidateDefinitionCatchesErrorsAndWarnings(t *testing.T) {
	bad := PresetDefinition{
		Slug:  "bad-flow",
		Title: "Bad Flow",
		Nodes: []PresetNode{
			{ID: "n1", Kind: "subagent.subagent.builder", Title: "Broken Agent"},
			{ID: "n2", Kind: "connector.app_cli", Title: "Empty CLI"},
			{ID: "n3", Kind: "connector.notify", Title: "Orphan"},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n1", FromPort: "out", To: "n2", ToPort: "in"},
			{ID: "e2", From: "n2", FromPort: "out", To: "n1", ToPort: "in"},
		},
	}
	rep := ValidateDefinition(bad)
	require.False(t, rep.Valid)

	codes := map[string]bool{}
	for _, e := range rep.Errors {
		codes[e.Code] = true
	}
	require.True(t, codes["double_subagent_prefix"])
	require.True(t, codes["missing_command"])
	require.True(t, codes["cycle"])

	warnCodes := map[string]bool{}
	for _, w := range rep.Warnings {
		warnCodes[w.Code] = true
	}
	require.True(t, warnCodes["no_trigger"])
	require.True(t, warnCodes["disconnected_node"])
}

func TestValidateSlugRejectsTraversalAndUnsafeChars(t *testing.T) {
	require.NoError(t, ValidateSlug("build-and-verify"))
	require.NoError(t, ValidateSlug("my_flow_1"))

	for _, bad := range []string{"", "  ", "../evil", "..\\evil", "a/b", "a\\b", ".hidden", "Upper", "a b"} {
		require.Error(t, ValidateSlug(bad), "slug %q must be rejected", bad)
		rep := ValidateDefinition(PresetDefinition{
			Slug:  bad,
			Title: "Test",
			Nodes: []PresetNode{{ID: "n1", Kind: "trigger.manual", Title: "Start"}},
		})
		require.False(t, rep.Valid, "definition with slug %q must be invalid", bad)
	}
}

func TestValidateTriggerConfigsAndConcurrency(t *testing.T) {
	bad := PresetDefinition{
		Slug:        "trigger-errors",
		Title:       "Trigger Errors",
		TimeoutSec:  -1,
		Concurrency: &FlowConcurrency{Group: "", Mode: "invalid"},
		Nodes: []PresetNode{
			{
				ID:    "n_manual",
				Kind:  "trigger.manual",
				Title: "Manual",
				Config: map[string]any{"inputs": []any{
					map[string]any{"name": "env", "type": "bogus"},
					map[string]any{"name": "env", "type": "string"},
				}},
			},
			{
				ID:     "n_hook",
				Kind:   "trigger.git_hook",
				Title:  "Hook",
				Config: map[string]any{"events": []string{"invalid-hook"}},
			},
			{
				ID:     "n_watch",
				Kind:   "trigger.file_watch",
				Title:  "Watch",
				Config: map[string]any{"debounce_ms": -5},
			},
			{
				ID:    "n_cron",
				Kind:  "trigger.schedule",
				Title: "Cron",
			},
			{
				ID:     "n_hook_http",
				Kind:   "trigger.webhook_event",
				Title:  "Webhook",
				Config: map[string]any{"methods": []string{"TRACE"}},
			},
		},
	}
	rep := ValidateDefinition(bad)
	require.False(t, rep.Valid)
	codes := map[string]bool{}
	for _, e := range rep.Errors {
		codes[e.Code] = true
	}
	require.True(t, codes["invalid_timeout"])
	require.True(t, codes["invalid_concurrency_mode"])
	require.True(t, codes["invalid_manual_input_type"])
	require.True(t, codes["duplicate_manual_input"])
	require.True(t, codes["invalid_git_hook"])
	require.True(t, codes["invalid_debounce_ms"])
	require.True(t, codes["missing_cron"])
	require.True(t, codes["invalid_webhook_method"])

	warnCodes := map[string]bool{}
	for _, w := range rep.Warnings {
		warnCodes[w.Code] = true
	}
	require.True(t, warnCodes["empty_concurrency_group"])
	require.True(t, warnCodes["empty_watch_paths"])
}
