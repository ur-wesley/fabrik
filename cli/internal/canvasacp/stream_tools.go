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
	exitCode     *int
	tool         string
	rawName      string
	title        string
	taskID       string
	agent        string
	detail       string
	inputSummary string
	metaDiff     string
	output       string
	inputRaw     json.RawMessage
	durationMS   int
}

func todosFocusEvents(
	tool string, inputMap map[string]json.RawMessage,
	withSession func(PatchEvent) PatchEvent, taskID string,
) []PatchEvent {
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
	metaDiff := extractOpenCodeMetaDiff(raw,
		wire.Part.State.Metadata.Diff, wire.Part.State.Metadata.FileDiff, wire.Part.State.Metadata.FileDiffAlt)
	exitCode := extractOpenCodeExitCode(raw,
		wire.Part.State.Metadata.Exit, wire.Part.State.Metadata.ExitCode, wire.Part.State.Metadata.ExitCodeSn)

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
	nested, hasNested := extractCursorNestedCall(raw)
	name := firstNonEmpty(wire.ToolCall.Name, wire.Name, probeGenericToolName(raw))
	if name == "" && hasNested {
		name = nested.tool
	}
	if name == "" {
		return nil
	}
	tool := strings.ToLower(name)
	taskID := firstNonEmpty(
		wire.ToolCall.CallID, wire.ToolCall.CallIDCamel, wire.ToolCall.ID,
		wire.CallID, wire.ID, probeGenericCallID(raw),
	)
	if taskID == "" && hasNested {
		taskID = nested.callID
	}
	inputRaw := pickFirstNonEmptyRaw(
		wire.ToolCall.Args, wire.ToolCall.Input, wire.ToolCall.Arguments,
		wire.Args, wire.Input, wire.Arguments,
	)
	if len(inputRaw) == 0 && hasNested {
		inputRaw = nested.input
	}
	if len(inputRaw) == 0 {
		inputRaw = probeGenericInput(raw)
	}
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)
	inputSummary := inputSummaryForDetail(inputMap)
	title := deriveGenericCallTitle(tool, name, inputRaw, inputMap, inputSummary)
	if hasNested && nested.mcp {
		// MCP args are metadata (server/toolName) or opaque JSON; the tool name
		// is the only legible title.
		title = capitalizeTool(tool)
	}

	resultRaw := wire.Output
	if len(resultRaw) == 0 {
		resultRaw = probeGenericResult(raw)
	}
	resultStr := outputSnippetString(rawToDisplayString(resultRaw))
	if hasNested && len(nested.result) > 0 {
		resultStr = outputSnippetString(cursorNestedResultText(nested.result))
	}
	detail := combineToolDetail(inputSummary, "", resultStr)

	spec := completedToolSpec{
		tool:         tool,
		rawName:      name,
		title:        title,
		taskID:       taskID,
		agent:        agent,
		detail:       detail,
		inputSummary: inputSummary,
		inputRaw:     inputRaw,
		output:       resultStr,
	}

	switch strings.ToLower(strings.TrimSpace(wire.Subtype)) {
	case "completed", "complete", "done":
		if hasNested && nested.failure != "" {
			return cursorToolFailureEvents(spec, nested.failure, withSession)
		}
		return finalizeCompletedToolEvent(spec, withSession)
	default:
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
	nested, hasNested := extractCursorNestedCall(raw)
	name := firstNonEmpty(wire.Name, wire.ToolCall.Name, probeGenericToolName(raw))
	if name == "" && hasNested {
		name = nested.tool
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
	if taskID == "" && hasNested {
		taskID = nested.callID
	}
	inputRaw := pickFirstNonEmptyRaw(
		wire.Input, wire.Args, wire.Arguments,
		wire.ToolCall.Args, wire.ToolCall.Input, wire.ToolCall.Arguments,
		probeGenericInput(raw),
	)
	if len(inputRaw) == 0 && hasNested {
		inputRaw = nested.input
	}
	inputMap := parseInputMap(inputRaw)
	agent := detectAgent(tool, inputMap)

	resultRaw := pickFirstNonEmptyRaw(
		wire.Output,
		marshalStringAsJSON(wire.Result),
		marshalStringAsJSON(wire.Text),
		probeGenericResult(raw),
	)
	if len(resultRaw) == 0 && hasNested {
		resultRaw = nested.result
	}
	resultStr := outputSnippetString(rawToDisplayString(resultRaw))
	if hasNested && len(nested.result) > 0 {
		resultStr = outputSnippetString(cursorNestedResultText(nested.result))
	}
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
	spec := completedToolSpec{
		tool:         tool,
		rawName:      name,
		title:        title,
		taskID:       taskID,
		agent:        agent,
		detail:       detail,
		inputSummary: inputSummary,
		inputRaw:     inputRaw,
		output:       resultStr,
	}
	if hasNested && nested.failure != "" {
		return cursorToolFailureEvents(spec, nested.failure, withSession)
	}
	return finalizeCompletedToolEvent(spec, withSession)
}

// cursorNestedCall is a decoded Cursor nested tool-call wrapper
// (tool_call.<wrapper>): the display tool name, the tool input, the wrapper
// call id, the raw result payload and the failure reason the result carries.
type cursorNestedCall struct {
	tool    string
	callID  string
	failure string
	input   json.RawMessage
	result  json.RawMessage
	// mcp marks mcpToolCall/getMcpToolsToolCall wrappers, whose tool name lives
	// in args instead of the wrapper key.
	mcp bool
}

// cursorNestedWrapperKeys lists Cursor nested tool-call wrapper keys. Most are
// "<base>ToolCall" (editToolCall -> edit); the MCP wrappers carry the tool name
// inside args.
//
//nolint:gochecknoglobals // static read-only key table.
var cursorNestedWrapperKeys = []string{
	"editToolCall", "writeToolCall", "shellToolCall", "readToolCall", "grepToolCall",
	"mcpToolCall", "getMcpToolsToolCall",
}

func extractCursorNestedCall(raw []byte) (cursorNestedCall, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return cursorNestedCall{}, false
	}
	// cursor-agent nests the wrapper inside tool_call
	// ({"tool_call":{"mcpToolCall":{...}}}); older lines put it top-level.
	for _, scope := range []map[string]json.RawMessage{cursorToolCallScope(obj), obj} {
		if len(scope) == 0 {
			continue
		}
		if call, ok := cursorNestedCallIn(scope); ok {
			return call, true
		}
	}
	return cursorNestedCall{}, false
}

// cursorToolCallScope decodes the sibling tool_call/toolCall object, if any.
func cursorToolCallScope(obj map[string]json.RawMessage) map[string]json.RawMessage {
	for _, k := range []string{"tool_call", "toolCall"} {
		rv, ok := obj[k]
		if !ok || len(rv) == 0 || strings.TrimSpace(string(rv)) == "null" {
			continue
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rv, &inner); err != nil {
			continue
		}
		return inner
	}
	return nil
}

func cursorNestedCallIn(obj map[string]json.RawMessage) (cursorNestedCall, bool) {
	for _, key := range cursorNestedWrapperKeys {
		rv, ok := obj[key]
		if !ok || len(rv) == 0 || strings.TrimSpace(string(rv)) == "null" {
			continue
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(rv, &inner); err != nil {
			continue
		}
		tool := cursorNestedWrapperTool(key, inner)
		if tool == "" {
			continue
		}
		call := cursorNestedCall{
			tool:   tool,
			input:  cursorNestedWrapperInput(key, inner),
			callID: cursorNestedCallID(inner),
			result: pickFirstNonEmptyRaw(inner["output"], inner["result"], inner["content"], inner["response"]),
			mcp:    key == "mcpToolCall" || key == "getMcpToolsToolCall",
		}
		call.failure = cursorNestedResultFailure(call.result)
		return call, true
	}
	return cursorNestedCall{}, false
}

// cursorNestedWrapperTool derives the display tool name for a wrapper key.
func cursorNestedWrapperTool(key string, inner map[string]json.RawMessage) string {
	switch key {
	case "mcpToolCall":
		args := parseInputMap(inner["args"])
		return normalizeCursorMcpToolName(firstNonEmpty(
			getJSONString(args, "toolName", "tool_name", "tool"),
			getJSONString(args, "name"),
			getJSONString(inner, "toolName", "tool_name", "name"),
		))
	case "getMcpToolsToolCall":
		// The wrapper is itself the MCP meta-call; args.name/toolName filter the
		// listing rather than naming a different tool.
		return "get_mcp_tools"
	default:
		return strings.ToLower(strings.TrimSuffix(key, "ToolCall"))
	}
}

// cursorNestedWrapperInput derives the tool input payload for a wrapper key.
// mcpToolCall nests the real tool input under args.args.
func cursorNestedWrapperInput(key string, inner map[string]json.RawMessage) json.RawMessage {
	switch key {
	case "mcpToolCall":
		args := parseInputMap(inner["args"])
		if callArgs := pickFirstNonEmptyRaw(args["args"], args["input"], args["arguments"]); len(callArgs) > 0 {
			return callArgs
		}
		return pickFirstNonEmptyRaw(inner["args"], inner["input"], inner["arguments"])
	case "getMcpToolsToolCall":
		return pickFirstNonEmptyRaw(inner["args"], inner["input"], inner["arguments"])
	default:
		return pickFirstNonEmptyRaw(inner["input"], inner["args"], inner["arguments"])
	}
}

// normalizeCursorMcpToolName strips Cursor's "<server>-" MCP prefix
// (fabrik-issue_ready -> issue_ready).
func normalizeCursorMcpToolName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if i := strings.Index(n, "-"); i > 0 && i+1 < len(n) {
		return strings.TrimSpace(n[i+1:])
	}
	return n
}

func cursorNestedCallID(inner map[string]json.RawMessage) string {
	for _, k := range []string{"call_id", "callID", "id"} {
		r, ok := inner[k]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(r, &s); err == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// cursorNestedResultFailure reports why a Cursor nested tool result failed:
// result.rejected.reason, result.error.message, or a truthy success.isError.
// An empty string means the call succeeded or carries no verdict.
func cursorNestedResultFailure(result json.RawMessage) string {
	if len(result) == 0 {
		return ""
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(result, &obj); err != nil {
		return ""
	}
	if rv, ok := obj["rejected"]; ok {
		if reason := cursorJSONString(rv, "reason", "message"); reason != "" {
			return reason
		}
		return "tool call rejected"
	}
	if rv, ok := obj["error"]; ok {
		if msg := cursorJSONString(rv, "message", "reason", "detail"); msg != "" {
			return msg
		}
		return "tool call failed"
	}
	if rv, ok := obj["success"]; ok {
		var success map[string]json.RawMessage
		if err := json.Unmarshal(rv, &success); err != nil {
			return ""
		}
		if !metaBool(success, "isError", "is_error") {
			return ""
		}
		if text := strings.TrimSpace(rawToDisplayString(success["content"])); text != "" {
			return text
		}
		return "tool call failed"
	}
	return ""
}

// cursorNestedResultText flattens a Cursor nested tool result to display text:
// success.content first (both string and [{"text":{"text":"..."}}] shapes),
// then rejected/error reasons, then the raw payload.
func cursorNestedResultText(result json.RawMessage) string {
	if len(result) == 0 {
		return ""
	}
	obj, ok := decodeRawObject(result)
	if !ok {
		return strings.TrimSpace(rawToDisplayString(result))
	}
	if text := cursorNestedSuccessText(obj); text != "" {
		return text
	}
	if failure := cursorNestedResultFailure(result); failure != "" {
		return failure
	}
	return strings.TrimSpace(rawToDisplayString(result))
}

// cursorNestedSuccessText returns the display text of a nested success payload.
func cursorNestedSuccessText(obj map[string]json.RawMessage) string {
	rv, ok := obj["success"]
	if !ok {
		return ""
	}
	if success, sok := decodeRawObject(rv); sok {
		if text := strings.TrimSpace(rawToDisplayString(success["content"])); text != "" {
			return text
		}
	}
	return strings.TrimSpace(rawToDisplayString(rv))
}

// cursorJSONString reads a display string from a JSON string or from the first
// present string field of a JSON object.
func cursorJSONString(raw json.RawMessage, keys ...string) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	return getJSONString(obj, keys...)
}

// cursorToolFailureEvents renders a completed-but-failed nested tool call as an
// error event: Cursor reports MCP rejections and tool errors inside the
// completed line instead of failing the call.
func cursorToolFailureEvents(
	spec completedToolSpec, failure string, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	detail := strings.TrimSpace(failure)
	if detail == "" {
		detail = "tool " + spec.tool + " failed"
	}
	if spec.inputSummary != "" && !strings.Contains(detail, spec.inputSummary) &&
		len([]rune(spec.inputSummary)) < 200 {
		detail += "\n" + spec.inputSummary
	}
	inputMap := parseInputMap(spec.inputRaw)
	return []PatchEvent{withSession(PatchEvent{
		Kind:       EventKindError,
		Status:     "error",
		Title:      spec.title,
		Detail:     truncateRunes(detail, 1400),
		Tool:       spec.tool,
		ToolKind:   classifyToolKind(spec.tool),
		TaskID:     spec.taskID,
		Agent:      spec.agent,
		DurationMS: spec.durationMS,
		Exec:       extractToolExec(spec.tool, inputMap, spec.output, spec.exitCode, spec.durationMS, false),
		Locations:  extractToolLocations(spec.tool, inputMap),
	})}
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
