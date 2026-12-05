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

func handleSSEPartUpdated(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		ID   string `json:"id"`
		Part struct {
			ID     string          `json:"id"`
			Tool   string          `json:"tool"`
			State  json.RawMessage `json:"state"`
			Output json.RawMessage `json:"output"`
			Status string          `json:"status"`
			Title  string          `json:"title"`
			Input  json.RawMessage `json:"input"`
			Metadata map[string]json.RawMessage `json:"metadata"`
		} `json:"part"`
	}
	if err := json.Unmarshal(data, &d); err != nil || strings.TrimSpace(d.Part.Tool) == "" {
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
	metaDiff := ""
	if d.Part.Metadata != nil {
		for _, k := range []string{"diff", "filediff", "file_diff", "patch"} {
			if rv, ok := d.Part.Metadata[k]; ok {
				if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
					metaDiff = strings.TrimSpace(s)
					break
				}
			}
		}
	}
	outputStr := outputSnippetString(rawToDisplayString(d.Part.Output))
	var stateObj struct {
		Status   string          `json:"status"`
		Output   json.RawMessage `json:"output"`
		Metadata map[string]json.RawMessage `json:"metadata"`
	}
	status := strings.TrimSpace(d.Part.Status)
	if len(d.Part.State) > 0 {
		//nolint:errcheck // best effort live update
		json.Unmarshal(d.Part.State, &stateObj)
		if strings.TrimSpace(stateObj.Status) != "" {
			status = stateObj.Status
		}
		if strings.TrimSpace(outputStr) == "" {
			outputStr = outputSnippetString(rawToDisplayString(stateObj.Output))
		}
		if metaDiff == "" && stateObj.Metadata != nil {
			for _, k := range []string{"diff", "filediff", "file_diff", "patch"} {
				if rv, ok := stateObj.Metadata[k]; ok {
					if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
						metaDiff = strings.TrimSpace(s)
						break
					}
				}
			}
		}
	}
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
		ID    string          `json:"id"`
		Input json.RawMessage `json:"input"`
		// Some servers nest input under part/metadata.
		Part struct {
			Input    json.RawMessage            `json:"input"`
			Metadata map[string]json.RawMessage `json:"metadata"`
		} `json:"part"`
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
		ID     string          `json:"id"`
		Output json.RawMessage `json:"output"`
		Metadata map[string]json.RawMessage `json:"metadata"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	in := ctx.state.toolInputs[d.ID]
	outStr := strings.TrimSpace(string(d.Output))
	if isOpenCodeDelegationTool(name) {
		ctx.state.awaitingParentFollowUp = true
		if child := extractAsyncChildSessionID(outStr); child != "" {
			ctx.state.trackChild(child)
			ctx.state.childParentTask[child] = d.ID
			inMap := parseInputMap(json.RawMessage(in))
			if ag := detectAgent(strings.ToLower(strings.TrimSpace(name)), inMap); ag != "" {
				ctx.state.childAgent[child] = ag
			} else if ag := getFirstStringCaseVaried(inMap, "subagent_type", "subagentType", "agent", "type"); ag != "" {
				ctx.state.childAgent[child] = ag
			}
		}
	}
	if ctx.eventSession == "" || ctx.eventSession == ctx.state.parentSessionID {
		ctx.state.noteParentActivity()
	}
	dirty := canvasBoardDirtyToolCall(name, in)
	if !dirty && outStr != "" {
		dirty = canvasBoardDirtyToolCall(name, outStr)
	}
	toolLower := strings.ToLower(strings.TrimSpace(name))
	inputMap := parseInputMap(json.RawMessage(in))
	outputStr := outputSnippetString(rawToDisplayString(d.Output))
	metaDiff := ""
	if d.Metadata != nil {
		for _, k := range []string{"diff", "filediff", "file_diff", "patch"} {
			if rv, ok := d.Metadata[k]; ok {
				if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
					metaDiff = strings.TrimSpace(s)
					break
				}
			}
		}
	}
	durationMS := sseDurationMS(ctx.state, d.ID)
	title := buildToolTitle(toolLower, "", strings.TrimSpace(name), inputMap)
	if strings.TrimSpace(title) == "" {
		title = name
	}
	parentTaskID, childAgent, isChild := sseChildScope(ctx)
	agent := detectAgent(toolLower, inputMap)
	if isChild && agent == "" {
		agent = childAgent
	}
	inputSummary := inputSummaryForDetail(inputMap)
	var detail string
	if len(inputMap) > 0 || strings.TrimSpace(outStr) != "" {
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
		durationMS:   durationMS,
		metaDiff:     metaDiff,
		output:       outputStr,
	}
	evs := finalizeCompletedToolEvent(spec, func(ev PatchEvent) PatchEvent { return ev })
	for _, ev := range evs {
		if parentTaskID != "" && strings.TrimSpace(ev.ParentTaskID) == "" &&
			(ev.Kind == EventKindToolEnd || ev.Kind == EventKindTodos || ev.Kind == EventKindFocus) {
			ev.ParentTaskID = parentTaskID
		}
		if err := ctx.emit(ev); err != nil {
			return err
		}
	}
	// Ensure BoardDirty from local dirty check propagates (finalize already handles).
	_ = dirty
	return nil
}

func handleSSEToolFailed(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		ID    string `json:"id"`
		Error struct {
			Message string `json:"message"`
			Name    string `json:"name"`
		} `json:"error"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	msg := firstNonEmpty(d.Error.Message, d.Error.Name)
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
	// Enrich Edit/Command when metadata/input present.
	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawObj); err == nil {
		var toolName string
		for _, k := range []string{"tool", "toolName", "name", "action"} {
			if rv, ok := rawObj[k]; ok {
				var s string
				if err := json.Unmarshal(rv, &s); err == nil && strings.TrimSpace(s) != "" {
					toolName = s
					break
				}
			}
		}
		var inputRaw json.RawMessage
		for _, k := range []string{"input", "args", "arguments", "metadata", "params"} {
			if rv, ok := rawObj[k]; ok && len(rv) > 0 {
				inputRaw = rv
				break
			}
		}
		if toolName != "" || len(inputRaw) > 0 {
			inputMap := parseInputMap(inputRaw)
			// Metadata may nest input under .input.
			if len(inputMap) == 0 && len(inputRaw) > 0 {
				var meta map[string]json.RawMessage
				if err := json.Unmarshal(inputRaw, &meta); err == nil {
					if inner, ok := meta["input"]; ok {
						inputMap = parseInputMap(inner)
					} else {
						inputMap = meta
					}
				}
			}
			norm := strings.ToLower(strings.TrimSpace(toolName))
			if req.Edit == nil && norm != "" {
				req.Edit = extractToolEdit(norm, inputMap, rawToDisplayString(firstNonEmptyRaw(inputMap, "diff", "filediff", "file_diff")))
			}
			if strings.TrimSpace(req.Command) == "" && norm != "" {
				if execEv := extractToolExec(norm, inputMap, "", nil, 0, false); execEv != nil {
					req.Command = execEv.Command
				} else {
					req.Command = getFirstStringCaseVaried(inputMap, "command", "cmd", "CommandLine", "script")
				}
			}
		}
	}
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
