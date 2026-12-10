package canvasacp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type antigravityToolInfo struct {
	Name string `json:"name"`
	// Error is raw because agy 1.5.25 sends an object here
	// ({"type":"TOOL_ERROR","message":"..."}) where older builds sent a string.
	// Decoding it into a string drops the whole step update.
	Error      json.RawMessage `json:"error"`
	Parameters json.RawMessage `json:"parameters"`
	Output     json.RawMessage `json:"output"`
}

type antigravityStepUpdate struct {
	ToolInfo *antigravityToolInfo `json:"tool_info"`
	// StepIndex is a pointer so a missing index is distinguishable from step 0.
	StepIndex       *int            `json:"step_index"`
	ConversationID  string          `json:"conversation_id"`
	State           string          `json:"state"`
	StepType        string          `json:"step_type"`
	TextDelta       string          `json:"text_delta"`
	ThinkingDelta   string          `json:"thinking_delta"`
	ThoughtDelta    string          `json:"thought_delta"`
	ToolName        string          `json:"tool_name"`
	Error           string          `json:"error"`
	Usage           json.RawMessage `json:"usage"`
	DurationSeconds float64         `json:"duration_seconds"`
}

// antigravityThinkingSuffix separates the hidden-thinking activity row from the
// step row it belongs to, so both can share a step's identity without colliding.
const (
	antigravityThinkingSuffix = ":thinking"
	antigravityThinkingTitle  = "Thinking..."
	antigravityNoIndexPrefix  = "agy-step-"
)

// isAntigravityThinkingRow reports whether ev is the running/finish row that
// stands in for hidden thinking. The runtime shows it only while thinking is hidden.
func isAntigravityThinkingRow(ev PatchEvent) bool {
	return ev.Kind == EventKindActivity && strings.HasSuffix(ev.TaskID, antigravityThinkingSuffix)
}

func antigravityTerminal(state string) bool {
	switch state {
	case "DONE", "COMPLETED", "ERROR", "FAILED":
		return true
	default:
		return false
	}
}

// antigravityDeniedAction is one action agy refused to run because of the
// --settings deny list (soft-denied MCP tools and commands).
type antigravityDeniedAction struct {
	Action      string `json:"action"`
	DisplayName string `json:"display_name"`
}

type antigravityResult struct {
	ConversationID  string                    `json:"conversation_id"`
	Status          string                    `json:"status"`
	Response        string                    `json:"response"`
	Error           string                    `json:"error"`
	DeniedActions   []antigravityDeniedAction `json:"denied_actions"`
	Usage           json.RawMessage           `json:"usage"`
	DurationSeconds float64                   `json:"duration_seconds"`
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
			Kind:   EventKindSession,
			Status: StatusInfo,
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
	taskID, orphan := d.antigravityTaskID(su, stepType, state)

	switch stepType {
	case "thinking", "reasoning":
		detail := firstNonEmpty(su.ThinkingDelta, su.ThoughtDelta, su.TextDelta)
		if detail == "" && !antigravityTerminal(state) {
			return nil
		}
		return d.antigravityThinkingEvents(taskID, detail, state, withSession)

	case "agent_response":
		out := d.antigravityThinkingEvents(taskID, firstNonEmpty(su.ThinkingDelta, su.ThoughtDelta), state, withSession)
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
		events := decodeAntigravityToolStep(
			su.ToolName, su.ToolInfo, state, taskID, su.DurationSeconds, su.Error, withSession,
		)
		if orphan {
			return append(antigravityOrphanStart(su, stepType, taskID, withSession), events...)
		}
		return events

	default:
		events := decodeAntigravityGenericStep(su, stepType, taskID, state, withSession)
		if orphan {
			return append(antigravityOrphanStart(su, stepType, taskID, withSession), events...)
		}
		return events
	}
}

// antigravityTaskID returns the stable identity of a step. A step carrying
// step_index keys on it. Without an index, ACTIVE and terminal updates of the
// same step (same type and tool name) are matched through antigravityOpenSteps,
// and a fresh unique id is minted otherwise. It never falls back to a shared id.
// orphan reports a terminal update with no open entry for its key, so no start
// was emitted for it; the caller must emit one under the returned id first.
func (d *LineDecoder) antigravityTaskID(su *antigravityStepUpdate, stepType, state string) (id string, orphan bool) {
	if su.StepIndex != nil {
		return fmt.Sprintf("step-%d", *su.StepIndex), false
	}
	name := strings.ToLower(strings.TrimSpace(su.ToolName))
	if name == "" && su.ToolInfo != nil {
		name = strings.ToLower(strings.TrimSpace(su.ToolInfo.Name))
	}
	key := stepType + "|" + name
	if openID, ok := d.antigravityOpenSteps[key]; ok {
		if antigravityTerminal(state) {
			delete(d.antigravityOpenSteps, key)
		}
		return openID, false
	}
	d.antigravityNextTask++
	id = fmt.Sprintf("%s%d", antigravityNoIndexPrefix, d.antigravityNextTask)
	if antigravityTerminal(state) {
		return id, true
	}
	if d.antigravityOpenSteps == nil {
		d.antigravityOpenSteps = make(map[string]string)
	}
	d.antigravityOpenSteps[key] = id
	return id, false
}

// antigravityOrphanStart builds the start row for a terminal update that arrived
// with no open entry. It replays the update as ACTIVE and keeps only start-kind
// events, so the start and the terminal share one TaskID and no terminal is
// emitted alone. Todos and focus events stay with the terminal decode, which
// already emits them, so they are not duplicated here.
func antigravityOrphanStart(
	su *antigravityStepUpdate, stepType, taskID string, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	var replay []PatchEvent
	if stepType == "tool" {
		replay = decodeAntigravityToolStep(su.ToolName, su.ToolInfo, "ACTIVE", taskID, 0, "", withSession)
	} else {
		active := *su
		active.Error = ""
		replay = decodeAntigravityGenericStep(&active, stepType, taskID, "ACTIVE", withSession)
	}
	var starts []PatchEvent
	for _, ev := range replay {
		if ev.Kind == EventKindToolStart || (ev.Kind == EventKindActivity && ev.Status == "start") {
			starts = append(starts, ev)
		}
	}
	return starts
}

// antigravityThinkingEvents emits thinking detail and keeps a "Thinking..."
// activity row open for the step. The row closes when the step reaches a
// terminal state. The runtime shows it only while thinking is hidden.
func (d *LineDecoder) antigravityThinkingEvents(
	taskID, detail, state string, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	rowTask := taskID + antigravityThinkingSuffix
	var out []PatchEvent
	if detail != "" {
		if d.antigravityThinking == nil {
			d.antigravityThinking = make(map[string]bool)
		}
		if !d.antigravityThinking[rowTask] {
			d.antigravityThinking[rowTask] = true
			out = append(out, withSession(PatchEvent{
				Kind: EventKindActivity, Status: "start", Title: antigravityThinkingTitle, TaskID: rowTask,
			}))
		}
		out = append(out, withSession(PatchEvent{Kind: EventKindThinking, Detail: detail, TaskID: taskID}))
	}
	if antigravityTerminal(state) && d.antigravityThinking[rowTask] {
		delete(d.antigravityThinking, rowTask)
		out = append(out, withSession(PatchEvent{
			Kind: EventKindActivity, Status: "finish", Title: antigravityThinkingTitle, TaskID: rowTask,
		}))
	}
	return out
}

// closeAntigravityThinking finishes every thinking row still open, in task-id
// order so output is deterministic. Called when the run result arrives.
func (d *LineDecoder) closeAntigravityThinking(withSession func(PatchEvent) PatchEvent) []PatchEvent {
	if len(d.antigravityThinking) == 0 {
		return nil
	}
	rows := make([]string, 0, len(d.antigravityThinking))
	for rowTask := range d.antigravityThinking {
		rows = append(rows, rowTask)
	}
	sort.Strings(rows)
	out := make([]PatchEvent, 0, len(rows))
	for _, rowTask := range rows {
		out = append(out, withSession(PatchEvent{
			Kind: EventKindActivity, Status: "finish", Title: antigravityThinkingTitle, TaskID: rowTask,
		}))
	}
	d.antigravityThinking = nil
	return out
}

// decodeAntigravityGenericStep surfaces a step type this decoder does not model
// as a generic activity row, so the user still sees progress. Empty steps are dropped.
func decodeAntigravityGenericStep(
	su *antigravityStepUpdate, stepType, taskID, state string, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if stepType == "" && su.ToolInfo == nil && su.ToolName == "" && su.TextDelta == "" && su.Error == "" {
		return nil
	}
	// agy emits empty error_message steps around every turn; they carry no signal.
	if stepType == "error_message" && strings.TrimSpace(su.Error) == "" && strings.TrimSpace(su.TextDelta) == "" {
		return nil
	}
	title := strings.ReplaceAll(stepType, "_", " ")
	if title == "" {
		title = "step"
	}
	status := "start"
	switch state {
	case "DONE", "COMPLETED":
		status = "finish"
	case "ERROR", "FAILED":
		status = "failed"
	}
	return []PatchEvent{withSession(PatchEvent{
		Kind:   EventKindActivity,
		Status: status,
		Title:  title,
		TaskID: taskID,
		Detail: truncateRunes(strings.TrimSpace(su.Error), 1400),
	})}
}

// decodeAntigravityToolError renders tool_info.error, which is an object in agy
// 1.5.25 ({"type":"TOOL_ERROR","message":"..."}) and a plain string in older builds.
func decodeAntigravityToolError(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Message string `json:"message"`
		Error   string `json:"error"`
		Detail  string `json:"detail"`
		Type    string `json:"type"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		if msg := firstNonEmpty(obj.Message, obj.Error, obj.Detail, obj.Type); strings.TrimSpace(msg) != "" {
			return strings.TrimSpace(msg)
		}
	}
	return strings.TrimSpace(rawToDisplayString(raw))
}

// antigravityToolStep is the resolved state of one Antigravity tool step.
type antigravityToolStep struct {
	inputMap      map[string]json.RawMessage
	agent         string
	tool          string
	effectiveName string
	title         string
	inputSummary  string
	durSuffix     string
	state         string
	taskID        string
	infoErr       string
	stepErr       string
	effectiveRaw  json.RawMessage
	outputRaw     json.RawMessage
	durationMS    int
}

func decodeAntigravityToolStep(
	toolName string,
	info *antigravityToolInfo,
	state, taskID string,
	durationSec float64,
	stepErr string,
	withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	step := resolveAntigravityToolStep(toolName, info, state, taskID, durationSec, stepErr)
	extra := antigravityTodosFocusEvents(step, withSession)
	switch step.state {
	case "ERROR", "FAILED":
		return step.errorEvents(extra, withSession)
	case "DONE", "COMPLETED":
		return step.completedEvents(extra, withSession)
	default:
		return step.startEvents(extra, withSession)
	}
}

// resolveAntigravityToolStep normalizes one tool step before event rendering.
func resolveAntigravityToolStep(
	toolName string, info *antigravityToolInfo, state, taskID string,
	durationSec float64, stepErr string,
) antigravityToolStep {
	rawName := strings.TrimSpace(toolName)
	var paramsRaw, outputRaw json.RawMessage
	var infoErr string
	if info != nil {
		if rawName == "" {
			rawName = strings.TrimSpace(info.Name)
		}
		paramsRaw = info.Parameters
		outputRaw = info.Output
		infoErr = decodeAntigravityToolError(info.Error)
	}
	if rawName == "" {
		// The step still has an identity, so keep its row under a generic label.
		rawName = "tool"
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
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" {
		title = effectiveName
	}
	return antigravityToolStep{
		inputMap:      inputMap,
		outputRaw:     outputRaw,
		effectiveRaw:  effectiveRaw,
		tool:          tool,
		effectiveName: effectiveName,
		title:         title,
		agent:         detectAgent(tool, inputMap),
		inputSummary:  inputSummaryForDetail(inputMap),
		durSuffix:     antigravityDurationSuffix(durationSec),
		state:         state,
		taskID:        taskID,
		infoErr:       infoErr,
		stepErr:       stepErr,
		durationMS:    antigravityDurationMS(durationSec),
	}
}

// antigravityDurationMS converts a step duration to milliseconds.
func antigravityDurationMS(durationSec float64) int {
	if durationSec <= 0 {
		return 0
	}
	return int(durationSec * 1000)
}

// antigravityDurationSuffix renders the " · 850ms" / " · 1.2s" detail suffix.
func antigravityDurationSuffix(durationSec float64) string {
	if durationSec <= 0 {
		return ""
	}
	ms := durationSec * 1000
	if ms < 1000 {
		return fmt.Sprintf(" · %dms", int(ms))
	}
	return fmt.Sprintf(" · %.1fs", durationSec)
}

// antigravityTodosFocusEvents emits the todos/focus companion events of a step.
func antigravityTodosFocusEvents(
	step antigravityToolStep, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	var extra []PatchEvent
	todos, ok := extractTodosFromTool(step.tool, step.inputMap)
	if !ok {
		todos, ok = extractTodosFromTool(step.effectiveName, step.inputMap)
	}
	if ok {
		extra = append(extra, withSession(PatchEvent{
			Kind:   EventKindTodos,
			TaskID: step.taskID,
			Tool:   step.tool,
			Title:  "Todos updated",
			Status: "updated",
			Todos:  todos,
		}))
	}
	if focus, fok := extractFocusFromTool(step.tool, step.inputMap); fok {
		extra = append(extra, withSession(PatchEvent{
			Kind:   EventKindFocus,
			TaskID: step.taskID,
			Tool:   step.tool,
			Title:  "Focus updated",
			Status: "updated",
			Detail: focus,
		}))
	}
	return extra
}

// errorEvents renders the failed-step events.
func (step antigravityToolStep) errorEvents(
	extra []PatchEvent, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	errMsg := firstNonEmpty(step.infoErr, step.stepErr, "tool "+step.tool+" failed")
	outputStr := outputSnippetString(rawToDisplayString(step.outputRaw))
	out := []PatchEvent{withSession(PatchEvent{
		Kind:       EventKindError,
		Status:     "error",
		Title:      step.title,
		Detail:     truncateRunes(combineToolDetail(step.inputSummary, step.durSuffix, errMsg), 1400),
		Tool:       step.tool,
		ToolKind:   classifyToolKind(step.tool),
		TaskID:     step.taskID,
		Agent:      step.agent,
		DurationMS: step.durationMS,
		Exec:       extractToolExec(step.tool, step.inputMap, outputStr, nil, step.durationMS, false),
		Locations:  extractToolLocations(step.tool, step.inputMap),
	})}
	return append(out, extra...)
}

// completedEvents renders the finished-step events.
func (step antigravityToolStep) completedEvents(
	extra []PatchEvent, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	outputStr := outputSnippetString(rawToDisplayString(step.outputRaw))
	out := finalizeCompletedToolEvent(completedToolSpec{
		tool:         step.tool,
		rawName:      step.effectiveName,
		title:        step.title,
		taskID:       step.taskID,
		agent:        step.agent,
		detail:       combineToolDetail(step.inputSummary, step.durSuffix, outputStr),
		inputSummary: step.inputSummary,
		inputRaw:     step.effectiveRaw,
		durationMS:   step.durationMS,
		output:       outputStr,
	}, withSession)
	// finalize already emits todos/focus, so only add variants it missed.
	return dedupeTodosFocus(out, extra)
}

// startEvents renders the running-step events.
func (step antigravityToolStep) startEvents(
	extra []PatchEvent, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	outputStr := outputSnippetString(rawToDisplayString(step.outputRaw))
	out := []PatchEvent{withSession(PatchEvent{
		Kind:       EventKindToolStart,
		Tool:       step.tool,
		ToolKind:   classifyToolKind(step.tool),
		Title:      step.title,
		TaskID:     step.taskID,
		Agent:      step.agent,
		Detail:     step.inputSummary,
		DurationMS: step.durationMS,
		Edit:       extractToolEdit(step.tool, step.inputMap, ""),
		Exec:       extractToolExec(step.tool, step.inputMap, outputStr, nil, step.durationMS, true),
		Locations:  extractToolLocations(step.tool, step.inputMap),
	})}
	return append(out, extra...)
}

// dedupeTodosFocus appends todos/focus extras that were not emitted yet.
func dedupeTodosFocus(out, extra []PatchEvent) []PatchEvent {
	if len(extra) == 0 {
		return out
	}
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
	return out
}

func (d *LineDecoder) decodeAntigravityResult(
	res *antigravityResult, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	status := strings.ToUpper(strings.TrimSpace(res.Status))
	// The run is over: no thinking row may stay open past this point.
	closes := d.closeAntigravityThinking(withSession)
	if status == "ERROR" || strings.TrimSpace(res.Error) != "" {
		detail := firstNonEmpty(res.Error, res.Response, "agent run failed")
		out := append(closes, withSession(PatchEvent{
			Kind:   EventKindError,
			Status: "error",
			Title:  "Agent error",
			Detail: detail,
		}))
		if len(res.Usage) > 0 {
			if ev, ok := antigravityUsageFinishEvent(res.Usage, "", withSession); ok {
				out = append(out, ev)
			}
		}
		return out
	}
	out := closes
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
	// A clean status with no answer text means the turn was aborted, usually by
	// a soft-denied tool. Surface the denials so the user sees why nothing came back.
	if status != "ERROR" && strings.TrimSpace(res.Error) == "" && !d.sawAntigravityText &&
		strings.TrimSpace(res.Response) == "" && len(res.DeniedActions) > 0 {
		out = append(out, withSession(antigravityDeniedActionsEvent(res.DeniedActions)))
	}
	return out
}

// antigravityDeniedActionsEvent reports the actions agy refused to run so an
// otherwise silent turn still explains itself.
func antigravityDeniedActionsEvent(denied []antigravityDeniedAction) PatchEvent {
	names := make([]string, 0, len(denied))
	for _, d := range denied {
		name := firstNonEmpty(strings.TrimSpace(d.DisplayName), strings.TrimSpace(d.Action))
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	detail := "Denied actions: " + strings.Join(names, ", ")
	if len(names) == 0 {
		detail = "Denied actions: the agent's tool calls were blocked"
	}
	return PatchEvent{
		Kind:   EventKindError,
		Status: "error",
		Title:  "Agent error",
		Detail: truncateRunes(detail, 1400),
	}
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
