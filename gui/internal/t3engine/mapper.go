package t3engine

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// MapProvidersToDiscovery maps t3code ServerProvider health cards to Fabrik's
// ACPDiscovery cards. The first enabled+installed provider is flagged as the
// default provider.
func MapProvidersToDiscovery(providers []ServerProvider) []canvasapi.ACPDiscovery {
	out := make([]canvasapi.ACPDiscovery, 0, len(providers))
	defaultAssigned := false
	for _, p := range providers {
		providerKey := NormalizeToFabrikProvider(mapFirstNonEmpty(p.InstanceID, p.Driver))
		models := MapProviderModels(p)
		thinkingEnabled, thinkingLevel := mapProviderThinking(p)
		modelsCount := 0
		if p.Enabled {
			modelsCount = len(models)
		}
		d := canvasapi.ACPDiscovery{
			Provider:         providerKey,
			Binary:           mapBinaryForProvider(providerKey, p.Driver),
			Enabled:          p.Enabled,
			Installed:        p.Installed,
			Version:          mapFirstNonEmpty(p.Version, p.InstalledVersion),
			ModelAccess:      "all",
			DefaultModel:     mapDefaultModelForProvider(p),
			ThinkingEnabled:  thinkingEnabled,
			ThinkingLevel:    thinkingLevel,
			AvailableModels:  models,
			TotalModelsCount: len(models),
			ModelsCount:      modelsCount,
			Fallback:         !p.Installed,
			Error:            mapProviderErrorMessage(p),
		}
		if !defaultAssigned && p.Enabled && p.Installed {
			d.IsDefault = true
			defaultAssigned = true
		}
		d = mapApplyJSONFields(d, map[string]any{
			"capabilities": mapDiscoveryCapabilities(p),
		})
		out = append(out, d)
	}
	return out
}

func mapBinaryForProvider(providerKey, driver string) string {
	key := strings.ToLower(mapFirstNonEmpty(providerKey, driver))
	switch key {
	case "claude":
		return "claude"
	case "opencode":
		return "opencode"
	case "cursor":
		return "cursor-agent"
	case "antigravity":
		return "agy"
	case "codex":
		return "codex"
	case "pi":
		return "pi"
	case "grok":
		return "grok"
	case "acp":
		return ""
	default:
		return providerKey
	}
}

func mapProviderErrorMessage(p ServerProvider) string {
	switch strings.ToLower(strings.TrimSpace(p.Status)) {
	case "error", "warning":
		return mapFirstNonEmpty(p.Message, p.UnavailableReason)
	case "disabled":
		return strings.TrimSpace(p.Message)
	}
	if !p.Installed {
		return strings.TrimSpace(p.UnavailableReason)
	}
	return ""
}

func mapDefaultModelForProvider(p ServerProvider) string {
	for _, m := range p.Models {
		if m.IsDefault != nil && *m.IsDefault {
			if slug := strings.TrimSpace(m.Slug); slug != "" {
				return slug
			}
		}
	}
	return ""
}

// MapProviderModels maps a provider's model list to Fabrik ModelInfo entries,
// extracting reasoning/effort options from capabilities.optionDescriptors.
func MapProviderModels(p ServerProvider) []canvasapi.ModelInfo {
	out := make([]canvasapi.ModelInfo, 0, len(p.Models))
	for _, m := range p.Models {
		slug := strings.TrimSpace(m.Slug)
		if slug == "" {
			continue
		}
		label := mapFirstNonEmpty(m.Name, m.ShortName, slug)
		info := canvasapi.ModelInfo{ID: slug, Label: label}
		mapApplyReasoningOptions(&info, m)
		out = append(out, info)
	}
	return out
}

func mapReasoningDescriptorForModel(m ServerProviderModel) *ModelOptionDescriptor {
	if m.Capabilities == nil || len(m.Capabilities.OptionDescriptors) == 0 {
		return nil
	}
	for i := range m.Capabilities.OptionDescriptors {
		desc := &m.Capabilities.OptionDescriptors[i]
		role := strings.ToLower(strings.TrimSpace(desc.Role))
		id := strings.ToLower(strings.TrimSpace(desc.ID))
		label := strings.ToLower(strings.TrimSpace(desc.Label))
		if role == "reasoning" {
			return desc
		}
		switch id {
		case "reasoning", "reasoning_effort", "reasoning-effort", "reasoning_effort_level",
			"effort", "thought_level", "thoughtlevel", "thinking", "thinking_level":
			return desc
		}
		if strings.Contains(id, "reason") || strings.Contains(id, "effort") ||
			strings.Contains(id, "thought") || strings.Contains(id, "thinking") ||
			strings.Contains(label, "reason") || strings.Contains(label, "effort") ||
			strings.Contains(label, "thinking") {
			return desc
		}
	}
	return nil
}

func mapDescriptorDefaultChoice(desc *ModelOptionDescriptor) string {
	if desc == nil {
		return ""
	}
	for _, opt := range desc.Options {
		if opt.IsDefault {
			if id := strings.TrimSpace(opt.ID); id != "" {
				return id
			}
		}
	}
	return ""
}

func mapApplyReasoningOptions(info *canvasapi.ModelInfo, m ServerProviderModel) {
	desc := mapReasoningDescriptorForModel(m)
	if desc == nil {
		return
	}
	if strings.EqualFold(strings.TrimSpace(desc.Type), "boolean") {
		info.ReasoningMode = "effort"
		info.ReasoningLevels = []string{"off", "on"}
		if v, ok := desc.CurrentValue.(bool); ok {
			if v {
				info.Reasoning = "on"
			} else {
				info.Reasoning = "off"
			}
		}
		return
	}
	levels := make([]string, 0, len(desc.Options))
	for _, opt := range desc.Options {
		if id := strings.TrimSpace(opt.ID); id != "" {
			levels = append(levels, id)
		}
	}
	info.ReasoningMode = "effort"
	if len(levels) > 0 {
		info.ReasoningLevels = levels
	}
	if cur, ok := desc.CurrentValue.(string); ok && strings.TrimSpace(cur) != "" {
		info.Reasoning = strings.TrimSpace(cur)
	}
	if info.Reasoning == "" {
		info.Reasoning = mapDescriptorDefaultChoice(desc)
	}
}

func mapProviderThinking(p ServerProvider) (enabled bool, level string) {
	for _, m := range p.Models {
		desc := mapReasoningDescriptorForModel(m)
		if desc == nil {
			continue
		}
		enabled = true
		if level == "" {
			if cur, ok := desc.CurrentValue.(string); ok && strings.TrimSpace(cur) != "" {
				level = strings.TrimSpace(cur)
			} else if cur, ok := desc.CurrentValue.(bool); ok {
				if cur {
					level = "on"
				} else {
					level = "off"
				}
			} else {
				level = mapDescriptorDefaultChoice(desc)
			}
		}
	}
	return enabled, level
}

func mapDiscoveryCapabilities(p ServerProvider) map[string]any {
	resume := false
	if p.NativeSessions != nil {
		resume = p.NativeSessions.CanResume || p.NativeSessions.CanLoad || p.NativeSessions.CanList
	}
	return map[string]any{
		"queued_messages":        true,
		"active_steering":        true,
		"interrupt_turn":         true,
		"interactive_ask":        true,
		"interactive_questions":  true,
		"native_fork":            false,
		"compact":                true,
		"non_code_tool_boundary": true,
		"strong_terminal_status": true,
		"resume_session":         resume,
	}
}

// EffectiveArchivedAt resolves the Fabrik "Archived" timestamp for a t3
// thread shell. An explicit archivedAt wins; settledOverride="active" clears
// settlement; settledAt counts as archived (t3 settled threads map to Fabrik
// Archived); settledOverride="settled" settles even without a timestamp.
func EffectiveArchivedAt(t ThreadShell) string {
	if archived := strings.TrimSpace(t.ArchivedAt); archived != "" {
		return archived
	}
	override := strings.TrimSpace(t.SettledOverride)
	if strings.EqualFold(override, "active") {
		return ""
	}
	if settledAt := strings.TrimSpace(t.SettledAt); settledAt != "" {
		return settledAt
	}
	if strings.EqualFold(override, "settled") {
		return mapFirstNonEmpty(t.UpdatedAt, t.CreatedAt, "settled")
	}
	return ""
}

// MapThreadToSession projects a t3code thread shell plus Fabrik overlay
// metadata into a canvas ACPSession. runtimeMode maps to access mode,
// interactionMode maps to the chat agent (plan <-> architect, default <->
// general), settled threads map to Archived, lineage maps to parent/thread
// kind, and overlay-only fields (board_id, scope_json, tools_config_json)
// come from meta.
func MapThreadToSession(t ThreadShell, meta *ThreadMeta) canvasapi.ACPSession {
	sess := canvasapi.ACPSession{
		ID:             strings.TrimSpace(t.ID),
		Title:          strings.TrimSpace(t.Title),
		Provider:       NormalizeToFabrikProvider(strings.TrimSpace(t.ProviderInstanceID)),
		Model:          strings.TrimSpace(t.ModelSelection.Model),
		WorktreePath:   strings.TrimSpace(t.WorktreePath),
		WorktreeBranch: strings.TrimSpace(t.Branch),
		ArchivedAt:     EffectiveArchivedAt(t),
		CreatedAt:      strings.TrimSpace(t.CreatedAt),
	}

	parentID, rel, isSubagent := ParseThreadLineage(t)
	sess.ParentSessionID = parentID
	if isSubagent {
		sess.ThreadKind = "subagent"
	} else if strings.EqualFold(rel, "fork") {
		sess.ThreadKind = "fork"
	}
	if t.PendingRuntimeRequest != nil && sess.BuildStatus == "" {
		sess.BuildStatus = "needs_input"
	}

	metaAgent := ""
	if meta != nil {
		metaAgent = strings.TrimSpace(meta.Agent)
		sess.BoardID = strings.TrimSpace(meta.BoardID)
		sess.ScopeJSON = mapJSONOrEmpty(meta.ScopeJSON)
		sess.ToolsConfigJSON = mapJSONOrEmpty(meta.ToolsConfigJSON)
		sess.ThinkingLevel = mapFirstNonEmpty(meta.ThinkingLevel, DefaultThinkingLevel)
	} else {
		sess.ScopeJSON = DefaultRepoJSON
		sess.ToolsConfigJSON = DefaultRepoJSON
		sess.ThinkingLevel = DefaultThinkingLevel
	}

	runtimeMode := strings.TrimSpace(t.RuntimeMode)
	if runtimeMode == "" && meta != nil {
		runtimeMode = strings.TrimSpace(meta.AccessMode)
	}
	sess.AccessMode = MapAccessMode(runtimeMode)
	sess.Agent = MapAgentFromInteractionMode(strings.TrimSpace(t.InteractionMode), metaAgent)

	sess.LastTurnAt = mapFirstNonEmpty(
		t.LatestRunStartedAt,
		t.LatestRunCompletedAt,
		t.LatestRunRequestedAt,
		t.LatestUserMessageAt,
	)
	latestMessageAt := ""
	if t.LatestVisibleMessage != nil {
		latestMessageAt = strings.TrimSpace(t.LatestVisibleMessage.UpdatedAt)
	}
	sess.LastMessageAt = mapFirstNonEmpty(
		latestMessageAt,
		t.LatestUserMessageAt,
		t.UpdatedAt,
		t.CreatedAt,
	)
	return sess
}

func mapJSONOrEmpty(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultRepoJSON
	}
	return trimmed
}

// MapProjectionToHistory converts a thread projection's turn items (falling
// back to visibleTurnItems or conversation messages) into ordered Fabrik chat
// messages. limit >= 0 keeps only the most recent limit messages.
func MapProjectionToHistory(proj ThreadProjection, limit int) []canvasapi.ChatMessage {
	sessionID := strings.TrimSpace(proj.Thread.ID)

	items := proj.TurnItems
	if len(items) == 0 && len(proj.VisibleTurnItems) > 0 {
		items = make([]ProjectionTurnItem, 0, len(proj.VisibleTurnItems))
		for _, visible := range proj.VisibleTurnItems {
			items = append(items, visible.Item)
		}
	}

	out := make([]canvasapi.ChatMessage, 0, len(items))
	if len(items) > 0 {
		for idx, item := range items {
			if msg, ok := mapTurnItemToChatMessage(sessionID, idx, item); ok {
				out = append(out, msg)
			}
		}
	}
	if len(out) == 0 && len(proj.Messages) > 0 {
		for _, m := range proj.Messages {
			role := strings.ToLower(strings.TrimSpace(m.Role))
			if role != "user" && role != "assistant" && role != "system" {
				role = "assistant"
			}
			out = append(out, canvasapi.ChatMessage{
				ID:        strings.TrimSpace(m.ID),
				SessionID: sessionID,
				Role:      role,
				Body:      m.Text,
				CreatedAt: mapFirstNonEmpty(m.CreatedAt, m.UpdatedAt),
			})
		}
	}
	if limit >= 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func mapTurnItemToChatMessage(sessionID string, idx int, item ProjectionTurnItem) (canvasapi.ChatMessage, bool) {
	id := mapFirstNonEmpty(item.ID, item.MessageID)
	if id == "" {
		id = fmt.Sprintf("%s-item-%d", sessionID, idx)
	}
	createdAt := mapFirstNonEmpty(item.StartedAt, item.UpdatedAt, item.CompletedAt)
	typ := strings.ToLower(strings.TrimSpace(item.Type))
	switch typ {
	case "user_message":
		return canvasapi.ChatMessage{
			ID: id, SessionID: sessionID, Role: "user", Body: item.Text, CreatedAt: createdAt,
		}, true
	case "assistant_message":
		return canvasapi.ChatMessage{
			ID: id, SessionID: sessionID, Role: "assistant", Body: item.Text, CreatedAt: createdAt,
		}, true
	case "proposed_plan":
		return canvasapi.ChatMessage{
			ID: id, SessionID: sessionID, Role: "assistant", Body: item.Markdown, CreatedAt: createdAt,
		}, true
	}
	events := MapTurnItemToPatchEvents(item)
	if len(events) == 0 {
		return canvasapi.ChatMessage{}, false
	}
	raw, err := json.Marshal(events)
	if err != nil {
		return canvasapi.ChatMessage{}, false
	}
	activity := string(raw)
	return canvasapi.ChatMessage{
		ID:           id,
		SessionID:    sessionID,
		Role:         "assistant",
		ActivityJSON: &activity,
		CreatedAt:    createdAt,
	}, true
}

func mapFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func mapTruncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…"
}

// MapRuntimeMode maps a Fabrik access mode (or t3 runtime mode) to t3code's
// RuntimeMode.
func MapRuntimeMode(accessMode string) string {
	switch strings.ToLower(strings.TrimSpace(accessMode)) {
	case "", "full", "full-access", "full_access":
		return RuntimeModeFullAccess
	case "auto":
		return RuntimeModeAuto
	case "auto-accept", "auto-accept-edits", "auto_accept_edits":
		return RuntimeModeAutoAcceptEdits
	case "ask", "approval-required", "approval_required":
		return RuntimeModeApprovalRequired
	case "read-only", "readonly":
		return RuntimeModeApprovalRequired
	default:
		return RuntimeModeFullAccess
	}
}

// MapAccessMode maps a t3code RuntimeMode (or Fabrik access mode) to Fabrik's
// canvas access mode.
func MapAccessMode(runtimeMode string) string {
	switch strings.ToLower(strings.TrimSpace(runtimeMode)) {
	case "", "full", "full-access", "full_access":
		return "full"
	case "auto", "auto-accept-edits", "auto_accept_edits", "auto-accept":
		return "auto"
	case "ask", "approval-required", "approval_required":
		return "ask"
	case "read-only", "readonly":
		return "read-only"
	default:
		return "full"
	}
}

// MapInteractionMode maps a Fabrik agent name to t3code's
// ProviderInteractionMode: architect/plan -> plan; everything else -> default.
func MapInteractionMode(agent string) string {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "architect", "plan":
		return InteractionModePlan
	default:
		return InteractionModeDefault
	}
}

// MapAgentFromInteractionMode maps t3code's ProviderInteractionMode to a
// Fabrik chat agent: plan -> architect, default -> fallback when it names a
// non-plan agent, otherwise general.
func MapAgentFromInteractionMode(interactionMode, fallback string) string {
	mode := strings.ToLower(strings.TrimSpace(interactionMode))
	fb := strings.ToLower(strings.TrimSpace(fallback))
	switch mode {
	case InteractionModePlan:
		return DefaultArchitectAgent
	case InteractionModeDefault:
		if fb == "" || fb == DefaultArchitectAgent || fb == InteractionModePlan {
			return DefaultAgent
		}
		return fb
	default:
		if fb == "" {
			return DefaultAgent
		}
		return fb
	}
}

// mapApplyJSONFields merges JSON fields into an existing struct value through
// its json tags. It exists so this package can populate canvasapi structs with
// nested canvasacp-typed fields without importing cli/internal/canvasacp.
func mapApplyJSONFields[T any](value T, fields map[string]any) T {
	raw, err := json.Marshal(fields)
	if err != nil {
		return value
	}
	updated := value
	if err := json.Unmarshal(raw, &updated); err != nil {
		return value
	}
	return updated
}
