package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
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
	return ctx.emit(PatchEvent{
		Kind:   EventKindToolStart,
		TaskID: d.ID,
		Tool:   d.Name,
		Title:  d.Name,
		Status: "running",
	})
}

func handleSSEToolCalled(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		ID    string          `json:"id"`
		Input json.RawMessage `json:"input"`
	}
	ok := json.Unmarshal(data, &d) == nil && d.ID != ""
	if !ok {
		return nil
	}
	name := ctx.state.toolNames[d.ID]
	detail := strings.TrimSpace(string(d.Input))
	if detail == "{}" || detail == "null" {
		detail = ""
	} else {
		ctx.state.toolInputs[d.ID] = detail
	}
	return ctx.emit(PatchEvent{
		Kind:   EventKindToolStart,
		TaskID: d.ID,
		Tool:   name,
		Title:  name,
		Status: "running",
		Detail: detail,
	})
}

func handleSSEToolSuccess(data json.RawMessage, ctx sseEventContext) error {
	var d struct {
		ID     string          `json:"id"`
		Output json.RawMessage `json:"output"`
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
		}
	}
	if ctx.eventSession == "" || ctx.eventSession == ctx.state.parentSessionID {
		ctx.state.noteParentActivity()
	}
	dirty := canvasBoardDirtyToolCall(name, in)
	if !dirty && outStr != "" {
		dirty = canvasBoardDirtyToolCall(name, outStr)
	}
	inputMap := parseInputMap(json.RawMessage(in))
	artifact := extractToolWriteArtifact(strings.ToLower(strings.TrimSpace(name)), inputMap)
	var detail string
	if len(inputMap) > 0 || strings.TrimSpace(outStr) != "" {
		inputSummary := inputSummaryForDetail(inputMap)
		outputStr := outputSnippetString(rawToDisplayString(d.Output))
		detail = combineToolDetail(inputSummary, "", outputStr)
	}
	return ctx.emit(PatchEvent{
		Kind:       EventKindToolEnd,
		TaskID:     d.ID,
		Tool:       name,
		Title:      name,
		Status:     "completed",
		Detail:     detail,
		Artifact:   artifact,
		BoardDirty: dirty,
	})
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
	return ctx.emit(PatchEvent{
		Kind:   EventKindToolEnd,
		TaskID: d.ID,
		Tool:   name,
		Title:  name,
		Status: "failed",
		Detail: msg,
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
