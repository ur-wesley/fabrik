package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

type antigravityStreamLine struct {
	Event          string `json:"event"`
	ConversationID string `json:"conversation_id"`
	StepUpdate     *struct {
		ConversationID  string          `json:"conversation_id"`
		StepIndex       int             `json:"step_index"`
		State           string          `json:"state"`
		StepType        string          `json:"step_type"`
		TextDelta       string          `json:"text_delta"`
		ThinkingDelta   string          `json:"thinking_delta"`
		ThoughtDelta    string          `json:"thought_delta"`
		ToolName        string          `json:"tool_name"`
		DurationSeconds float64         `json:"duration_seconds"`
		Error           string          `json:"error"`
		Usage           json.RawMessage `json:"usage"`
		ToolInfo        *struct {
			Name       string          `json:"name"`
			Parameters json.RawMessage `json:"parameters"`
			Output     json.RawMessage `json:"output"`
			Error      string          `json:"error"`
		} `json:"tool_info"`
	} `json:"step_update"`
	Result *struct {
		ConversationID  string          `json:"conversation_id"`
		Status          string          `json:"status"`
		Response        string          `json:"response"`
		Error           string          `json:"error"`
		DurationSeconds float64         `json:"duration_seconds"`
		Usage           json.RawMessage `json:"usage"`
	} `json:"result"`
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

func (d *LineDecoder) decodeAntigravityStepUpdate(su *struct {
	ConversationID  string          `json:"conversation_id"`
	StepIndex       int             `json:"step_index"`
	State           string          `json:"state"`
	StepType        string          `json:"step_type"`
	TextDelta       string          `json:"text_delta"`
	ThinkingDelta   string          `json:"thinking_delta"`
	ThoughtDelta    string          `json:"thought_delta"`
	ToolName        string          `json:"tool_name"`
	DurationSeconds float64         `json:"duration_seconds"`
	Error           string          `json:"error"`
	Usage           json.RawMessage `json:"usage"`
	ToolInfo        *struct {
		Name       string          `json:"name"`
		Parameters json.RawMessage `json:"parameters"`
		Output     json.RawMessage `json:"output"`
		Error      string          `json:"error"`
	} `json:"tool_info"`
}, withSession func(PatchEvent) PatchEvent) []PatchEvent {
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
	info *struct {
		Name       string          `json:"name"`
		Parameters json.RawMessage `json:"parameters"`
		Output     json.RawMessage `json:"output"`
		Error      string          `json:"error"`
	},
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
	effectiveName := rawName
	if tool == "call_mcp_tool" {
		if mcpTool := getJSONString(inputMap, "ToolName", "tool_name", "toolName"); mcpTool != "" {
			effectiveName = mcpTool
			tool = strings.ToLower(mcpTool)
			if argsRaw, ok := inputMap["Arguments"]; ok {
				if argMap := parseInputMap(argsRaw); len(argMap) > 0 {
					inputMap = argMap
				}
			}
		}
	}
	agent := detectAgent(tool, inputMap)
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" {
		title = effectiveName
	}
	inputSummary := inputSummaryForDetail(inputMap)
	durSuffix := ""
	if durationSec > 0 {
		ms := durationSec * 1000
		if ms < 1000 {
			durSuffix = fmt.Sprintf(" · %dms", int(ms))
		} else {
			durSuffix = fmt.Sprintf(" · %.1fs", durationSec)
		}
	}

	switch state {
	case "ERROR", "FAILED":
		errMsg := firstNonEmpty(infoErr, stepErr, "tool "+tool+" failed")
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  title,
			Detail: truncateRunes(combineToolDetail(inputSummary, durSuffix, errMsg), 1400),
			Tool:   tool,
			TaskID: taskID,
			Agent:  agent,
		})}
	case "DONE", "COMPLETED":
		outputStr := outputSnippetString(rawToDisplayString(outputRaw))
		detail := combineToolDetail(inputSummary, durSuffix, outputStr)
		return finalizeCompletedToolEvent(completedToolSpec{
			tool:         tool,
			rawName:      effectiveName,
			title:        title,
			taskID:       taskID,
			agent:        agent,
			detail:       detail,
			inputSummary: inputSummary,
			inputRaw:     paramsRaw,
		}, withSession)
	default:
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindToolStart,
			Tool:   tool,
			Title:  title,
			TaskID: taskID,
			Agent:  agent,
			Detail: inputSummary,
		})}
	}
}

func (d *LineDecoder) decodeAntigravityResult(res *struct {
	ConversationID  string          `json:"conversation_id"`
	Status          string          `json:"status"`
	Response        string          `json:"response"`
	Error           string          `json:"error"`
	DurationSeconds float64         `json:"duration_seconds"`
	Usage           json.RawMessage `json:"usage"`
}, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	status := strings.ToUpper(strings.TrimSpace(res.Status))
	if status == "ERROR" || strings.TrimSpace(res.Error) != "" {
		detail := firstNonEmpty(res.Error, res.Response, "agent run failed")
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  "Agent error",
			Detail: detail,
		})}
	}
	if d.sawAntigravityText {
		return nil
	}
	resp := strings.TrimSpace(res.Response)
	if resp == "" {
		return nil
	}
	var out []PatchEvent
	for _, ev := range textOrNestedPatches(res.Response) {
		if ev.Kind == "" {
			ev.Kind = EventKindText
		}
		out = append(out, withSession(ev))
	}
	return out
}

func antigravityUsageFinishEvent(raw json.RawMessage, taskID string, withSession func(PatchEvent) PatchEvent) (PatchEvent, bool) {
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
		Kind:      EventKindActivity,
		Status:    "finish",
		TaskID:    taskID,
		Title:     "Step finished",
		Detail:    strings.Join(parts, " · "),
		TokensIn:  tokIn,
		TokensOut: tokOut,
	}), true
}
