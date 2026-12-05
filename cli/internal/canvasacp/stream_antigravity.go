package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

type antigravityToolInfo struct {
	Name       string          `json:"name"`
	Error      string          `json:"error"`
	Parameters json.RawMessage `json:"parameters"`
	Output     json.RawMessage `json:"output"`
}

type antigravityStepUpdate struct {
	ToolInfo        *antigravityToolInfo `json:"tool_info"`
	ConversationID  string               `json:"conversation_id"`
	State           string               `json:"state"`
	StepType        string               `json:"step_type"`
	TextDelta       string               `json:"text_delta"`
	ThinkingDelta   string               `json:"thinking_delta"`
	ThoughtDelta    string               `json:"thought_delta"`
	ToolName        string               `json:"tool_name"`
	Error           string               `json:"error"`
	Usage           json.RawMessage      `json:"usage"`
	StepIndex       int                  `json:"step_index"`
	DurationSeconds float64              `json:"duration_seconds"`
}

type antigravityResult struct {
	ConversationID  string          `json:"conversation_id"`
	Status          string          `json:"status"`
	Response        string          `json:"response"`
	Error           string          `json:"error"`
	Usage           json.RawMessage `json:"usage"`
	DurationSeconds float64         `json:"duration_seconds"`
}

type antigravityStreamLine struct {
	StepUpdate     *antigravityStepUpdate `json:"step_update"`
	Result         *antigravityResult     `json:"result"`
	Event          string                 `json:"event"`
	ConversationID string                 `json:"conversation_id"`
}

type antigravityUsage struct {
	InputTokens     int `json:"input_tokens"`
	OutputTokens    int `json:"output_tokens"`
	ThinkingTokens  int `json:"thinking_tokens"`
	CacheReadTokens int `json:"cache_read_tokens"`
}

func (d *LineDecoder) decodeAntigravityStreamLine(raw []byte) []PatchEvent {
	var wire antigravityStreamLine
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	evName := strings.ToLower(strings.TrimSpace(wire.Event))
	if evName == "" {
		return nil
	}
	cid := strings.TrimSpace(wire.ConversationID)
	if cid == "" && wire.StepUpdate != nil {
		cid = strings.TrimSpace(wire.StepUpdate.ConversationID)
	}
	if cid == "" && wire.Result != nil {
		cid = strings.TrimSpace(wire.Result.ConversationID)
	}
	withSession := func(ev PatchEvent) PatchEvent {
		if cid != "" {
			ev.ProviderSessionID = cid
		}
		return ev
	}

	switch evName {
	case "init":
		if cid == "" {
			return nil
		}
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindActivity,
			Status: "start",
			Title:  "Antigravity session",
		})}
	case "step_update":
		if wire.StepUpdate == nil {
			return nil
		}
		return d.decodeAntigravityStepUpdate(wire.StepUpdate, withSession)
	case "result":
		if wire.Result == nil {
			return nil
		}
		return d.decodeAntigravityResult(wire.Result, withSession)
	default:
		return nil
	}
}

// resolveMCPToolCall unwraps call_mcp_tool invocations to the real tool
// name and its arguments map.
func resolveMCPToolCall(
	tool, rawName string, inputMap map[string]json.RawMessage,
) (string, map[string]json.RawMessage) {
	if tool != "call_mcp_tool" {
		return rawName, inputMap
	}
	mcpTool := getFirstStringCaseVaried(inputMap, "ToolName", "tool_name", "toolName")
	if mcpTool == "" {
		return rawName, inputMap
	}
	if argsRaw, ok := inputMap["Arguments"]; ok {
		if argMap := parseInputMap(argsRaw); len(argMap) > 0 {
			inputMap = argMap
		}
	} else if argsRaw, ok := firstKeyRaw(inputMap, "arguments", "args", "input", "params", "parameters"); ok {
		if argMap := parseInputMap(argsRaw); len(argMap) > 0 {
			inputMap = argMap
		}
	}
	return mcpTool, inputMap
}

func marshalUnwrappedInput(m map[string]json.RawMessage) json.RawMessage {
	if len(m) == 0 {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return b
}

func (d *LineDecoder) decodeAntigravityStepUpdate(
	su *antigravityStepUpdate, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	stepType := strings.ToLower(strings.TrimSpace(su.StepType))
	state := strings.ToUpper(strings.TrimSpace(su.State))
	taskID := fmt.Sprintf("step-%d", su.StepIndex)

	switch stepType {
	case "thinking", "reasoning":
		detail := firstNonEmpty(su.ThinkingDelta, su.ThoughtDelta, su.TextDelta)
		if detail == "" {
			return nil
		}
		return []PatchEvent{withSession(PatchEvent{Kind: EventKindThinking, Detail: detail})}

	case "agent_response":
		var out []PatchEvent
		if think := firstNonEmpty(su.ThinkingDelta, su.ThoughtDelta); think != "" {
			out = append(out, withSession(PatchEvent{Kind: EventKindThinking, Detail: think}))
		}
		if su.TextDelta != "" {
			d.sawAntigravityText = true
			for _, ev := range textOrNestedPatches(su.TextDelta) {
				if ev.Kind == "" {
					ev.Kind = EventKindText
				}
				out = append(out, withSession(ev))
			}
		}
		if state == "DONE" && len(su.Usage) > 0 {
			if ev, ok := antigravityUsageFinishEvent(su.Usage, taskID, withSession); ok {
				d.sawAntigravityUsage = true
				out = append(out, ev)
			}
		}
		return out

	case "tool":
		return decodeAntigravityToolStep(su.ToolName, su.ToolInfo, state, taskID, su.DurationSeconds, su.Error, withSession)

	default:
		return nil
	}
}

func decodeAntigravityToolStep(
	toolName string,
	info *antigravityToolInfo,
	state, taskID string,
	durationSec float64,
	stepErr string,
	withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	rawName := strings.TrimSpace(toolName)
	var paramsRaw, outputRaw json.RawMessage
	var infoErr string
	if info != nil {
		if rawName == "" {
			rawName = strings.TrimSpace(info.Name)
		}
		paramsRaw = info.Parameters
		outputRaw = info.Output
		infoErr = strings.TrimSpace(info.Error)
	}
	if rawName == "" {
		return nil
	}
	inputMap := parseInputMap(paramsRaw)
	tool := strings.ToLower(rawName)
	effectiveName, inputMap := resolveMCPToolCall(tool, rawName, inputMap)
	tool = strings.ToLower(effectiveName)
	// Re-marshal unwrapped MCP args so downstream extractors see real args.
	unwrappedRaw := marshalUnwrappedInput(inputMap)
	effectiveRaw := paramsRaw
	if strings.ToLower(strings.TrimSpace(rawName)) == "call_mcp_tool" && len(unwrappedRaw) > 0 {
		effectiveRaw = unwrappedRaw
	}
	agent := detectAgent(tool, inputMap)
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" {
		title = effectiveName
	}
	inputSummary := inputSummaryForDetail(inputMap)
	durationMS := 0
	if durationSec > 0 {
		durationMS = int(durationSec * 1000)
	}
	durSuffix := ""
	if durationSec > 0 {
		ms := durationSec * 1000
		if ms < 1000 {
			durSuffix = fmt.Sprintf(" · %dms", int(ms))
		} else {
			durSuffix = fmt.Sprintf(" · %.1fs", durationSec)
		}
	}

	// Todos / focus tools emit structured events in addition to tool activity.
	var extra []PatchEvent
	if todos, ok := extractTodosFromTool(tool, inputMap); ok {
		extra = append(extra, withSession(PatchEvent{
			Kind:   EventKindTodos,
			TaskID: taskID,
			Tool:   tool,
			Title:  "Todos updated",
			Status: "updated",
			Todos:  todos,
		}))
	} else if todos, ok := extractTodosFromTool(effectiveName, inputMap); ok {
		extra = append(extra, withSession(PatchEvent{
			Kind:   EventKindTodos,
			TaskID: taskID,
			Tool:   tool,
			Title:  "Todos updated",
			Status: "updated",
			Todos:  todos,
		}))
	}
	if focus, ok := extractFocusFromTool(tool, inputMap); ok {
		extra = append(extra, withSession(PatchEvent{
			Kind:   EventKindFocus,
			TaskID: taskID,
			Tool:   tool,
			Title:  "Focus updated",
			Status: "updated",
			Detail: focus,
		}))
	}

	switch state {
	case "ERROR", "FAILED":
		errMsg := firstNonEmpty(infoErr, stepErr, "tool "+tool+" failed")
		outputStr := outputSnippetString(rawToDisplayString(outputRaw))
		out := []PatchEvent{withSession(PatchEvent{
			Kind:       EventKindError,
			Status:     "error",
			Title:      title,
			Detail:     truncateRunes(combineToolDetail(inputSummary, durSuffix, errMsg), 1400),
			Tool:       tool,
			ToolKind:   classifyToolKind(tool),
			TaskID:     taskID,
			Agent:      agent,
			DurationMS: durationMS,
			Exec:       extractToolExec(tool, inputMap, outputStr, nil, durationMS, false),
			Locations:  extractToolLocations(tool, inputMap),
		})}
		out = append(out, extra...)
		return out
	case "DONE", "COMPLETED":
		outputStr := outputSnippetString(rawToDisplayString(outputRaw))
		detail := combineToolDetail(inputSummary, durSuffix, outputStr)
		out := finalizeCompletedToolEvent(completedToolSpec{
			tool:         tool,
			rawName:      effectiveName,
			title:        title,
			taskID:       taskID,
			agent:        agent,
			detail:       detail,
			inputSummary: inputSummary,
			inputRaw:     effectiveRaw,
			durationMS:   durationMS,
			output:       outputStr,
		}, withSession)
		// finalize already emits todos/focus, but ensure update_steps/update_focus
		// variants are covered even if name casing differs.
		if len(extra) > 0 {
			// Deduplicate: only append focus/todos not already emitted.
			hasTodos, hasFocus := false, false
			for _, ev := range out {
				if ev.Kind == EventKindTodos {
					hasTodos = true
				}
				if ev.Kind == EventKindFocus {
					hasFocus = true
				}
			}
			for _, ev := range extra {
				if ev.Kind == EventKindTodos && hasTodos {
					continue
				}
				if ev.Kind == EventKindFocus && hasFocus {
					continue
				}
				out = append(out, ev)
			}
		}
		return out
	default:
		outputStr := outputSnippetString(rawToDisplayString(outputRaw))
		out := []PatchEvent{withSession(PatchEvent{
			Kind:       EventKindToolStart,
			Tool:       tool,
			ToolKind:   classifyToolKind(tool),
			Title:      title,
			TaskID:     taskID,
			Agent:      agent,
			Detail:     inputSummary,
			DurationMS: durationMS,
			Edit:       extractToolEdit(tool, inputMap, ""),
			Exec:       extractToolExec(tool, inputMap, outputStr, nil, durationMS, true),
			Locations:  extractToolLocations(tool, inputMap),
		})}
		out = append(out, extra...)
		return out
	}
}

func (d *LineDecoder) decodeAntigravityResult(
	res *antigravityResult, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	status := strings.ToUpper(strings.TrimSpace(res.Status))
	if status == "ERROR" || strings.TrimSpace(res.Error) != "" {
		detail := firstNonEmpty(res.Error, res.Response, "agent run failed")
		out := []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  "Agent error",
			Detail: detail,
		})}
		if len(res.Usage) > 0 {
			if ev, ok := antigravityUsageFinishEvent(res.Usage, "", withSession); ok {
				out = append(out, ev)
			}
		}
		return out
	}
	var out []PatchEvent
	if !d.sawAntigravityText {
		resp := strings.TrimSpace(res.Response)
		if resp != "" {
			for _, ev := range textOrNestedPatches(res.Response) {
				if ev.Kind == "" {
					ev.Kind = EventKindText
				}
				out = append(out, withSession(ev))
			}
		}
	}
	if len(res.Usage) > 0 && !d.sawAntigravityUsage {
		if ev, ok := antigravityUsageFinishEvent(res.Usage, "", withSession); ok {
			d.sawAntigravityUsage = true
			out = append(out, ev)
		}
	}
	return out
}

func antigravityUsageFinishEvent(
	raw json.RawMessage, taskID string, withSession func(PatchEvent) PatchEvent,
) (PatchEvent, bool) {
	var u antigravityUsage
	if err := json.Unmarshal(raw, &u); err != nil {
		return PatchEvent{}, false
	}
	tokIn := u.InputTokens + u.CacheReadTokens
	tokOut := u.OutputTokens
	if tokIn == 0 && tokOut == 0 {
		return PatchEvent{}, false
	}
	var parts []string
	if u.InputTokens > 0 {
		parts = append(parts, "in "+formatCount(float64(u.InputTokens)))
	}
	if tokOut > 0 {
		parts = append(parts, "out "+formatCount(float64(tokOut)))
	}
	if u.ThinkingTokens > 0 {
		parts = append(parts, "think "+formatCount(float64(u.ThinkingTokens)))
	}
	if u.CacheReadTokens > 0 {
		parts = append(parts, "cache "+formatCount(float64(u.CacheReadTokens)))
	}
	return withSession(PatchEvent{
		Kind:            EventKindActivity,
		Status:          "finish",
		TaskID:          taskID,
		Title:           "Step finished",
		Detail:          strings.Join(parts, " · "),
		TokensIn:        tokIn,
		TokensOut:       tokOut,
		ContextTokens:   tokIn,
		ReasoningTokens: u.ThinkingTokens,
		CacheReadTokens: u.CacheReadTokens,
	}), true
}
