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
	durationMS   int
	metaDiff     string
	output       string
	exitCode     *int
}

func todosFocusEvents(tool string, inputMap map[string]json.RawMessage, withSession func(PatchEvent) PatchEvent, taskID string) []PatchEvent {
	var out []PatchEvent
	if todos, ok := extractTodosFromTool(tool, inputMap); ok {
		out = append(out, withSession(PatchEvent{
			Kind:   EventKindTodos,
			TaskID: taskID,
			Tool:   tool,
			Title:  "Todos updated",
			Status: "updated",
			Todos:  todos,
		}))
	}
	if focus, ok := extractFocusFromTool(tool, inputMap); ok {
		out = append(out, withSession(PatchEvent{
			Kind:   EventKindFocus,
			TaskID: taskID,
			Tool:   tool,
			Title:  "Focus updated",
			Status: "updated",
			Detail: focus,
		}))
	}
	return out
}

func finalizeCompletedToolEvent(spec completedToolSpec, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	inputMap := parseInputMap(spec.inputRaw)
	ev := PatchEvent{
		Kind:       EventKindToolEnd,
		Tool:       spec.tool,
		ToolKind:   classifyToolKind(spec.tool),
		Title:      spec.title,
		Status:     "done",
		TaskID:     spec.taskID,
		Agent:      spec.agent,
		Detail:     spec.detail,
		DurationMS: spec.durationMS,
		Artifact:   extractToolWriteArtifact(spec.tool, inputMap),
		Edit:       extractToolEdit(spec.tool, inputMap, spec.metaDiff),
		Exec:       extractToolExec(spec.tool, inputMap, spec.output, spec.exitCode, spec.durationMS, false),
		Locations:  extractToolLocations(spec.tool, inputMap),
	}
	if ev.Artifact == nil && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		ev.Artifact = extractToolWriteArtifact(spec.rawName, inputMap)
	}
	if ev.Edit == nil && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		ev.Edit = extractToolEdit(spec.rawName, inputMap, spec.metaDiff)
	}
	if ev.Exec == nil && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		ev.Exec = extractToolExec(spec.rawName, inputMap, spec.output, spec.exitCode, spec.durationMS, false)
	}
	if len(ev.Locations) == 0 && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		ev.Locations = extractToolLocations(spec.rawName, inputMap)
	}
	out := []PatchEvent{withSession(ev)}
	out = append(out, todosFocusEvents(spec.tool, inputMap, withSession, spec.taskID)...)
	if len(out) == 1 && strings.TrimSpace(spec.rawName) != "" &&
		!strings.EqualFold(strings.TrimSpace(spec.rawName), spec.tool) {
		out = append(out, todosFocusEvents(spec.rawName, inputMap, withSession, spec.taskID)...)
	}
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
	durationMS := 0
	if startN, ok := parseTimeNumber(wire.Part.State.Time.Start); ok {
		if endN, ok := parseTimeNumber(wire.Part.State.Time.End); ok {
			durationSuffix = formatDurationSuffix(startN, endN)
			if endN > startN && startN > 0 {
				durationMS = int(endN - startN)
			}
		}
	}
	outputStr := rawToDisplayString(wire.Part.State.Output)
	if strings.TrimSpace(outputStr) == "" {
		outputStr = firstNonEmpty(wire.Part.State.Metadata.Summary, extractGenericMetadataSummary(raw))
	}
	outputStr = outputSnippetString(outputStr)
	inputSummary := inputSummaryForDetail(inputMap)
	detail := combineToolDetail(inputSummary, durationSuffix, outputStr)
	metaDiff := extractOpenCodeMetaDiff(raw, wire.Part.State.Metadata.Diff, wire.Part.State.Metadata.FileDiff, wire.Part.State.Metadata.FileDiffAlt)
	exitCode := extractOpenCodeExitCode(raw, wire.Part.State.Metadata.Exit, wire.Part.State.Metadata.ExitCode, wire.Part.State.Metadata.ExitCodeSn)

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
			durationMS:   durationMS,
			metaDiff:     metaDiff,
			output:       outputStr,
			exitCode:     exitCode,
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
			Kind:       EventKindError,
			Status:     "error",
			Title:      title,
			Detail:     truncateRunes(errDetail, 1400),
			Tool:       tool,
			ToolKind:   classifyToolKind(tool),
			TaskID:     taskID,
			Agent:      agent,
			DurationMS: durationMS,
			Exec:       extractToolExec(tool, inputMap, outputStr, exitCode, durationMS, false),
			Locations:  extractToolLocations(tool, inputMap),
		})}
	default:
		startEv := withSession(PatchEvent{
			Kind:       EventKindToolStart,
			Tool:       tool,
			ToolKind:   classifyToolKind(tool),
			Title:      title,
			Status:     status,
			TaskID:     taskID,
			Agent:      agent,
			Detail:     detail,
			DurationMS: durationMS,
			Edit:       extractToolEdit(tool, inputMap, metaDiff),
			Exec:       extractToolExec(tool, inputMap, outputStr, nil, durationMS, true),
			Locations:  extractToolLocations(tool, inputMap),
		})
		out := []PatchEvent{startEv}
		out = append(out, todosFocusEvents(tool, inputMap, withSession, taskID)...)
		return out
	}
}

func extractOpenCodeMetaDiff(raw []byte, candidates ...json.RawMessage) string {
	for _, c := range candidates {
		if s := rawToDisplayString(c); strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	meta := extractOpenCodeMetadataMap(raw)
	for _, k := range []string{"diff", "filediff", "file_diff", "fileDiff", "patch", "unified_diff"} {
		if rv, ok := meta[k]; ok {
			if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func extractOpenCodeExitCode(raw []byte, candidates ...json.RawMessage) *int {
	for _, c := range candidates {
		if f, ok := parseTimeNumber(c); ok {
			v := int(f)
			return &v
		}
	}
	meta := extractOpenCodeMetadataMap(raw)
	for _, k := range []string{"exit", "exitCode", "exit_code", "exitcode", "code"} {
		if rv, ok := meta[k]; ok {
			if f, ok := parseTimeNumber(rv); ok {
				v := int(f)
				return &v
			}
		}
	}
	return nil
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
		if nestedName, _, _, ok := extractCursorNestedWrapper(raw); ok {
			name = nestedName
		}
	}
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
	if len(inputRaw) == 0 {
		if _, nestedInput, nestedID, ok := extractCursorNestedWrapper(raw); ok {
			if len(nestedInput) > 0 {
				inputRaw = nestedInput
			}
			if taskID == "" {
				taskID = nestedID
			}
		}
	}
	if len(inputRaw) == 0 {
		inputRaw = probeGenericInput(raw)
	}
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)
	inputSummary := inputSummaryForDetail(inputMap)
	title := deriveGenericCallTitle(tool, name, inputRaw, inputMap, inputSummary)

	resultRaw := wire.Output
	if len(resultRaw) == 0 {
		resultRaw = probeGenericResult(raw)
	}
	resultStr := outputSnippetString(rawToDisplayString(resultRaw))
	detail := combineToolDetail(inputSummary, "", resultStr)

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
			output:       resultStr,
		}, withSession)
	default:
		// Cursor nested wrappers carry args directly; ensure inputMap reflects them.
		if len(inputMap) == 0 {
			if _, nestedInput, _, ok := extractCursorNestedWrapper(raw); ok {
				inputMap = parseInputMap(nestedInput)
				if inputSummary == "" {
					inputSummary = inputSummaryForDetail(inputMap)
				}
			}
		}
		startEv := withSession(PatchEvent{
			Kind:      EventKindToolStart,
			Tool:      tool,
			ToolKind:  classifyToolKind(tool),
			Title:     title,
			TaskID:    taskID,
			Agent:     agent,
			Detail:    detail,
			Edit:      extractToolEdit(tool, inputMap, ""),
			Exec:      extractToolExec(tool, inputMap, resultStr, nil, 0, true),
			Locations: extractToolLocations(tool, inputMap),
		})
		out := []PatchEvent{startEv}
		out = append(out, todosFocusEvents(tool, inputMap, withSession, taskID)...)
		return out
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
		if nestedName, _, _, ok := extractCursorNestedWrapper(raw); ok {
			name = nestedName
		}
	}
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
	if len(inputRaw) == 0 {
		if _, nestedInput, nestedID, ok := extractCursorNestedWrapper(raw); ok {
			if len(nestedInput) > 0 {
				inputRaw = nestedInput
			}
			if taskID == "" {
				taskID = nestedID
			}
		}
	}
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)

	resultRaw := pickFirstNonEmptyRaw(
		wire.Output,
		marshalStringAsJSON(wire.Result),
		marshalStringAsJSON(wire.Text),
		probeGenericResult(raw),
	)
	if len(resultRaw) == 0 {
		if _, _, _, ok := extractCursorNestedWrapper(raw); ok {
			if nestedOut := probeCursorNestedOutput(raw); len(nestedOut) > 0 {
				resultRaw = nestedOut
			}
		}
	}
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
		output:       resultStr,
	}, withSession)
}

// cursorNestedWrappers lists Cursor nested tool-call wrapper keys.
var cursorNestedWrappers = []string{"editToolCall", "writeToolCall", "shellToolCall", "readToolCall", "grepToolCall"}

func extractCursorNestedWrapper(raw []byte) (string, json.RawMessage, string, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", nil, "", false
	}
	for _, key := range cursorNestedWrappers {
		rv, ok := obj[key]
		if !ok || len(rv) == 0 {
			continue
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rv, &inner); err != nil {
			continue
		}
		// Derive tool name from wrapper: editToolCall -> edit.
		base := strings.TrimSuffix(key, "ToolCall")
		inputRaw := pickFirstNonEmptyRaw(inner["input"], inner["args"], inner["arguments"])
		callID := firstNonEmpty(
			rawToDisplayString(inner["call_id"]),
			rawToDisplayString(inner["callID"]),
			rawToDisplayString(inner["id"]),
		)
		// rawToDisplayString on JSON string returns unquoted; on missing returns "".
		if callID == "" {
			// Try direct string unmarshal for robustness.
			for _, k := range []string{"call_id", "callID", "id"} {
				if r, ok := inner[k]; ok {
					var s string
					if err := json.Unmarshal(r, &s); err == nil && strings.TrimSpace(s) != "" {
						callID = s
						break
					}
				}
			}
		}
		return strings.ToLower(base), inputRaw, callID, true
	}
	return "", nil, "", false
}

func probeCursorNestedOutput(raw []byte) json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	for _, key := range cursorNestedWrappers {
		rv, ok := obj[key]
		if !ok {
			continue
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rv, &inner); err != nil {
			continue
		}
		for _, k := range []string{"output", "result", "content", "response"} {
			if r, ok := inner[k]; ok && len(r) > 0 && strings.TrimSpace(string(r)) != "null" {
				return r
			}
		}
	}
	return nil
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
