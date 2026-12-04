package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

func pickFirstNonEmptyRaw(raws ...json.RawMessage) json.RawMessage {
	for _, r := range raws {
		s := strings.TrimSpace(string(r))
		if len(r) > 0 && s != "" && s != "null" {
			return r
		}
	}
	return nil
}

func marshalStringAsJSON(s string) json.RawMessage {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	b, err := json.Marshal(s)
	if err != nil {
		return nil
	}
	return b
}

func combineToolDetail(inputSummary, durationSuffix, outputStr string) string {
	detail := inputSummary
	if durationSuffix != "" {
		if strings.TrimSpace(detail) == "" {
			detail = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(durationSuffix), "·"))
			if detail == "" {
				detail = strings.TrimSpace(durationSuffix)
			}
		} else {
			detail += durationSuffix
		}
	}
	if outputStr != "" {
		if strings.TrimSpace(detail) != "" {
			detail += "\n" + outputStr
		} else {
			detail = outputStr
		}
	}
	if len([]rune(detail)) > 1400 {
		detail = truncateRunes(detail, 1400)
	}
	return detail
}

type completedToolSpec struct {
	tool         string
	rawName      string
	title        string
	taskID       string
	agent        string
	detail       string
	inputSummary string
	inputRaw     json.RawMessage
}

func finalizeCompletedToolEvent(spec completedToolSpec, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	ev := PatchEvent{
		Kind:     EventKindToolEnd,
		Tool:     spec.tool,
		Title:    spec.title,
		Status:   "done",
		TaskID:   spec.taskID,
		Agent:    spec.agent,
		Detail:   spec.detail,
		Artifact: extractToolWriteArtifact(spec.tool, parseInputMap(spec.inputRaw)),
	}
	if ev.Artifact == nil && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		ev.Artifact = extractToolWriteArtifact(spec.rawName, parseInputMap(spec.inputRaw))
	}
	out := []PatchEvent{withSession(ev)}
	in := spec.inputSummary
	if in == "" {
		in = string(spec.inputRaw)
	}
	if canvasBoardDirtyToolCall(spec.tool, in) || canvasBoardDirtyToolCall(spec.rawName, in) {
		out = append(out, withSession(PatchEvent{Kind: EventKindBoardDirty, BoardDirty: true}))
	}
	return out
}

func decodeOpenCodeToolUse(raw []byte, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	var wire streamProtocolWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	rawName := firstNonEmpty(wire.Name, wire.Part.Tool)
	if rawName == "" {
		return nil
	}
	tool := strings.ToLower(rawName)
	inputMap := parseInputMap(wire.Part.State.Input)
	metaTitle := firstNonEmpty(probeMetadataTitle(wire.Part.State.Metadata.Title, raw), extractGenericMetadataTitle(raw))
	title := buildToolTitle(tool, wire.Part.State.Title, metaTitle, inputMap)
	taskID := firstNonEmpty(wire.Part.CallID, wire.Part.CallIDSn, wire.Part.ID)
	agent := detectAgent(tool, inputMap)
	status := strings.ToLower(strings.TrimSpace(wire.Part.State.Status))

	var durationSuffix string
	if startN, ok := parseTimeNumber(wire.Part.State.Time.Start); ok {
		if endN, ok := parseTimeNumber(wire.Part.State.Time.End); ok {
			durationSuffix = formatDurationSuffix(startN, endN)
		}
	}
	outputStr := rawToDisplayString(wire.Part.State.Output)
	if strings.TrimSpace(outputStr) == "" {
		outputStr = firstNonEmpty(wire.Part.State.Metadata.Summary, extractGenericMetadataSummary(raw))
	}
	outputStr = outputSnippetString(outputStr)
	inputSummary := inputSummaryForDetail(inputMap)
	detail := combineToolDetail(inputSummary, durationSuffix, outputStr)

	switch status {
	case "completed", "complete", "done", "success":
		return finalizeCompletedToolEvent(completedToolSpec{
			tool:         tool,
			rawName:      rawName,
			title:        title,
			taskID:       taskID,
			agent:        agent,
			detail:       detail,
			inputSummary: inputSummary,
			inputRaw:     wire.Part.State.Input,
		}, withSession)
	case "error", "failed", "failure":
		errDetail := strings.TrimSpace(wire.Part.State.Error)
		if errDetail == "" {
			errDetail = "tool " + tool + " failed"
		}
		if inputSummary != "" && !strings.Contains(errDetail, inputSummary) && len([]rune(inputSummary)) < 200 {
			errDetail += "\n" + inputSummary
		}
		if durationSuffix != "" {
			errDetail += durationSuffix
		}
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  title,
			Detail: truncateRunes(errDetail, 1400),
			Tool:   tool,
			TaskID: taskID,
			Agent:  agent,
		})}
	default:
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindToolStart,
			Tool:   tool,
			Title:  title,
			Status: status,
			TaskID: taskID,
			Agent:  agent,
			Detail: detail,
		})}
	}
}

// probeMetadataTitle is a no-op placeholder for future casing variants;
// kept to document intent without changing behavior.
func probeMetadataTitle(known string, _ []byte) string { return strings.TrimSpace(known) }

func extractOpenCodeMetadataMap(raw []byte) map[string]json.RawMessage {
	var w struct {
		Part struct {
			State struct {
				Metadata map[string]json.RawMessage `json:"metadata"`
			} `json:"state"`
		} `json:"part"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil
	}
	return w.Part.State.Metadata
}

func extractGenericMetadataTitle(raw []byte) string {
	meta := extractOpenCodeMetadataMap(raw)
	for _, k := range []string{"title", "label", "name"} {
		if rv, ok := meta[k]; ok {
			var s string
			if err := json.Unmarshal(rv, &s); err == nil && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}

func extractGenericMetadataSummary(raw []byte) string {
	meta := extractOpenCodeMetadataMap(raw)
	for _, k := range []string{"summary", "description", "text", "output"} {
		if rv, ok := meta[k]; ok {
			if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}

func decodeGenericToolCall(raw []byte, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	var wire streamProtocolWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	name := firstNonEmpty(wire.ToolCall.Name, wire.Name, probeGenericToolName(raw))
	if name == "" {
		return nil
	}
	tool := strings.ToLower(name)
	taskID := firstNonEmpty(
		wire.ToolCall.CallID, wire.ToolCall.CallIDCamel, wire.ToolCall.ID,
		wire.CallID, wire.ID, probeGenericCallID(raw),
	)
	inputRaw := pickFirstNonEmptyRaw(
		wire.ToolCall.Args, wire.ToolCall.Input, wire.ToolCall.Arguments,
		wire.Args, wire.Input, wire.Arguments,
	)
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)
	inputSummary := inputSummaryForDetail(inputMap)
	title := deriveGenericCallTitle(tool, name, inputRaw, inputMap, inputSummary)

	resultRaw := wire.Output
	if len(resultRaw) == 0 {
		resultRaw = probeGenericResult(raw)
	}
	detail := combineToolDetail(inputSummary, "", outputSnippetString(rawToDisplayString(resultRaw)))

	switch strings.ToLower(strings.TrimSpace(wire.Subtype)) {
	case "completed", "complete", "done":
		return finalizeCompletedToolEvent(completedToolSpec{
			tool:         tool,
			rawName:      name,
			title:        title,
			taskID:       taskID,
			agent:        agent,
			detail:       detail,
			inputSummary: inputSummary,
			inputRaw:     inputRaw,
		}, withSession)
	default:
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindToolStart,
			Tool:   tool,
			Title:  title,
			TaskID: taskID,
			Agent:  agent,
			Detail: detail,
		})}
	}
}

func deriveGenericCallTitle(
	tool, rawName string,
	inputRaw json.RawMessage,
	inputMap map[string]json.RawMessage,
	inputSummary string,
) string {
	title := buildToolTitle(tool, "", "", inputMap)
	title = refineGenericTitle(tool, title, inputRaw, inputMap, inputSummary)
	if title == "" {
		return rawName
	}
	return title
}

// refineGenericTitle derives a title from raw input when the built title is
// missing or just the tool name.
func refineGenericTitle(
	tool, title string,
	inputRaw json.RawMessage,
	inputMap map[string]json.RawMessage,
	inputSummary string,
) string {
	if title != tool && title != "" || len(inputRaw) == 0 {
		return title
	}
	s := truncateRunes(rawToDisplayString(inputRaw), 80)
	if strings.TrimSpace(s) == "" {
		return title
	}
	if inputSummary == "" {
		return fmt.Sprintf("%s %s", capitalizeTool(tool), s)
	}
	if title == tool && len([]rune(inputSummary)) <= 80 {
		if isSubagentTool(tool) {
			return truncateRunes(inputSummary, 80)
		}
		if getJSONString(inputMap, "path", "filePath", "file", "pattern", "query", "command", "cmd") == "" {
			return fmt.Sprintf("%s %s", capitalizeTool(tool), truncateRunes(inputSummary, 60))
		}
	}
	return title
}

func decodeGenericToolResult(raw []byte, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	var wire streamProtocolWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	name := firstNonEmpty(wire.Name, wire.ToolCall.Name, probeGenericToolName(raw))
	if name == "" {
		return nil
	}
	tool := strings.ToLower(name)
	taskID := firstNonEmpty(
		wire.CallID, wire.ID,
		wire.ToolCall.CallID, wire.ToolCall.CallIDCamel, wire.ToolCall.ID,
		probeGenericCallID(raw),
	)
	inputRaw := pickFirstNonEmptyRaw(
		wire.Input, wire.Args, wire.Arguments,
		wire.ToolCall.Args, wire.ToolCall.Input, wire.ToolCall.Arguments,
		probeGenericInput(raw),
	)
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)

	resultRaw := pickFirstNonEmptyRaw(
		wire.Output,
		marshalStringAsJSON(wire.Result),
		marshalStringAsJSON(wire.Text),
		probeGenericResult(raw),
	)
	resultStr := outputSnippetString(rawToDisplayString(resultRaw))
	inputSummary := inputSummaryForDetail(inputMap)
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" || title == tool {
		if inputSummary == "" && resultStr != "" {
			title = tool
		}
		if title == "" {
			title = name
		}
	}
	detail := combineToolDetail(inputSummary, "", resultStr)
	return finalizeCompletedToolEvent(completedToolSpec{
		tool:         tool,
		rawName:      name,
		title:        title,
		taskID:       taskID,
		agent:        agent,
		detail:       detail,
		inputSummary: inputSummary,
		inputRaw:     inputRaw,
	}, withSession)
}

func probeTopOrNestedString(raw []byte, topKeys, nestedContainers, nestedKeys []string) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	for _, k := range topKeys {
		if rv, ok := obj[k]; ok {
			var s string
			if err := json.Unmarshal(rv, &s); err == nil && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	for _, k := range nestedContainers {
		rv, ok := obj[k]
		if !ok {
			continue
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rv, &inner); err != nil {
			continue
		}
		for _, ik := range nestedKeys {
			if iv, ok := inner[ik]; ok {
				var s string
				if err := json.Unmarshal(iv, &s); err == nil && strings.TrimSpace(s) != "" {
					return s
				}
			}
		}
	}
	return ""
}

func probeGenericToolName(raw []byte) string {
	return probeTopOrNestedString(
		raw,
		[]string{"name", "tool", "tool_name", "toolName"},
		[]string{"tool_call", "toolCall", "call"},
		[]string{"name", "tool", "tool_name"},
	)
}

func probeGenericCallID(raw []byte) string {
	return probeTopOrNestedString(
		raw,
		[]string{"call_id", "callID", "id", "tool_call_id", "toolCallId"},
		[]string{"tool_call", "toolCall", "part"},
		[]string{"call_id", "callID", "id"},
	)
}

func probeGenericInput(raw []byte) json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	for _, k := range []string{"input", "args", "arguments", "params", "parameters"} {
		if rv, ok := obj[k]; ok && len(rv) > 0 && strings.TrimSpace(string(rv)) != "null" {
			return rv
		}
	}
	for _, k := range []string{"tool_call", "toolCall"} {
		if rv, ok := obj[k]; ok {
			var inner map[string]json.RawMessage
			if err := json.Unmarshal(rv, &inner); err == nil {
				for _, ik := range []string{"args", "input", "arguments"} {
					if iv, ok := inner[ik]; ok && len(iv) > 0 {
						return iv
					}
				}
			}
		}
	}
	return nil
}

func probeGenericResult(raw []byte) json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	for _, k := range []string{"result", "output", "content", "data", "response"} {
		if rv, ok := obj[k]; ok && len(rv) > 0 && strings.TrimSpace(string(rv)) != "null" {
			if k == "content" {
				var s string
				if err := json.Unmarshal(rv, &s); err != nil {
					continue
				}
			}
			return rv
		}
	}
	return nil
}
