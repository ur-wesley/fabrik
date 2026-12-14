package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type openCodeSSEEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type sseEventContext struct {
	state           *openCodeSSEState
	emit            func(PatchEvent) error
	sessionID       string
	eventSession    string
	parentID        string
	thinkingEnabled bool
}

func handleOpenCodeSSEData(
	raw []byte,
	sessionID string,
	thinkingEnabled bool,
	state *openCodeSSEState,
	emit func(PatchEvent) error,
) (done bool, err error) {
	if state == nil {
		state = newOpenCodeSSEState(sessionID)
	}
	var env openCodeSSEEnvelope
	ok := json.Unmarshal(raw, &env) == nil
	if !ok {
		return false, nil
	}
	var base struct {
		SessionID string `json:"sessionID"`
		ParentID  string `json:"parentID"`
	}
	if len(env.Data) > 0 {
		//nolint:errcheck,gosec // best effort: keeps fields decoded before a syntax error; blanks are treated as absent.
		json.Unmarshal(env.Data, &base)
	}
	eventSession := strings.TrimSpace(base.SessionID)
	parentID := strings.TrimSpace(base.ParentID)
	if eventSession != "" && !state.allowsSession(eventSession) {
		if env.Type == "session.created" && parentID == state.parentSessionID {
			state.trackChild(eventSession)
		} else {
			return false, nil
		}
	}
	ctx := sseEventContext{
		state:           state,
		emit:            emit,
		sessionID:       sessionID,
		eventSession:    eventSession,
		parentID:        parentID,
		thinkingEnabled: thinkingEnabled,
	}
	return dispatchOpenCodeSSEEvent(env, ctx)
}

// dispatchOpenCodeSSEEvent routes one parsed SSE envelope to its handler.
func dispatchOpenCodeSSEEvent(env openCodeSSEEnvelope, ctx sseEventContext) (bool, error) {
	switch env.Type {
	case "session.created":
		if ctx.parentID == ctx.state.parentSessionID && ctx.eventSession != "" {
			ctx.state.trackChild(ctx.eventSession)
		}
		return false, nil
	case "session.text.delta":
		return false, handleSSEDeltaEvent(env.Data, ctx, false)
	case "session.reasoning.delta":
		return false, handleSSEDeltaEvent(env.Data, ctx, true)
	case "session.tool.input.started":
		return false, handleSSEToolInputStarted(env.Data, ctx)
	case "session.tool.called":
		return false, handleSSEToolCalled(env.Data, ctx)
	case "session.tool.success":
		return false, handleSSEToolSuccess(env.Data, ctx)
	case "session.tool.failed":
		return false, handleSSEToolFailed(env.Data, ctx)
	case "todo.updated":
		return false, handleSSETodoUpdated(env.Data, ctx)
	case "session.compacted":
		return false, handleSSESessionCompacted(env.Data, ctx)
	case "message.part.updated":
		return false, handleSSEPartUpdated(env.Data, ctx)
	case "form.created":
		return false, handleSSEFormCreated(env.Data, ctx)
	case "form.replied":
		return false, handleSSEFormLifecycle(env.Data, ctx, "Question answered", "replied")
	case "form.cancelled":
		return false, handleSSEFormLifecycle(env.Data, ctx, "Question cancelled", "cancelled")
	case "permission.asked":
		return false, handleSSEPermissionAsked(env.Data, ctx)
	case "permission.replied":
		return false, handleSSEPermissionReplied(env.Data, ctx)
	case "message.updated", "step.finish", "session.step.finish":
		return false, handleSSETokenStep(env.Data, ctx)
	case "session.execution.succeeded", "session.idle":
		if ctx.eventSession != "" && ctx.eventSession != ctx.state.parentSessionID {
			ctx.state.untrackChild(ctx.eventSession)
			return false, nil
		}
		return ctx.state.finishTurnOnParentIdle(), nil
	case "session.execution.interrupted":
		return handleSSEExecutionInterrupted(env.Data, ctx)
	case "session.execution.failed":
		return handleSSEExecutionFailed(env.Data, ctx)
	default:
		return false, nil
	}
}

func sseChildScope(ctx sseEventContext) (parentTaskID, agent string, isChild bool) {
	if ctx.eventSession == "" || ctx.eventSession == ctx.state.parentSessionID {
		return "", "", false
	}
	isChild = true
	parentTaskID = ctx.state.childParentTask[ctx.eventSession]
	agent = ctx.state.childAgent[ctx.eventSession]
	return parentTaskID, agent, isChild
}

func handleSSETodoUpdated(data json.RawMessage, ctx sseEventContext) error {
	todos, ok := decodeOpenCodeTodoUpdated(data)
	if !ok {
		return nil
	}
	return ctx.emit(PatchEvent{
		Kind:   EventKindTodos,
		TaskID: ctx.eventSession,
		Title:  "Todos updated",
		Status: "updated",
		Todos:  todos,
	})
}

func handleSSESessionCompacted(data json.RawMessage, ctx sseEventContext) error {
	return ctx.emit(PatchEvent{
		Kind:   EventKindCompaction,
		TaskID: ctx.eventSession,
		Title:  "Context compacted",
		Status: "compacted",
	})
}

// openCodePartPayload is a part.updated payload carrying one tool part.
type openCodePartPayload struct {
	ID   string           `json:"id"`
	Part openCodeToolPart `json:"part"`
}

// openCodeToolPart is the tool part of a part.updated payload.
type openCodeToolPart struct {
	Metadata map[string]json.RawMessage `json:"metadata"`
	ID       string                     `json:"id"`
	Tool     string                     `json:"tool"`
	Status   string                     `json:"status"`
	Title    string                     `json:"title"`
	Input    json.RawMessage            `json:"input"`
	State    json.RawMessage            `json:"state"`
	Output   json.RawMessage            `json:"output"`
}

// openCodeToolState is the nested state object of an opencode tool part.
// Servers from 2.x send results as content parts; older ones send output.
type openCodeToolState struct {
	Metadata map[string]json.RawMessage `json:"metadata"`
	Status   string                     `json:"status"`
	Content  json.RawMessage            `json:"content"`
	Output   json.RawMessage            `json:"output"`
}

// decodeOpenCodePartUpdated decodes a part.updated payload that carries a tool part.
func decodeOpenCodePartUpdated(data json.RawMessage) (openCodePartPayload, bool) {
	var d openCodePartPayload
	if err := json.Unmarshal(data, &d); err != nil {
		return openCodePartPayload{}, false
	}
	if strings.TrimSpace(d.Part.Tool) == "" {
		return openCodePartPayload{}, false
	}
	return d, true
}

func handleSSEPartUpdated(data json.RawMessage, ctx sseEventContext) error {
	d, ok := decodeOpenCodePartUpdated(data)
	if !ok {
		return nil
	}
	toolID := firstNonEmpty(d.ID, d.Part.ID)
	if toolID == "" {
		return nil
	}
	name := ctx.state.toolNames[toolID]
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSpace(d.Part.Tool)
	}
	toolLower := strings.ToLower(strings.TrimSpace(name))
	inputRaw := d.Part.Input
	if len(inputRaw) == 0 {
		if s, ok := ctx.state.toolInputs[toolID]; ok {
			inputRaw = json.RawMessage(s)
		}
	}
	inputMap := parseInputMap(inputRaw)
	outputStr := outputSnippetString(rawToDisplayString(d.Part.Output))
	status, outputStr, metaDiff := mergeToolState(
		d.Part.State, strings.TrimSpace(d.Part.Status), outputStr, metadataDiffString(d.Part.Metadata),
	)
	title := buildToolTitle(toolLower, strings.TrimSpace(d.Part.Title), "", inputMap)
	if strings.TrimSpace(title) == "" {
		title = name
	}
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	agent := detectAgent(toolLower, inputMap)
	if isChild && childAgent != "" && agent == "" {
		agent = childAgent
	}
	return ctx.emit(PatchEvent{
		Kind:         EventKindToolStart,
		TaskID:       toolID,
		ParentTaskID: parentTaskID,
		Tool:         toolLower,
		ToolKind:     classifyToolKind(toolLower),
		Title:        title,
		Status:       firstNonEmpty(strings.ToLower(status), "running"),
		Detail:       combineToolDetail(inputSummaryForDetail(inputMap), "", outputStr),
		Agent:        agent,
		Edit:         extractToolEdit(toolLower, inputMap, metaDiff),
		Exec:         extractToolExec(toolLower, inputMap, outputStr, nil, sseDurationMS(ctx.state, toolID), true),
		Locations:    extractToolLocations(toolLower, inputMap),
	})
}

// mergeToolState folds a tool part's state object into status, output, and diff.
func mergeToolState(raw json.RawMessage, status, output, metaDiff string) (string, string, string) {
	if len(raw) == 0 {
		return status, output, metaDiff
	}
	var st openCodeToolState
	//nolint:errcheck,gosec // best-effort live update: a partial state is still useful.
	json.Unmarshal(raw, &st)
	if s := strings.TrimSpace(st.Status); s != "" {
		status = s
	}
	if strings.TrimSpace(output) == "" {
		output = outputSnippetString(firstNonEmpty(openCodeContentText(st.Content), rawToDisplayString(st.Output)))
	}
	if metaDiff == "" {
		metaDiff = metadataDiffString(st.Metadata)
	}
	return status, output, metaDiff
}

// metadataDiffString returns the first diff-like value of tool metadata.
func metadataDiffString(metadata map[string]json.RawMessage) string {
	for _, k := range []string{"diff", "filediff", "file_diff", "patch"} {
		rv, ok := metadata[k]
		if !ok {
			continue
		}
		if s := strings.TrimSpace(rawToDisplayString(rv)); s != "" {
			return s
		}
	}
	return ""
}

func sseDurationMS(state *openCodeSSEState, toolID string) int {
	if state == nil {
		return 0
	}
	start, ok := state.toolStartAt[toolID]
	if ok && !start.IsZero() {
		ms := int(time.Since(start).Milliseconds())
		if ms >= 0 {
			return ms
		}
	}
	return 0
}

func handleSSEDeltaEvent(data json.RawMessage, ctx sseEventContext, reasoning bool) error {
	if reasoning && !ctx.thinkingEnabled {
		return nil
	}
	var d struct {
		Delta string `json:"delta"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.Delta != ""
	if !ok {
		return nil
	}
	if ctx.eventSession == "" || ctx.eventSession == ctx.state.parentSessionID {
		ctx.state.noteParentActivity()
	} else {
		// Child session prose must not interleave with the parent reply.
		// Keep it scoped: drop child text deltas, keep reasoning if enabled.
		if !reasoning {
			return nil
		}
	}
	if reasoning {
		return ctx.emit(PatchEvent{Kind: EventKindThinking, Detail: d.Delta})
	}
	return ctx.emit(PatchEvent{Kind: EventKindText, Reply: d.Delta})
}

func handleSSEToolInputStarted(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	ctx.state.toolNames[d.ID] = d.Name
	if ctx.state.toolStartAt == nil {
		ctx.state.toolStartAt = map[string]time.Time{}
	}
	ctx.state.toolStartAt[d.ID] = time.Now()
	toolLower := strings.ToLower(strings.TrimSpace(d.Name))
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	agent := ""
	if isChild {
		agent = childAgent
	}
	return ctx.emit(PatchEvent{
		Kind:         EventKindToolStart,
		TaskID:       d.ID,
		ParentTaskID: parentTaskID,
		Tool:         d.Name,
		ToolKind:     classifyToolKind(toolLower),
		Title:        d.Name,
		Status:       "running",
		Agent:        agent,
	})
}

func handleSSEToolCalled(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		// Some servers nest input under part/metadata.
		Part struct {
			Metadata map[string]json.RawMessage `json:"metadata"`
			Input    json.RawMessage            `json:"input"`
		} `json:"part"`
		ID    string          `json:"id"`
		Input json.RawMessage `json:"input"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	inputRaw := d.Input
	if len(inputRaw) == 0 {
		inputRaw = d.Part.Input
	}
	detail := strings.TrimSpace(string(inputRaw))
	if detail == "{}" || detail == "null" {
		detail = ""
	} else {
		ctx.state.toolInputs[d.ID] = detail
	}
	if ctx.state.toolStartAt == nil {
		ctx.state.toolStartAt = map[string]time.Time{}
	}
	if _, ok := ctx.state.toolStartAt[d.ID]; !ok {
		ctx.state.toolStartAt[d.ID] = time.Now()
	}
	toolLower := strings.ToLower(strings.TrimSpace(name))
	inputMap := parseInputMap(inputRaw)
	title := buildToolTitle(toolLower, "", strings.TrimSpace(name), inputMap)
	if strings.TrimSpace(title) == "" {
		title = name
	}
	agent := detectAgent(toolLower, inputMap)
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	if isChild {
		if agent == "" {
			agent = childAgent
		}
	}
	_ = isChild
	outDetail := detail
	if s := inputSummaryForDetail(inputMap); strings.TrimSpace(s) != "" {
		outDetail = s
	}
	if emitErr := ctx.emit(PatchEvent{
		Kind:         EventKindToolStart,
		TaskID:       d.ID,
		ParentTaskID: parentTaskID,
		Tool:         name,
		ToolKind:     classifyToolKind(toolLower),
		Title:        title,
		Status:       "running",
		Agent:        agent,
		Detail:       outDetail,
		Edit:         extractToolEdit(toolLower, inputMap, ""),
		Exec:         extractToolExec(toolLower, inputMap, "", nil, sseDurationMS(ctx.state, d.ID), true),
		Locations:    extractToolLocations(toolLower, inputMap),
	}); emitErr != nil {
		return emitErr
	}
	for _, ev := range todosFocusEvents(toolLower, inputMap, func(e PatchEvent) PatchEvent { return e }, d.ID) {
		if parentTaskID != "" && strings.TrimSpace(ev.ParentTaskID) == "" {
			ev.ParentTaskID = parentTaskID
		}
		if err := ctx.emit(ev); err != nil {
			return err
		}
	}
	return nil
}

func handleSSEToolSuccess(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		Metadata map[string]json.RawMessage `json:"metadata"`
		Content  json.RawMessage            `json:"content"`
		ID       string                     `json:"id"`
		Output   json.RawMessage            `json:"output"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	in := ctx.state.toolInputs[d.ID]
	outputText := firstNonEmpty(openCodeContentText(d.Content), rawToDisplayString(d.Output))
	if isOpenCodeDelegationTool(name) {
		noteOpenCodeDelegation(ctx, d.ID, name, in, outputText)
	}
	if ctx.eventSession == "" || ctx.eventSession == ctx.state.parentSessionID {
		ctx.state.noteParentActivity()
	}
	toolLower := strings.ToLower(strings.TrimSpace(name))
	inputMap := parseInputMap(json.RawMessage(in))
	outputStr := outputSnippetString(outputText)
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	agent := detectAgent(toolLower, inputMap)
	if isChild && agent == "" {
		agent = childAgent
	}
	title := buildToolTitle(toolLower, "", strings.TrimSpace(name), inputMap)
	if strings.TrimSpace(title) == "" {
		title = name
	}
	inputSummary := inputSummaryForDetail(inputMap)
	var detail string
	if len(inputMap) > 0 || strings.TrimSpace(outputStr) != "" {
		detail = combineToolDetail(inputSummary, "", outputStr)
	}
	spec := completedToolSpec{
		tool:         toolLower,
		rawName:      strings.TrimSpace(name),
		title:        title,
		taskID:       d.ID,
		agent:        agent,
		detail:       detail,
		inputSummary: inputSummary,
		inputRaw:     json.RawMessage(in),
		durationMS:   sseDurationMS(ctx.state, d.ID),
		metaDiff:     metadataDiffString(d.Metadata),
		output:       outputStr,
	}
	evs := finalizeCompletedToolEvent(spec, func(ev PatchEvent) PatchEvent { return ev })
	return emitCompletedToolEvents(ctx, evs, parentTaskID)
}

// emitCompletedToolEvents emits finalized tool events, scoping them to the parent task.
func emitCompletedToolEvents(ctx sseEventContext, evs []PatchEvent, parentTaskID string) error {
	for _, ev := range evs {
		if parentTaskID != "" && strings.TrimSpace(ev.ParentTaskID) == "" &&
			(ev.Kind == EventKindToolEnd || ev.Kind == EventKindTodos || ev.Kind == EventKindFocus) {
			ev.ParentTaskID = parentTaskID
		}
		if err := ctx.emit(ev); err != nil {
			return err
		}
	}
	return nil
}

// noteOpenCodeDelegation records a task/subagent tool call for the parent session.
func noteOpenCodeDelegation(ctx sseEventContext, taskID, name, in, outStr string) {
	ctx.state.awaitingParentFollowUp = true
	child := extractAsyncChildSessionID(outStr)
	if child == "" {
		return
	}
	ctx.state.trackChild(child)
	ctx.state.childParentTask[child] = taskID
	inMap := parseInputMap(json.RawMessage(in))
	if ag := detectAgent(strings.ToLower(strings.TrimSpace(name)), inMap); ag != "" {
		ctx.state.childAgent[child] = ag
		return
	}
	if ag := getFirstStringCaseVaried(inMap, "subagent_type", "subagentType", "agent", "type"); ag != "" {
		ctx.state.childAgent[child] = ag
	}
}

func handleSSEToolFailed(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		Content json.RawMessage `json:"content"`
		Error   json.RawMessage `json:"error"`
		ID      string          `json:"id"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	errMsg := extractOpenCodeErrorMessage(d.Error)
	if errMsg == "{}" || errMsg == "null" {
		errMsg = ""
	}
	msg := firstNonEmpty(errMsg, openCodeContentText(d.Content))
	toolLower := strings.ToLower(strings.TrimSpace(name))
	in := ctx.state.toolInputs[d.ID]
	inputMap := parseInputMap(json.RawMessage(in))
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	agent := detectAgent(toolLower, inputMap)
	if isChild && agent == "" {
		agent = childAgent
	}
	title := buildToolTitle(toolLower, "", strings.TrimSpace(name), inputMap)
	if strings.TrimSpace(title) == "" {
		title = name
	}
	return ctx.emit(PatchEvent{
		Kind:         EventKindToolEnd,
		TaskID:       d.ID,
		ParentTaskID: parentTaskID,
		Tool:         name,
		ToolKind:     classifyToolKind(toolLower),
		Title:        title,
		Status:       "failed",
		Agent:        agent,
		Detail:       msg,
		DurationMS:   sseDurationMS(ctx.state, d.ID),
		Exec:         extractToolExec(toolLower, inputMap, msg, nil, sseDurationMS(ctx.state, d.ID), false),
		Locations:    extractToolLocations(toolLower, inputMap),
	})
}

func handleSSEFormCreated(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		Form QuestionRequest `json:"form"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.Form.ID != ""
	if !ok {
		return nil
	}
	if d.Form.SessionID != "" && d.Form.SessionID != ctx.sessionID {
		return nil
	}
	formCopy := d.Form
	return ctx.emit(PatchEvent{
		Kind:     EventKindQuestion,
		TaskID:   formCopy.ID,
		Tool:     "question",
		Title:    formCopy.Title,
		Status:   "pending",
		Question: &formCopy,
	})
}

func handleSSEFormLifecycle(data json.RawMessage, ctx sseEventContext, title, status string) error {
	var d struct {
		ID        string `json:"id"`
		SessionID string `json:"sessionID"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	if d.SessionID != "" && d.SessionID != ctx.sessionID {
		return nil
	}
	return ctx.emit(PatchEvent{
		Kind:   EventKindQuestion,
		TaskID: d.ID,
		Tool:   "question",
		Title:  title,
		Status: status,
	})
}

func handleSSEPermissionAsked(data json.RawMessage, ctx sseEventContext) error {
	var req PermissionRequest
	ok := json.Unmarshal(data, &req) == nil && req.ID != ""
	if !ok {
		return nil
	}
	if req.SessionID != "" && req.SessionID != ctx.sessionID {
		return nil
	}
	enrichPermissionRequest(&req, data)
	reqCopy := req
	return ctx.emit(PatchEvent{
		Kind:       EventKindPermission,
		TaskID:     reqCopy.ID,
		Tool:       "permission",
		Title:      reqCopy.Action,
		Detail:     reqCopy.Message,
		Status:     "pending",
		Permission: &reqCopy,
	})
}

// enrichPermissionRequest fills Edit and Command from the raw permission payload.
func enrichPermissionRequest(req *PermissionRequest, data json.RawMessage) {
	rawObj, ok := decodeRawObject(data)
	if !ok {
		return
	}
	toolName := firstRawString(rawObj, "tool", "toolName", "name", "action")
	inputRaw := firstNonEmptyRaw(rawObj, "input", "args", "arguments", "metadata", "params")
	if toolName == "" && len(inputRaw) == 0 {
		return
	}
	norm := strings.ToLower(strings.TrimSpace(toolName))
	if norm == "" {
		return
	}
	inputMap := parseInputMap(inputRaw)
	if len(inputMap) == 0 {
		// Metadata may nest input under .input.
		inputMap = parseNestedInputMap(inputRaw)
	}
	if req.Edit == nil {
		diff := rawToDisplayString(firstNonEmptyRaw(inputMap, "diff", "filediff", "file_diff"))
		req.Edit = extractToolEdit(norm, inputMap, diff)
	}
	if strings.TrimSpace(req.Command) == "" {
		req.Command = permissionCommand(norm, inputMap)
	}
}

// permissionCommand derives the command line shown for a permission prompt.
func permissionCommand(toolName string, inputMap map[string]json.RawMessage) string {
	if execEv := extractToolExec(toolName, inputMap, "", nil, 0, false); execEv != nil {
		return execEv.Command
	}
	return getFirstStringCaseVaried(inputMap, "command", "cmd", "CommandLine", "script")
}

// firstRawString decodes the first non-empty string value among keys.
func firstRawString(obj map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		rv, ok := obj[k]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(rv, &s); err != nil {
			continue
		}
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// decodeRawObject decodes data into a keyed raw-message map.
func decodeRawObject(data json.RawMessage) (map[string]json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, false
	}
	if len(obj) == 0 {
		return nil, false
	}
	return obj, true
}

// parseNestedInputMap unwraps payloads that nest tool input under .input.
func parseNestedInputMap(raw json.RawMessage) map[string]json.RawMessage {
	meta, ok := decodeRawObject(raw)
	if !ok {
		return nil
	}
	if inner, ok := meta["input"]; ok {
		return parseInputMap(inner)
	}
	return meta
}

func firstNonEmptyRaw(m map[string]json.RawMessage, keys ...string) json.RawMessage {
	for _, k := range keys {
		if rv, ok := m[k]; ok && len(rv) > 0 {
			return rv
		}
	}
	return nil
}

func handleSSEPermissionReplied(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		SessionID string `json:"sessionID"`
		RequestID string `json:"requestID"`
		Reply     string `json:"reply"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.RequestID != ""
	if !ok {
		return nil
	}
	if d.SessionID != "" && d.SessionID != ctx.sessionID {
		return nil
	}
	return ctx.emit(PatchEvent{
		Kind:   EventKindPermission,
		TaskID: d.RequestID,
		Tool:   "permission",
		Title:  "Permission " + d.Reply,
		Status: d.Reply,
	})
}

func handleSSETokenStep(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		Tokens json.RawMessage `json:"tokens"`
		Usage  json.RawMessage `json:"usage"`
		Info   struct {
			Tokens json.RawMessage `json:"tokens"`
			Cost   float64         `json:"cost"`
		} `json:"info"`
		Part struct {
			Tokens json.RawMessage `json:"tokens"`
			Cost   float64         `json:"cost"`
		} `json:"part"`
		Cost float64 `json:"cost"`
	}
	ok := json.Unmarshal(data, &d) == nil
	if !ok {
		return nil
	}
	tokRaw := pickFirstNonEmptyRaw(d.Part.Tokens, d.Info.Tokens, d.Tokens, d.Usage)
	cost := d.Part.Cost
	if cost <= 0 {
		cost = d.Info.Cost
	}
	if cost <= 0 {
		cost = d.Cost
	}
	ev := PatchEvent{
		Kind:   EventKindActivity,
		Status: "finish",
		Title:  "Step finished",
		Detail: formatTokensDetail(tokRaw),
	}
	if applyUsageToPatchEvent(&ev, tokRaw, cost) && (ev.TokensIn > 0 || ev.TokensOut > 0) {
		return ctx.emit(ev)
	}
	return nil
}

func handleSSEExecutionInterrupted(data json.RawMessage, ctx sseEventContext) (bool, error) {
	var d struct {
		Reason string `json:"reason"`
	}
	//nolint:errcheck,gosec // best effort: interruption events must not fail the stream; the reason defaults to empty.
	json.Unmarshal(data, &d)
	//nolint:errcheck,gosec // best effort: dropping one activity event must not fail the stream.
	ctx.emit(PatchEvent{
		Kind:   EventKindActivity,
		Title:  "Cancelled",
		Status: "cancelled",
		Detail: strings.TrimSpace(d.Reason),
	})
	if ctx.eventSession != "" && ctx.eventSession != ctx.state.parentSessionID {
		ctx.state.untrackChild(ctx.eventSession)
		return false, nil
	}
	return true, nil
}

func handleSSEExecutionFailed(data json.RawMessage, ctx sseEventContext) (bool, error) {
	if ctx.eventSession != "" && ctx.eventSession != ctx.state.parentSessionID {
		ctx.state.untrackChild(ctx.eventSession)
		return false, nil
	}
	var d struct {
		Error json.RawMessage `json:"error"`
	}
	//nolint:errcheck,gosec // best effort: failure events must not fail the stream; the message defaults below.
	json.Unmarshal(data, &d)
	msg := extractOpenCodeErrorMessage(d.Error)
	if msg == "" {
		msg = "opencode execution failed"
	}
	return true, fmt.Errorf("%s", msg)
}

func extractOpenCodeErrorMessage(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		if first := firstNonEmpty(obj.Message, obj.Data.Message, obj.Name); first != "" {
			return first
		}
	}
	return strings.TrimSpace(string(raw))
}
