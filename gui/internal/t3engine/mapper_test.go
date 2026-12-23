package t3engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func mapTestBoolPtr(v bool) *bool { return &v }
func mapTestIntPtr(v int) *int    { return &v }

func TestNormalizeProviderNames(t *testing.T) {
	toT3 := []struct {
		in   string
		want string
	}{
		{"claude", "claudeAgent"},
		{" Claude ", "claudeAgent"},
		{"claudeAgent", "claudeAgent"},
		{"claude-agent", "claudeAgent"},
		{"codex", "codex"},
		{"opencode", "opencode"},
		{"cursor", "cursor"},
		{"antigravity", "antigravity"},
		{"grok", "grok"},
		{"pi", "pi"},
		{"fx", "fx"},
		{"kiro", "kiro"},
		{"muse", "muse"},
		{"acpRegistry", "acpRegistry"},
		{" custom-instance ", "custom-instance"},
		{"", ""},
		{"   ", ""},
	}
	for _, tc := range toT3 {
		if got := NormalizeToT3Provider(tc.in); got != tc.want {
			t.Errorf("NormalizeToT3Provider(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	toFabrik := []struct {
		in   string
		want string
	}{
		{"claudeAgent", "claude"},
		{" claudeagent ", "claude"},
		{"claude", "claude"},
		{"codex", "codex"},
		{"opencode", "opencode"},
		{"cursor", "cursor"},
		{"antigravity", "antigravity"},
		{"grok", "grok"},
		{"pi", "pi"},
		{"fx", "fx"},
		{"kiro", "kiro"},
		{"muse", "muse"},
		{"acpRegistry", "acpRegistry"},
		{" custom ", "custom"},
		{"", ""},
	}
	for _, tc := range toFabrik {
		if got := NormalizeToFabrikProvider(tc.in); got != tc.want {
			t.Errorf("NormalizeToFabrikProvider(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	// Roundtrip through both directions for the providers that share a name.
	for _, p := range []string{"codex", "opencode", "cursor", "antigravity", "grok", "pi"} {
		if got := NormalizeToFabrikProvider(NormalizeToT3Provider(p)); got != p {
			t.Errorf("roundtrip %q -> %q", p, got)
		}
	}
	if got := NormalizeToFabrikProvider(NormalizeToT3Provider("claude")); got != "claude" {
		t.Fatalf("claude roundtrip = %q", got)
	}
}

func TestMapProvidersToDiscovery(t *testing.T) {
	if got := MapProvidersToDiscovery(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil providers = %#v, want empty non-nil slice", got)
	}

	providers := []ServerProvider{
		{
			InstanceID:     "codex",
			Driver:         "codex",
			Enabled:        true,
			Installed:      true,
			Version:        "1.2.3",
			Status:         "ready",
			NativeSessions: &ServerProviderNativeSessions{CanList: true, CanLoad: true, CanResume: true},
			Models: []ServerProviderModel{
				{
					Slug:      "gpt-6.3-astra",
					Name:      "GPT 6.3 Astra",
					IsDefault: mapTestBoolPtr(true),
					Capabilities: &ModelCapabilities{
						OptionDescriptors: []ModelOptionDescriptor{
							{
								ID:           "effort",
								Label:        "Effort",
								Type:         "select",
								Role:         "reasoning",
								CurrentValue: "high",
								Options: []ModelOptionChoice{
									{ID: "low", Label: "Low"},
									{ID: "high", Label: "High", IsDefault: true},
								},
							},
						},
					},
				},
			},
		},
		{
			InstanceID:        "claudeAgent",
			Driver:            "claudeAgent",
			Enabled:           true,
			Installed:         false,
			Version:           "0.9.0",
			Status:            "error",
			Message:           "claude not found",
			UnavailableReason: "binary missing",
			Models:            nil,
		},
		{
			InstanceID: "grok",
			Driver:     "grok",
			Enabled:    true,
			Installed:  true,
			Status:     "warning",
			Message:    "update available",
			Models:     []ServerProviderModel{},
		},
	}

	got := MapProvidersToDiscovery(providers)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	codex := got[0]
	if codex.Provider != "codex" || codex.Binary != "codex" {
		t.Fatalf("codex provider/binary = %q/%q", codex.Provider, codex.Binary)
	}
	if !codex.Enabled || !codex.Installed || !codex.IsDefault {
		t.Fatalf("codex flags = %+v", codex)
	}
	if codex.Version != "1.2.3" || codex.DefaultModel != "gpt-6.3-astra" {
		t.Fatalf("codex version/default = %q/%q", codex.Version, codex.DefaultModel)
	}
	if codex.ModelsCount != 1 || codex.TotalModelsCount != 1 || len(codex.AvailableModels) != 1 {
		t.Fatalf("codex model counts = %d/%d/%d", codex.ModelsCount, codex.TotalModelsCount, len(codex.AvailableModels))
	}
	if !codex.ThinkingEnabled || codex.ThinkingLevel != "high" {
		t.Fatalf("codex thinking = %v/%q", codex.ThinkingEnabled, codex.ThinkingLevel)
	}
	if codex.ModelAccess != "all" || codex.Fallback {
		t.Fatalf("codex access/fallback = %q/%v", codex.ModelAccess, codex.Fallback)
	}
	if codex.Error != "" {
		t.Fatalf("codex unexpected error = %q", codex.Error)
	}
	if !codex.Capabilities.InterruptTurn || !codex.Capabilities.InteractiveAsk ||
		!codex.Capabilities.InteractiveQuestions || !codex.Capabilities.ResumeSession ||
		!codex.Capabilities.QueuedMessages || !codex.Capabilities.Compact {
		t.Fatalf("codex capabilities = %+v", codex.Capabilities)
	}
	model := codex.AvailableModels[0]
	if model.ID != "gpt-6.3-astra" || model.Label != "GPT 6.3 Astra" {
		t.Fatalf("codex model = %+v", model)
	}
	if model.ReasoningMode != "effort" || !reflect.DeepEqual(model.ReasoningLevels, []string{"low", "high"}) ||
		model.Reasoning != "high" {
		t.Fatalf("codex model reasoning = %+v", model)
	}

	claude := got[1]
	if claude.Provider != "claude" || claude.Binary != "claude" {
		t.Fatalf("claude provider/binary = %q/%q", claude.Provider, claude.Binary)
	}
	if claude.IsDefault || !claude.Enabled || claude.Installed {
		t.Fatalf("claude flags = %+v", claude)
	}
	if !claude.Fallback || claude.Error != "claude not found" {
		t.Fatalf("claude fallback/error = %v/%q", claude.Fallback, claude.Error)
	}
	if claude.AvailableModels == nil || len(claude.AvailableModels) != 0 {
		t.Fatalf("claude models = %#v", claude.AvailableModels)
	}
	if claude.ModelsCount != 0 || claude.TotalModelsCount != 0 {
		t.Fatalf("claude counts = %d/%d", claude.ModelsCount, claude.TotalModelsCount)
	}
	if claude.Capabilities.ResumeSession {
		t.Fatalf("claude without nativeSessions should not report resume: %+v", claude.Capabilities)
	}

	grok := got[2]
	if grok.Provider != "grok" || grok.IsDefault || grok.Fallback {
		t.Fatalf("grok flags = %+v", grok)
	}
	if grok.Error != "update available" {
		t.Fatalf("grok warning = %q", grok.Error)
	}

	// Only enabled+installed providers can be flagged default; a lone
	// disabled provider never becomes default.
	disabled := MapProvidersToDiscovery([]ServerProvider{{
		InstanceID: "opencode",
		Driver:     "opencode",
		Enabled:    false,
		Installed:  true,
		Status:     "disabled",
		Models:     []ServerProviderModel{{Slug: "m", Name: "M"}},
	}})
	if len(disabled) != 1 || disabled[0].IsDefault || disabled[0].ModelsCount != 0 ||
		disabled[0].TotalModelsCount != 1 {
		t.Fatalf("disabled provider = %+v", disabled)
	}

	// Empty instanceId falls back to driver normalization.
	fallback := MapProvidersToDiscovery([]ServerProvider{{
		InstanceID: "",
		Driver:     "claudeAgent",
		Enabled:    true,
		Installed:  true,
		Models:     []ServerProviderModel{},
	}})
	if len(fallback) != 1 || fallback[0].Provider != "claude" || !fallback[0].IsDefault {
		t.Fatalf("driver fallback provider = %+v", fallback)
	}
}

func TestMapProviderModelsReasoningOptions(t *testing.T) {
	p := ServerProvider{
		Models: []ServerProviderModel{
			{Slug: "m1", Name: "Model One"},
			{
				Slug:      "m2",
				ShortName: "Short Two",
				Capabilities: &ModelCapabilities{
					OptionDescriptors: []ModelOptionDescriptor{{
						ID:           "effort",
						Label:        "Effort",
						Type:         "select",
						Role:         "reasoning",
						CurrentValue: "high",
						Options: []ModelOptionChoice{
							{ID: "low", Label: "Low"},
							{ID: "high", Label: "High", IsDefault: true},
						},
					}},
				},
			},
			{
				Slug: "m3",
				Name: "Model Three",
				Capabilities: &ModelCapabilities{
					OptionDescriptors: []ModelOptionDescriptor{{
						ID:    "thought_level",
						Label: "Thought level",
						Type:  "select",
						Options: []ModelOptionChoice{
							{ID: "high", Label: "High", IsDefault: true},
							{ID: "low", Label: "Low"},
						},
					}},
				},
			},
			{
				Slug: "m4",
				Name: "Model Four",
				Capabilities: &ModelCapabilities{
					OptionDescriptors: []ModelOptionDescriptor{{
						ID:           "thinking",
						Label:        "Thinking",
						Type:         "boolean",
						Role:         "reasoning",
						CurrentValue: true,
					}},
				},
			},
			{Slug: "", Name: "Skipped"},
			{Slug: "m5", Name: "Model Five", Capabilities: &ModelCapabilities{
				OptionDescriptors: []ModelOptionDescriptor{{
					ID: "mode", Label: "Mode", Type: "select", Role: "mode",
					Options: []ModelOptionChoice{{ID: "plan", Label: "Plan"}},
				}},
			}},
		},
	}

	got := MapProviderModels(p)
	if len(got) != 5 {
		t.Fatalf("len = %d, want 5: %+v", len(got), got)
	}
	if got[0].ID != "m1" || got[0].Label != "Model One" || got[0].ReasoningMode != "" ||
		len(got[0].ReasoningLevels) != 0 || got[0].Reasoning != "" {
		t.Fatalf("m1 = %+v", got[0])
	}
	if got[1].ID != "m2" || got[1].Label != "Short Two" || got[1].ReasoningMode != "effort" ||
		!reflect.DeepEqual(got[1].ReasoningLevels, []string{"low", "high"}) || got[1].Reasoning != "high" {
		t.Fatalf("m2 = %+v", got[1])
	}
	if got[2].ID != "m3" || got[2].ReasoningMode != "effort" ||
		!reflect.DeepEqual(got[2].ReasoningLevels, []string{"high", "low"}) || got[2].Reasoning != "high" {
		t.Fatalf("m3 = %+v", got[2])
	}
	if got[3].ID != "m4" || got[3].ReasoningMode != "effort" ||
		!reflect.DeepEqual(got[3].ReasoningLevels, []string{"off", "on"}) || got[3].Reasoning != "on" {
		t.Fatalf("m4 = %+v", got[3])
	}
	if got[4].ID != "m5" || got[4].ReasoningMode != "" || len(got[4].ReasoningLevels) != 0 {
		t.Fatalf("m5 mode descriptor must not become reasoning: %+v", got[4])
	}
}

func TestMapRuntimeModeAndAccessMode(t *testing.T) {
	runtimeCases := []struct {
		in   string
		want string
	}{
		{"", "full-access"},
		{"full", "full-access"},
		{"full-access", "full-access"},
		{" FULL ", "full-access"},
		{"auto", "auto"},
		{"auto-accept-edits", "auto-accept-edits"},
		{"ask", "approval-required"},
		{"approval-required", "approval-required"},
		{"read-only", "approval-required"},
		{"readonly", "approval-required"},
		{"unknown", "full-access"},
	}
	for _, tc := range runtimeCases {
		if got := MapRuntimeMode(tc.in); got != tc.want {
			t.Errorf("MapRuntimeMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	accessCases := []struct {
		in   string
		want string
	}{
		{"", "full"},
		{"full", "full"},
		{"full-access", "full"},
		{"auto", "auto"},
		{"auto-accept-edits", "auto"},
		{"approval-required", "ask"},
		{"ask", "ask"},
		{"read-only", "read-only"},
		{"unknown", "full"},
	}
	for _, tc := range accessCases {
		if got := MapAccessMode(tc.in); got != tc.want {
			t.Errorf("MapAccessMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, access := range []string{"full", "auto", "ask", "read-only"} {
		if got := MapAccessMode(MapRuntimeMode(access)); got != access && !(access == "read-only" && got == "ask") {
			t.Errorf("access roundtrip %q -> %q", access, got)
		}
	}
	for _, mode := range []string{"full-access", "auto", "approval-required"} {
		if got := MapRuntimeMode(MapAccessMode(mode)); got != mode {
			t.Errorf("runtime roundtrip %q -> %q", mode, got)
		}
	}
}

func TestMapInteractionModeAndAgent(t *testing.T) {
	modeCases := []struct {
		agent string
		want  string
	}{
		{"architect", "plan"},
		{"ARCHITECT", "plan"},
		{"plan", "plan"},
		{"general", "default"},
		{"discuss", "default"},
		{"build", "default"},
		{"", "default"},
		{"custom", "default"},
	}
	for _, tc := range modeCases {
		if got := MapInteractionMode(tc.agent); got != tc.want {
			t.Errorf("MapInteractionMode(%q) = %q, want %q", tc.agent, got, tc.want)
		}
	}

	agentCases := []struct {
		mode     string
		fallback string
		want     string
	}{
		{"plan", "", "architect"},
		{"PLAN", "general", "architect"},
		{"default", "", "general"},
		{"default", "general", "general"},
		{"default", "discuss", "discuss"},
		{"default", "architect", "general"},
		{"default", "plan", "general"},
		{"", "", "general"},
		{"unknown", "discuss", "discuss"},
		{"unknown", "", "general"},
		{"default", "builder", "builder"},
	}
	for _, tc := range agentCases {
		if got := MapAgentFromInteractionMode(tc.mode, tc.fallback); got != tc.want {
			t.Errorf("MapAgentFromInteractionMode(%q,%q) = %q, want %q",
				tc.mode, tc.fallback, got, tc.want)
		}
	}
	if got := MapInteractionMode(MapAgentFromInteractionMode("plan", "")); got != "plan" {
		t.Fatalf("plan roundtrip = %q", got)
	}
	if got := MapAgentFromInteractionMode(MapInteractionMode("general"), ""); got != "general" {
		t.Fatalf("general roundtrip = %q", got)
	}
}

func TestMapThreadToSession(t *testing.T) {
	shell := ThreadShell{
		ID:                  "t-1",
		ProjectID:           "proj-1",
		Title:               "Fix bug",
		ProviderInstanceID:  "claudeAgent",
		ModelSelection:      ModelSelection{InstanceID: "claudeAgent", Model: "claude-opus-5-5"},
		RuntimeMode:         "auto",
		InteractionMode:     "plan",
		Branch:              "fabrik/fix-bug",
		WorktreePath:        "/repo/.fabrik/worktrees/chat-1",
		ArchivedAt:          "2026-01-04T00:00:00Z",
		CreatedAt:           "2026-01-01T00:00:00Z",
		UpdatedAt:           "2026-01-03T00:00:00Z",
		LatestRunStartedAt:  "2026-01-02T01:00:00Z",
		LatestUserMessageAt: "2026-01-02T00:30:00Z",
		LatestVisibleMessage: &LatestVisibleMessage{
			ID:        "m1",
			Role:      "assistant",
			Text:      "done",
			UpdatedAt: "2026-01-02T02:00:00Z",
		},
	}
	meta := &ThreadMeta{
		T3ThreadID:      "t-1",
		T3ProjectID:     "proj-1",
		BoardID:         "board-1",
		RepoPath:        "/repo",
		ScopeJSON:       `{"cards":["c1"]}`,
		ToolsConfigJSON: `{"skills":{"s":true}}`,
		FlowJSON:        `{"gate":"build"}`,
		Agent:           "general",
		ThinkingLevel:   "high",
		AccessMode:      "full",
	}

	sess := MapThreadToSession(shell, meta)
	if sess.ID != "t-1" || sess.Title != "Fix bug" {
		t.Fatalf("id/title = %q/%q", sess.ID, sess.Title)
	}
	if sess.Provider != "claude" {
		t.Fatalf("provider = %q, want claude", sess.Provider)
	}
	if sess.Model != "claude-opus-5-5" {
		t.Fatalf("model = %q", sess.Model)
	}
	if sess.AccessMode != "auto" {
		t.Fatalf("access mode = %q, want auto", sess.AccessMode)
	}
	if sess.Agent != "architect" {
		t.Fatalf("agent = %q, want architect", sess.Agent)
	}
	if sess.BoardID != "board-1" || sess.ScopeJSON != meta.ScopeJSON || sess.ToolsConfigJSON != meta.ToolsConfigJSON {
		t.Fatalf("overlay fields = %+v", sess)
	}
	if sess.ThinkingLevel != "high" {
		t.Fatalf("thinking level = %q", sess.ThinkingLevel)
	}
	if sess.WorktreePath != shell.WorktreePath || sess.WorktreeBranch != shell.Branch {
		t.Fatalf("worktree = %q/%q", sess.WorktreePath, sess.WorktreeBranch)
	}
	if sess.ArchivedAt != shell.ArchivedAt || sess.CreatedAt != shell.CreatedAt {
		t.Fatalf("timestamps = %q/%q", sess.ArchivedAt, sess.CreatedAt)
	}
	if sess.LastTurnAt != "2026-01-02T01:00:00Z" {
		t.Fatalf("last turn at = %q", sess.LastTurnAt)
	}
	if sess.LastMessageAt != "2026-01-02T02:00:00Z" {
		t.Fatalf("last message at = %q", sess.LastMessageAt)
	}

	// Nil metadata applies Fabrik defaults.
	plain := ThreadShell{
		ID:                 "t-2",
		Title:              "Plain",
		ProviderInstanceID: "codex",
		ModelSelection:     ModelSelection{InstanceID: "codex", Model: "gpt-6.3-astra"},
		RuntimeMode:        "full-access",
		InteractionMode:    "default",
		UpdatedAt:          "2026-02-01T00:00:00Z",
	}
	plainSess := MapThreadToSession(plain, nil)
	if plainSess.Provider != "codex" || plainSess.AccessMode != "full" || plainSess.Agent != "general" {
		t.Fatalf("plain session = %+v", plainSess)
	}
	if plainSess.ScopeJSON != "{}" || plainSess.ToolsConfigJSON != "{}" || plainSess.ThinkingLevel != "auto" {
		t.Fatalf("plain defaults = %+v", plainSess)
	}
	if plainSess.BoardID != "" || plainSess.LastMessageAt != "2026-02-01T00:00:00Z" {
		t.Fatalf("plain metadata = %+v", plainSess)
	}

	// Empty runtimeMode falls back to overlay access_mode; a custom non-plan
	// agent is preserved under interactionMode=default.
	custom := MapThreadToSession(
		ThreadShell{ID: "t-3", InteractionMode: "default"},
		&ThreadMeta{Agent: "discuss", AccessMode: "ask", ScopeJSON: "  ", ToolsConfigJSON: " "},
	)
	if custom.AccessMode != "ask" {
		t.Fatalf("custom access = %q, want ask", custom.AccessMode)
	}
	if custom.Agent != "discuss" {
		t.Fatalf("custom agent = %q, want discuss", custom.Agent)
	}
	if custom.ScopeJSON != "{}" || custom.ToolsConfigJSON != "{}" {
		t.Fatalf("blank overlay json = %q/%q", custom.ScopeJSON, custom.ToolsConfigJSON)
	}

	// interactionMode=default overrides an architect fallback back to general.
	override := MapThreadToSession(
		ThreadShell{ID: "t-4", RuntimeMode: "approval-required", InteractionMode: "default"},
		&ThreadMeta{Agent: "architect"},
	)
	if override.AccessMode != "ask" || override.Agent != "general" {
		t.Fatalf("override session = %+v", override)
	}
}

func TestMapTurnItemToPatchEvents(t *testing.T) {
	tsAt := "2026-01-02T03:04:05.000Z"
	wantTS := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixMilli()

	type checkFn func(t *testing.T, evs []canvasapi.PatchEvent)
	cases := []struct {
		name  string
		item  ProjectionTurnItem
		check checkFn
	}{
		{
			name: "assistant_message",
			item: ProjectionTurnItem{
				ID: "i1", Type: "assistant_message", Text: "Hello", Status: "completed", UpdatedAt: tsAt,
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "text" || ev.Reply != "Hello" || ev.Status != "completed" || ev.TS != wantTS {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "assistant_message_streaming",
			item: ProjectionTurnItem{
				ID: "i1", Type: "assistant_message", Text: "partial", Streaming: mapTestBoolPtr(true),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Status != "running" || evs[0].Reply != "partial" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "reasoning",
			item: ProjectionTurnItem{
				ID: "i2", Type: "reasoning", Text: "thinking hard", Status: "completed", UpdatedAt: tsAt,
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "thinking" || ev.Detail != "thinking hard" || ev.Status != "completed" || ev.TS != wantTS {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "proposed_plan",
			item: ProjectionTurnItem{
				ID: "i3", Type: "proposed_plan", PlanID: "plan-1", Markdown: "# Plan\n- step", Status: "completed",
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "text" || ev.Reply != "# Plan\n- step" || ev.Title != "Proposed plan" ||
					ev.Tool != "proposed_plan" || ev.TaskID != "plan-1" || ev.Detail != "plan-1" {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "todo_list",
			item: ProjectionTurnItem{
				ID: "i4", Type: "todo_list", PlanID: "plan-2", Explanation: "why",
				Steps: []PlanStep{
					{ID: "s1", Text: "Do thing", Status: "running"},
					{ID: "s2", Text: "Done thing", Status: "completed"},
					{ID: "s3", Text: "Later", Status: "pending"},
				},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "todos" || ev.Title != "Todo list" || ev.Detail != "why" || ev.TaskID != "plan-2" {
					t.Fatalf("event = %+v", ev)
				}
				if len(ev.Todos) != 3 {
					t.Fatalf("todos = %+v", ev.Todos)
				}
				if ev.Todos[0].ID != "s1" || ev.Todos[0].Content != "Do thing" || ev.Todos[0].Status != "in_progress" {
					t.Fatalf("todo[0] = %+v", ev.Todos[0])
				}
				if ev.Todos[1].Status != "completed" || ev.Todos[2].Status != "pending" {
					t.Fatalf("todos statuses = %+v", ev.Todos)
				}
			},
		},
		{
			name: "user_input_request",
			item: ProjectionTurnItem{
				ID: "i5", Type: "user_input_request", ThreadID: "t-1", RequestID: "req-1",
				Questions: []UserInputQuestion{{
					ID: "q1", Header: "Mode", Question: "Pick a mode?",
					Options: []UserInputOption{
						{Label: "Fast", Description: "desc fast", Value: "fast"},
						{Label: "Safe"},
					},
					MultiSelect:       mapTestBoolPtr(false),
					AllowCustomAnswer: mapTestBoolPtr(true),
					InitialAnswer:     "fast",
				}},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "question" || ev.Status != "pending" || ev.Title != "Mode" ||
					ev.TaskID != "req-1" || ev.Tool != "question" {
					t.Fatalf("event = %+v", ev)
				}
				if ev.Question == nil {
					t.Fatal("question missing")
				}
				q := ev.Question
				if q.ID != "req-1" || q.SessionID != "t-1" || q.Title != "Mode" || len(q.Fields) != 1 {
					t.Fatalf("question = %+v", q)
				}
				f := q.Fields[0]
				if f.Key != "q1" || f.Title != "Mode" || f.Description != "Pick a mode?" || f.Type != "select" ||
					!f.Required || !f.Custom {
					t.Fatalf("field = %+v", f)
				}
				if len(f.Options) != 2 {
					t.Fatalf("options = %+v", f.Options)
				}
				if f.Options[0].Value != "fast" || f.Options[0].Label != "Fast" || f.Options[0].Description != "desc fast" {
					t.Fatalf("option[0] = %+v", f.Options[0])
				}
				if f.Options[1].Value != "Safe" || f.Options[1].Label != "Safe" {
					t.Fatalf("option[1] = %+v", f.Options[1])
				}
				if f.Default != "fast" {
					t.Fatalf("default = %#v", f.Default)
				}
			},
		},
		{
			name: "user_input_request_multiselect_no_options",
			item: ProjectionTurnItem{
				Type: "user_input_request", RequestID: "req-2",
				Questions: []UserInputQuestion{{
					ID: "q2", Question: "Free text?",
					Options:     []UserInputOption{{Label: "One"}},
					MultiSelect: mapTestBoolPtr(true),
				}},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Question == nil || len(evs[0].Question.Fields) != 1 {
					t.Fatalf("events = %+v", evs)
				}
				if got := evs[0].Question.Fields[0].Type; got != "multiselect" {
					t.Fatalf("field type = %q, want multiselect", got)
				}
			},
		},
		{
			name: "approval_request",
			item: ProjectionTurnItem{
				ID: "i6", Type: "approval_request", ThreadID: "t-1", RequestID: "req-3",
				RequestKind: "command", Prompt: "Run ls?", Reason: "needs shell",
				Options: []ApprovalOption{
					{Decision: "accept", Label: "Allow once"},
					{Decision: "acceptForSession", Label: "Allow for session"},
					{Decision: "acceptAlways", Label: "Always allow"},
				},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "permission" || ev.Status != "pending" || ev.Title != "Approval required" ||
					ev.Detail != "Run ls?" || ev.TaskID != "req-3" || ev.Tool != "permission" {
					t.Fatalf("event = %+v", ev)
				}
				if ev.Permission == nil {
					t.Fatal("permission missing")
				}
				p := ev.Permission
				if p.ID != "req-3" || p.SessionID != "t-1" || p.Action != "command" || p.Message != "Run ls?" {
					t.Fatalf("permission = %+v", p)
				}
				if !reflect.DeepEqual(p.Save, []string{"Allow for session", "Always allow"}) {
					t.Fatalf("permission save = %v", p.Save)
				}
			},
		},
		{
			name: "command_execution_completed",
			item: ProjectionTurnItem{
				ID: "i7", Type: "command_execution", Status: "completed", Description: "List files",
				Input:    json.RawMessage(`"ls -la"`),
				Output:   json.RawMessage(`"file1\nfile2"`),
				ExitCode: mapTestIntPtr(0),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_end" || ev.Status != "completed" || ev.Tool != "bash" || ev.ToolKind != "execute" ||
					ev.Title != "List files" || ev.Detail != "List files" || ev.TaskID != "i7" {
					t.Fatalf("event = %+v", ev)
				}
				if ev.Exec == nil {
					t.Fatal("exec missing")
				}
				if ev.Exec.Command != "ls -la" || ev.Exec.Output != "file1\nfile2" ||
					ev.Exec.ExitCode == nil || *ev.Exec.ExitCode != 0 || ev.Exec.Running {
					t.Fatalf("exec = %+v", ev.Exec)
				}
			},
		},
		{
			name: "command_execution_running",
			item: ProjectionTurnItem{
				ID: "i8", Type: "command_execution", Status: "running",
				Input: json.RawMessage(`"sleep 10"`),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_start" || ev.Status != "running" || ev.Title != "sleep 10" || ev.Detail != "sleep 10" {
					t.Fatalf("event = %+v", ev)
				}
				if ev.Exec == nil || ev.Exec.Command != "sleep 10" || !ev.Exec.Running {
					t.Fatalf("exec = %+v", ev.Exec)
				}
			},
		},
		{
			name: "command_execution_failed_output",
			item: ProjectionTurnItem{
				ID: "i9", Type: "command_execution", Status: "completed", OutputIndicatesFailure: true,
				Input: json.RawMessage(`"false"`), ExitCode: mapTestIntPtr(2),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Kind != "tool_end" || evs[0].Status != "failed" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "file_change",
			item: ProjectionTurnItem{
				ID: "i10", Type: "file_change", Status: "completed", FileName: "a.go", Operation: "edit",
				DiffStr: "diff --git", OldStr: "old", NewStr: "new",
				Additions: mapTestIntPtr(3), Deletions: mapTestIntPtr(1),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_end" || ev.Status != "completed" || ev.Tool != "edit" || ev.ToolKind != "edit" ||
					ev.Title != "Edit a.go" || ev.Detail != "diff --git" || ev.TaskID != "i10" {
					t.Fatalf("event = %+v", ev)
				}
				if ev.Edit == nil {
					t.Fatal("edit missing")
				}
				e := ev.Edit
				if e.Path != "a.go" || e.Operation != "edit" || e.Diff != "diff --git" ||
					e.OldText != "old" || e.NewText != "new" || e.Adds != 3 || e.Dels != 1 {
					t.Fatalf("edit = %+v", e)
				}
				if len(ev.Locations) != 1 || ev.Locations[0].Path != "a.go" {
					t.Fatalf("locations = %+v", ev.Locations)
				}
			},
		},
		{
			name: "file_change_delete_running",
			item: ProjectionTurnItem{
				ID: "i11", Type: "file_change", Status: "running", FileName: "b.go", Operation: "delete",
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Kind != "tool_start" || evs[0].ToolKind != "delete" ||
					evs[0].Title != "Delete b.go" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "file_search",
			item: ProjectionTurnItem{
				ID: "i12", Type: "file_search", Status: "completed", Pattern: "TODO",
				Results: json.RawMessage(`[{"fileName":"a.go"}]`),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_end" || ev.Status != "completed" || ev.Tool != "search" ||
					ev.ToolKind != "search" || ev.Title != "Search: TODO" || ev.Detail != "TODO" {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "web_search",
			item: ProjectionTurnItem{
				ID: "i13", Type: "web_search", Status: "completed", Patterns: []string{"golang", "windows"},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_end" || ev.Status != "completed" || ev.Tool != "web_search" ||
					ev.ToolKind != "fetch" || ev.Title != "Web search: golang, windows" ||
					ev.Detail != "golang, windows" {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "dynamic_tool_completed",
			item: ProjectionTurnItem{
				ID: "i14", Type: "dynamic_tool", Status: "completed", ToolName: "mcp__x__y",
				Input:  json.RawMessage(`{"a":1}`),
				Output: json.RawMessage(`{"ok":true}`),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "tool_end" || ev.Status != "completed" || ev.Tool != "mcp__x__y" ||
					ev.ToolKind != "other" || ev.Title != "mcp__x__y" || ev.Detail != `{"ok":true}` {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "dynamic_tool_running",
			item: ProjectionTurnItem{
				ID: "i15", Type: "dynamic_tool", ToolName: "tool-x", Input: json.RawMessage(`{"a":1}`),
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Kind != "tool_start" || evs[0].Status != "running" ||
					evs[0].Title != "tool-x" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "error",
			item: ProjectionTurnItem{
				ID: "i16", Type: "error",
				Failure: &ProviderFailure{Class: "provider_error", Message: "boom"},
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "error" || ev.Status != "error" || ev.Title != "provider_error" || ev.Detail != "boom" {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "compaction",
			item: ProjectionTurnItem{
				ID: "i17", Type: "compaction", Status: "completed", Summary: "summarized",
				BeforeTokenCount: 100, AfterTokenCount: 20,
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "compaction" || ev.Status != "completed" || ev.Title != "Context compacted" ||
					ev.Detail != "summarized" || ev.PreCompactTokens != 100 || ev.PostCompactTokens != 20 {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "compaction_without_summary",
			item: ProjectionTurnItem{
				ID: "i18", Type: "compaction", BeforeTokenCount: 100, AfterTokenCount: 20,
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Detail != "100 -> 20 tokens" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "subagent_running",
			item: ProjectionTurnItem{
				ID: "i19", Type: "subagent", SubagentID: "sub-1", Driver: "claudeAgent",
				Prompt: "do the thing", Progress: "working", Status: "running",
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 {
					t.Fatalf("len = %d", len(evs))
				}
				ev := evs[0]
				if ev.Kind != "activity" || ev.Status != "running" || ev.Title != "Subagent" ||
					ev.Detail != "working" || ev.TaskID != "sub-1" || ev.Tool != "subagent" {
					t.Fatalf("event = %+v", ev)
				}
			},
		},
		{
			name: "subagent_completed",
			item: ProjectionTurnItem{
				ID: "i20", Type: "subagent", SubagentID: "sub-2", Prompt: "do it",
				Result: "finished", Status: "completed", CompletedAt: tsAt,
			},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Status != "completed" || evs[0].Detail != "finished" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "system_notice",
			item: ProjectionTurnItem{ID: "i21", Type: "system_notice", Message: "heads up", Level: "warning"},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 1 || evs[0].Kind != "activity" || evs[0].Status != "info" ||
					evs[0].Title != "warning" || evs[0].Detail != "heads up" {
					t.Fatalf("events = %+v", evs)
				}
			},
		},
		{
			name: "user_message_ignored",
			item: ProjectionTurnItem{ID: "i22", Type: "user_message", Text: "hi"},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 0 {
					t.Fatalf("user_message should map to no stream events, got %+v", evs)
				}
			},
		},
		{
			name: "unknown_ignored",
			item: ProjectionTurnItem{ID: "i23", Type: "mystery"},
			check: func(t *testing.T, evs []canvasapi.PatchEvent) {
				if len(evs) != 0 {
					t.Fatalf("unknown item should map to no events, got %+v", evs)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evs := MapTurnItemToPatchEvents(tc.item)
			for i, ev := range evs {
				if err := ev.Validate(); err != nil {
					t.Fatalf("event[%d] invalid: %v (%+v)", i, err, ev)
				}
			}
			tc.check(t, evs)
		})
	}
}

func TestMapProjectionToHistory(t *testing.T) {
	t1 := "2026-01-01T00:00:01Z"
	t2 := "2026-01-01T00:00:02Z"
	t3 := "2026-01-01T00:00:03Z"
	proj := ThreadProjection{
		Thread: ThreadShell{ID: "t-1"},
		TurnItems: []ProjectionTurnItem{
			{ID: "i1", MessageID: "m1", Type: "user_message", Text: "Hi", StartedAt: t1},
			{ID: "i2", Type: "assistant_message", Text: "Hello", StartedAt: t2},
			{ID: "i3", Type: "reasoning", Text: "thinking...", StartedAt: t3},
			{
				ID: "i4", Type: "command_execution", Status: "completed", StartedAt: t3,
				Input: json.RawMessage(`"ls"`), Output: json.RawMessage(`"ok"`),
			},
			{ID: "i5", Type: "proposed_plan", PlanID: "p1", Markdown: "# Plan", StartedAt: t3},
			{ID: "i6", Type: "mystery", StartedAt: t3},
		},
	}
	msgs := MapProjectionToHistory(proj, -1)
	if len(msgs) != 5 {
		t.Fatalf("len = %d, want 5: %+v", len(msgs), msgs)
	}
	if msgs[0].ID != "i1" || msgs[0].SessionID != "t-1" || msgs[0].Role != "user" ||
		msgs[0].Body != "Hi" || msgs[0].CreatedAt != t1 || msgs[0].ActivityJSON != nil {
		t.Fatalf("msg[0] = %+v", msgs[0])
	}
	if msgs[1].Role != "assistant" || msgs[1].Body != "Hello" || msgs[1].ActivityJSON != nil {
		t.Fatalf("msg[1] = %+v", msgs[1])
	}
	if msgs[2].Role != "assistant" || msgs[2].Body != "" || msgs[2].ActivityJSON == nil {
		t.Fatalf("msg[2] = %+v", msgs[2])
	}
	var thinkingEvents []canvasapi.PatchEvent
	if err := json.Unmarshal([]byte(*msgs[2].ActivityJSON), &thinkingEvents); err != nil {
		t.Fatalf("decode thinking activity: %v", err)
	}
	if len(thinkingEvents) != 1 || thinkingEvents[0].Kind != "thinking" ||
		thinkingEvents[0].Detail != "thinking..." {
		t.Fatalf("thinking events = %+v", thinkingEvents)
	}
	if msgs[3].Role != "assistant" || msgs[3].ActivityJSON == nil {
		t.Fatalf("msg[3] = %+v", msgs[3])
	}
	var commandEvents []canvasapi.PatchEvent
	if err := json.Unmarshal([]byte(*msgs[3].ActivityJSON), &commandEvents); err != nil {
		t.Fatalf("decode command activity: %v", err)
	}
	if len(commandEvents) != 1 || commandEvents[0].Kind != "tool_end" || commandEvents[0].Exec == nil ||
		commandEvents[0].Exec.Command != "ls" {
		t.Fatalf("command events = %+v", commandEvents)
	}
	if msgs[4].Role != "assistant" || msgs[4].Body != "# Plan" || msgs[4].ActivityJSON != nil {
		t.Fatalf("msg[4] = %+v", msgs[4])
	}

	limited := MapProjectionToHistory(proj, 2)
	if len(limited) != 2 || limited[0].ID != "i4" || limited[1].ID != "i5" {
		t.Fatalf("limited = %+v", limited)
	}
	if none := MapProjectionToHistory(proj, 0); len(none) != 0 {
		t.Fatalf("limit 0 = %+v", none)
	}

	// Fallback to visibleTurnItems when turnItems is empty.
	visibleProj := ThreadProjection{
		Thread: ThreadShell{ID: "t-2"},
		VisibleTurnItems: []ProjectedTurnItem{
			{Position: 0, Item: ProjectionTurnItem{ID: "v1", Type: "user_message", Text: "visible Q"}},
			{Position: 1, Item: ProjectionTurnItem{ID: "v2", Type: "assistant_message", Text: "visible A"}},
		},
	}
	visibleMsgs := MapProjectionToHistory(visibleProj, -1)
	if len(visibleMsgs) != 2 || visibleMsgs[0].Body != "visible Q" || visibleMsgs[1].Body != "visible A" {
		t.Fatalf("visible fallback = %+v", visibleMsgs)
	}

	// Fallback to conversation messages when no turn items exist.
	messageProj := ThreadProjection{
		Thread: ThreadShell{ID: "t-3"},
		Messages: []ConversationMessage{
			{ID: "m1", Role: "user", Text: "Hello", CreatedAt: t1},
			{ID: "m2", Role: "assistant", Text: "World", UpdatedAt: t2},
			{ID: "m3", Role: "weird", Text: "other"},
		},
	}
	messageMsgs := MapProjectionToHistory(messageProj, -1)
	if len(messageMsgs) != 3 || messageMsgs[0].Role != "user" || messageMsgs[1].Role != "assistant" ||
		messageMsgs[2].Role != "assistant" || messageMsgs[0].CreatedAt != t1 ||
		messageMsgs[1].CreatedAt != t2 || messageMsgs[1].SessionID != "t-3" {
		t.Fatalf("message fallback = %+v", messageMsgs)
	}

	empty := MapProjectionToHistory(ThreadProjection{}, -1)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty projection = %#v", empty)
	}
}

func TestMapRawValueHelpers(t *testing.T) {
	if mapRawString(nil) != "" || mapRawString(json.RawMessage("null")) != "" {
		t.Fatal("empty raw values should map to empty string")
	}
	if got := mapRawString(json.RawMessage(`"quoted"`)); got != "quoted" {
		t.Fatalf("quoted raw = %q", got)
	}
	if got := mapRawString(json.RawMessage(`{"a":1}`)); got != `{"a":1}` {
		t.Fatalf("object raw = %q", got)
	}
	if got := mapTruncateRunes(strings.Repeat("x", 10), 4); got != "xxxx…" {
		t.Fatalf("truncate = %q", got)
	}
}

func TestEffectiveArchivedAtAndMapThreadToSessionArchived(t *testing.T) {
	cases := []struct {
		name string
		in   ThreadShell
		want string
	}{
		{
			name: "archived only",
			in: ThreadShell{
				ID: "t-a", ArchivedAt: " 2026-03-01T00:00:00Z ",
				UpdatedAt: "2026-03-02T00:00:00Z",
			},
			want: "2026-03-01T00:00:00Z",
		},
		{
			name: "settled only maps to archived",
			in:   ThreadShell{ID: "t-b", SettledAt: "2026-03-02T00:00:00Z"},
			want: "2026-03-02T00:00:00Z",
		},
		{
			name: "settledOverride settled without timestamp",
			in: ThreadShell{
				ID: "t-c", SettledOverride: "settled",
				UpdatedAt: "2026-03-03T00:00:00Z",
			},
			want: "2026-03-03T00:00:00Z",
		},
		{
			name: "settledOverride settled falls back to createdAt",
			in: ThreadShell{
				ID: "t-d", SettledOverride: " SETTLED ", CreatedAt: "2026-03-04T00:00:00Z",
			},
			want: "2026-03-04T00:00:00Z",
		},
		{
			name: "settledOverride active overrides settledAt",
			in: ThreadShell{
				ID: "t-e", SettledOverride: "active", SettledAt: "2026-03-05T00:00:00Z",
				UpdatedAt: "2026-03-06T00:00:00Z",
			},
			want: "",
		},
		{
			name: "settledOverride active still honors explicit archivedAt",
			in: ThreadShell{
				ID: "t-f", ArchivedAt: "2026-03-07T00:00:00Z",
				SettledOverride: "active", SettledAt: "2026-03-05T00:00:00Z",
			},
			want: "2026-03-07T00:00:00Z",
		},
		{
			name: "active thread",
			in: ThreadShell{
				ID: "t-g", UpdatedAt: "2026-03-08T00:00:00Z", UnsettledAt: "2026-03-07T00:00:00Z",
			},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectiveArchivedAt(tc.in); got != tc.want {
				t.Fatalf("EffectiveArchivedAt = %q, want %q", got, tc.want)
			}
			sess := MapThreadToSession(tc.in, nil)
			if sess.ArchivedAt != tc.want {
				t.Fatalf("MapThreadToSession.ArchivedAt = %q, want %q", sess.ArchivedAt, tc.want)
			}
		})
	}
}

func TestParseThreadLineageAndMapThreadToSession(t *testing.T) {
	cases := []struct {
		name         string
		shell        ThreadShell
		wantParent   string
		wantRel      string
		wantSubagent bool
		wantKind     string
	}{
		{
			name: "subagent via lineage",
			shell: ThreadShell{
				ID: "child-1",
				Lineage: json.RawMessage(`{"parentThreadId":"parent-1","relationshipToParent":"subagent",` +
					`"rootThreadId":"parent-1"}`),
			},
			wantParent: "parent-1", wantRel: "subagent", wantSubagent: true, wantKind: "subagent",
		},
		{
			name: "subagent via delegatedFrom",
			shell: ThreadShell{
				ID:      "child-2",
				Lineage: json.RawMessage(`{"parentThreadId":"","rootThreadId":"child-2"}`),
				DelegatedFrom: json.RawMessage(`{"environmentId":"env-1","threadId":"parent-2",` +
					`"title":"Parent task"}`),
			},
			wantParent: "parent-2", wantRel: "subagent", wantSubagent: true, wantKind: "subagent",
		},
		{
			name: "delegatedFrom fills parent when lineage has none",
			shell: ThreadShell{
				ID:            "child-3",
				Lineage:       json.RawMessage(`{"parentThreadId":"parent-3","relationshipToParent":"fork"}`),
				DelegatedFrom: json.RawMessage(`{"threadId":"parent-3","title":"T"}`),
			},
			wantParent: "parent-3", wantRel: "fork", wantSubagent: true, wantKind: "subagent",
		},
		{
			name: "fork via lineage",
			shell: ThreadShell{
				ID:      "fork-1",
				Lineage: json.RawMessage(`{"parentThreadId":"parent-4","relationshipToParent":"fork","rootThreadId":"parent-4"}`),
			},
			wantParent: "parent-4", wantRel: "fork", wantSubagent: false, wantKind: "fork",
		},
		{
			name: "self-parent guard clears parent but stays subagent",
			shell: ThreadShell{
				ID:      " self-1 ",
				Lineage: json.RawMessage(`{"parentThreadId":"self-1","relationshipToParent":"subagent"}`),
			},
			wantParent: "", wantRel: "subagent", wantSubagent: true, wantKind: "subagent",
		},
		{
			name: "root thread",
			shell: ThreadShell{
				ID:      "root-1",
				Lineage: json.RawMessage(`{"parentThreadId":null,"rootThreadId":"root-1","sideChat":false}`),
			},
			wantParent: "", wantRel: "", wantSubagent: false, wantKind: "",
		},
		{
			name: "malformed json tolerated",
			shell: ThreadShell{
				ID:            "broken-1",
				Lineage:       json.RawMessage(`{not json`),
				DelegatedFrom: json.RawMessage(`not json`),
			},
			wantParent: "", wantRel: "", wantSubagent: false, wantKind: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parent, rel, isSub := ParseThreadLineage(tc.shell)
			if parent != tc.wantParent || rel != tc.wantRel || isSub != tc.wantSubagent {
				t.Fatalf("ParseThreadLineage = (%q,%q,%v), want (%q,%q,%v)",
					parent, rel, isSub, tc.wantParent, tc.wantRel, tc.wantSubagent)
			}
			sess := MapThreadToSession(tc.shell, nil)
			if sess.ParentSessionID != tc.wantParent {
				t.Fatalf("ParentSessionID = %q, want %q", sess.ParentSessionID, tc.wantParent)
			}
			if sess.ThreadKind != tc.wantKind {
				t.Fatalf("ThreadKind = %q, want %q", sess.ThreadKind, tc.wantKind)
			}
		})
	}

	// Pending runtime request surfaces as build_status=needs_input.
	pending := MapThreadToSession(ThreadShell{
		ID:                    "t-pending",
		PendingRuntimeRequest: &PendingRuntimeRequestSummary{ID: "req-1", Kind: "approval", Blocking: mapTestBoolPtr(true)},
	}, nil)
	if pending.BuildStatus != "needs_input" {
		t.Fatalf("pending BuildStatus = %q, want needs_input", pending.BuildStatus)
	}
	if active := MapThreadToSession(ThreadShell{ID: "t-active"}, nil); active.BuildStatus != "" {
		t.Fatalf("active BuildStatus = %q, want empty", active.BuildStatus)
	}
}
