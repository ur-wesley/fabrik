package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

type claudeTrackedTool struct {
	name         string
	inputSummary string
	title        string
	agent        string
	inputRaw     json.RawMessage
}

type claudeWireLine struct {
	Event *struct {
		Delta *struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
		Type string `json:"type"`
	} `json:"event"`
	Message *struct {
		Content []claudeContentBlock `json:"content"`
	} `json:"message"`
	Request *struct {
		Subtype               string            `json:"subtype"`
		ToolName              string            `json:"tool_name"`
		ToolUseID             string            `json:"tool_use_id"`
		Input                 json.RawMessage   `json:"input"`
		BlockedPath           string            `json:"blocked_path"`
		DecisionReason        string            `json:"decision_reason"`
		PermissionSuggestions []json.RawMessage `json:"permission_suggestions"`
	} `json:"request"`
	TimestampMS  *int64          `json:"timestamp_ms"`
	Result       string          `json:"result"`
	SessionID    string          `json:"session_id"`
	Subtype      string          `json:"subtype"`
	RequestID    string          `json:"request_id"`
	Type         string          `json:"type"`
	Errors       []string        `json:"errors"`
	Usage        json.RawMessage `json:"usage"`
	Tokens       json.RawMessage `json:"tokens"`
	TotalCostUSD float64         `json:"total_cost_usd"`
	Cost         float64         `json:"cost"`
	IsError      bool            `json:"is_error"`
}

type claudeContentBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Reasoning json.RawMessage `json:"reasoning"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

type claudeControlMeta struct {
	RequestID             string
	ToolName              string
	Input                 json.RawMessage
	PermissionSuggestions []json.RawMessage
}

func (d *LineDecoder) decodeClaudeStreamLine(raw []byte) []PatchEvent {
	evs, _ := d.decodeClaudeStreamLineWithMeta(raw, "")
	return evs
}

// decodeClaudeLine decodes one Claude stream-json line. The generic parseLine
// fallback runs only for lines that are not a known Claude wire type, so a
// known line that was intentionally skipped (for example an assistant message
// whose text was already streamed as deltas) is not emitted a second time.
func (d *LineDecoder) decodeClaudeLine(line string, localSessionID string) ([]PatchEvent, *claudeControlMeta) {
	evs, ctrl := d.decodeClaudeStreamLineWithMeta([]byte(line), localSessionID)
	if len(evs) == 0 && !isKnownClaudeLineType([]byte(line)) {
		evs = d.parseLine(line)
	}
	return evs, ctrl
}

// isKnownClaudeLineType reports whether raw is a JSON object whose type is one
// of the Claude stream-json wire types handled by decodeClaudeStreamLineWithMeta.
func isKnownClaudeLineType(raw []byte) bool {
	var wire claudeWireLine
	if json.Unmarshal(raw, &wire) != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(wire.Type)) {
	case "system", "stream_event", "assistant", "user", "control_request", "control_response",
		"result", "rate_limit_event":
		return true
	default:
		return false
	}
}

func (d *LineDecoder) decodeClaudeStreamLineWithMeta(
	raw []byte, localSessionID string,
) ([]PatchEvent, *claudeControlMeta) {
	var wire claudeWireLine
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, nil
	}
	typ := strings.ToLower(strings.TrimSpace(wire.Type))
	if typ == "" {
		return nil, nil
	}
	sid := strings.TrimSpace(wire.SessionID)
	withSession := func(ev PatchEvent) PatchEvent {
		if sid != "" {
			ev.ProviderSessionID = sid
		}
		return ev
	}

	switch typ {
	case "system":
		if strings.EqualFold(strings.TrimSpace(wire.Subtype), "init") && sid != "" {
			return []PatchEvent{withSession(PatchEvent{
				Kind:   EventKindActivity,
				Status: "start",
				Title:  d.sessionStartTitle(),
			})}, nil
		}
		return nil, nil

	case "stream_event":
		return d.decodeClaudeStreamEvent(&wire, withSession), nil

	case "assistant":
		return d.decodeClaudeAssistantMessage(&wire, withSession), nil

	case "user":
		return d.decodeClaudeUserMessage(&wire, withSession), nil

	case "control_request":
		return decodeClaudeControlRequest(&wire, localSessionID, withSession)

	case "result":
		return d.decodeClaudeResult(&wire, withSession), nil

	default:
		return nil, nil
	}
}

func (d *LineDecoder) decodeClaudeStreamEvent(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if wire.Event == nil || wire.Event.Delta == nil {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(wire.Event.Type), "content_block_delta") {
		return nil
	}
	delta := wire.Event.Delta
	switch strings.ToLower(strings.TrimSpace(delta.Type)) {
	case "text_delta":
		if delta.Text == "" {
			return nil
		}
		d.sawClaudeStreamText = true
		out := textOrNestedPatches(delta.Text)
		for i := range out {
			if out[i].Kind == "" {
				out[i].Kind = EventKindText
			}
			out[i] = withSession(out[i])
		}
		return out
	case "thinking_delta":
		if strings.TrimSpace(delta.Thinking) == "" {
			return nil
		}
		d.sawClaudeStreamThink = true
		return []PatchEvent{withSession(PatchEvent{
			Kind:   EventKindThinking,
			Detail: delta.Thinking,
		})}
	default:
		return nil
	}
}

func (d *LineDecoder) decodeClaudeAssistantMessage(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if wire.Message == nil || len(wire.Message.Content) == 0 {
		return nil
	}
	if d.claudeTools == nil {
		d.claudeTools = make(map[string]claudeTrackedTool)
	}
	var out []PatchEvent
	for _, block := range wire.Message.Content {
		switch strings.ToLower(strings.TrimSpace(block.Type)) {
		case "thinking", "reasoning":
			out = append(out, d.decodeClaudeThinkingBlock(wire, block, withSession)...)
		case "text":
			out = append(out, d.decodeClaudeTextBlock(wire, block, withSession)...)
		case "tool_use":
			out = append(out, d.decodeClaudeToolUseBlock(block, withSession)...)
		}
	}
	return out
}

func (d *LineDecoder) decodeClaudeThinkingBlock(
	wire *claudeWireLine, block claudeContentBlock, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if d.sawClaudeStreamThink {
		return nil
	}
	think := block.Thinking
	if think == "" {
		think = block.Text
	}
	if think == "" {
		think = rawToDisplayString(block.Reasoning)
	}
	if think == "" {
		return nil
	}
	if wire.TimestampMS != nil {
		if d.cursorPartialThinkBuf.Len() > 0 && len(think) > 1 && think == d.cursorPartialThinkBuf.String() {
			return nil
		}
		d.sawCursorPartialThink = true
		d.cursorPartialThinkBuf.WriteString(think)
		return []PatchEvent{withSession(PatchEvent{Kind: EventKindThinking, Detail: think})}
	}
	if d.sawCursorPartialThink {
		d.sawCursorPartialThink = false
		d.cursorPartialThinkBuf.Reset()
		return nil
	}
	if strings.TrimSpace(think) != "" {
		return []PatchEvent{withSession(PatchEvent{Kind: EventKindThinking, Detail: think})}
	}
	return nil
}

func (d *LineDecoder) decodeClaudeTextBlock(
	wire *claudeWireLine, block claudeContentBlock, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if d.sawClaudeStreamText {
		return nil
	}
	if block.Text == "" {
		return nil
	}
	if wire.TimestampMS != nil {
		if d.cursorPartialBuf.Len() > 0 && len(block.Text) > 1 && block.Text == d.cursorPartialBuf.String() {
			return nil
		}
		d.sawCursorPartialText = true
		d.sawClaudeAssistantText = true
		d.cursorPartialBuf.WriteString(block.Text)
		return d.textPatches(block.Text, withSession)
	}
	if d.sawCursorPartialText {
		d.sawCursorPartialText = false
		d.cursorPartialBuf.Reset()
		return nil
	}
	if strings.TrimSpace(block.Text) != "" {
		d.sawClaudeAssistantText = true
		return d.textPatches(block.Text, withSession)
	}
	return nil
}

func (d *LineDecoder) textPatches(text string, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	var out []PatchEvent
	for _, ev := range textOrNestedPatches(text) {
		if ev.Kind == "" {
			ev.Kind = EventKindText
		}
		out = append(out, withSession(ev))
	}
	return out
}

func (d *LineDecoder) decodeClaudeToolUseBlock(
	block claudeContentBlock, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	d.resetCursorPartial()
	name := strings.TrimSpace(block.Name)
	if name == "" {
		return nil
	}
	tool := strings.ToLower(name)
	inputMap := parseInputMap(block.Input)
	agent := detectAgent(tool, inputMap)
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" {
		title = name
	}
	inputSummary := inputSummaryForDetail(inputMap)
	if block.ID != "" {
		d.claudeTools[block.ID] = claudeTrackedTool{
			name:         name,
			inputRaw:     block.Input,
			inputSummary: inputSummary,
			title:        title,
			agent:        agent,
		}
	}
	return []PatchEvent{withSession(PatchEvent{
		Kind:   EventKindToolStart,
		Tool:   tool,
		Title:  title,
		TaskID: block.ID,
		Agent:  agent,
		Detail: inputSummary,
	})}
}

func (d *LineDecoder) decodeClaudeUserMessage(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	d.resetCursorPartial()
	if wire.Message == nil || len(wire.Message.Content) == 0 {
		return nil
	}
	var out []PatchEvent
	for _, block := range wire.Message.Content {
		if !strings.EqualFold(strings.TrimSpace(block.Type), "tool_result") {
			continue
		}
		tracked := d.claudeTools[block.ToolUseID]
		rawName := firstNonEmpty(tracked.name, "tool")
		tool := strings.ToLower(rawName)
		title := firstNonEmpty(tracked.title, rawName)
		outputStr := outputSnippetString(rawToDisplayString(block.Content))
		detail := combineToolDetail(tracked.inputSummary, "", outputStr)
		if block.IsError {
			errMsg := firstNonEmpty(outputStr, "tool "+tool+" failed")
			out = append(out, withSession(PatchEvent{
				Kind:   EventKindError,
				Status: "error",
				Title:  title,
				Detail: truncateRunes(combineToolDetail(tracked.inputSummary, "", errMsg), 1400),
				Tool:   tool,
				TaskID: block.ToolUseID,
				Agent:  tracked.agent,
			}))
			continue
		}
		out = append(out, finalizeCompletedToolEvent(completedToolSpec{
			tool:         tool,
			rawName:      rawName,
			title:        title,
			taskID:       block.ToolUseID,
			agent:        tracked.agent,
			detail:       detail,
			inputSummary: tracked.inputSummary,
			inputRaw:     tracked.inputRaw,
		}, withSession)...)
	}
	return out
}

func decodeClaudeControlRequest(
	wire *claudeWireLine, localSessionID string, withSession func(PatchEvent) PatchEvent,
) ([]PatchEvent, *claudeControlMeta) {
	if wire.Request == nil || strings.TrimSpace(wire.RequestID) == "" {
		return nil, nil
	}
	if !strings.EqualFold(strings.TrimSpace(wire.Request.Subtype), "can_use_tool") {
		return nil, nil
	}
	reqID := strings.TrimSpace(wire.RequestID)
	toolName := strings.TrimSpace(wire.Request.ToolName)
	meta := &claudeControlMeta{
		RequestID:             reqID,
		ToolName:              toolName,
		Input:                 wire.Request.Input,
		PermissionSuggestions: wire.Request.PermissionSuggestions,
	}
	if strings.EqualFold(toolName, "AskUserQuestion") {
		qReq := buildClaudeQuestionRequest(reqID, localSessionID, wire.Request.Input)
		if qReq != nil {
			return []PatchEvent{withSession(PatchEvent{
				Kind:     EventKindQuestion,
				TaskID:   reqID,
				Tool:     "question",
				Title:    qReq.Title,
				Status:   "pending",
				Question: qReq,
			})}, meta
		}
	}
	inputMap := parseInputMap(wire.Request.Input)
	summary := inputSummaryForDetail(inputMap)
	var resources []string
	if p := getJSONString(inputMap, "file_path", "path", "filePath", "command", "url"); p != "" {
		resources = []string{p}
	} else if bp := strings.TrimSpace(wire.Request.BlockedPath); bp != "" {
		resources = []string{bp}
	}
	msg := firstNonEmpty(wire.Request.DecisionReason, summary)
	perm := &PermissionRequest{
		ID:        reqID,
		SessionID: localSessionID,
		Action:    firstNonEmpty(toolName, "tool"),
		Resources: resources,
		Message:   msg,
		Save:      []string{"once", "always"},
	}
	return []PatchEvent{withSession(PatchEvent{
		Kind:       EventKindPermission,
		TaskID:     reqID,
		Tool:       "permission",
		Title:      perm.Action,
		Detail:     msg,
		Status:     "pending",
		Permission: perm,
	})}, meta
}

func buildClaudeQuestionRequest(reqID, sessionID string, rawInput json.RawMessage) *QuestionRequest {
	var payload struct {
		Questions []struct {
			Question string `json:"question"`
			Header   string `json:"header"`
			Options  []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
			MultiSelect bool `json:"multiSelect"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(rawInput, &payload); err != nil || len(payload.Questions) == 0 {
		return nil
	}
	fields := make([]QuestionField, 0, len(payload.Questions))
	for i, q := range payload.Questions {
		key := fmt.Sprintf("q%d", i)
		if h := strings.TrimSpace(q.Header); h != "" {
			key = h
		}
		ftype := "text"
		var opts []QuestionOption
		if len(q.Options) > 0 {
			if q.MultiSelect {
				ftype = "multiselect"
			} else {
				ftype = "select"
			}
			for _, o := range q.Options {
				opts = append(opts, QuestionOption{
					Value:       o.Label,
					Label:       o.Label,
					Description: o.Description,
				})
			}
		}
		fields = append(fields, QuestionField{
			Key:         key,
			Title:       firstNonEmpty(q.Header, q.Question),
			Description: q.Question,
			Type:        ftype,
			Required:    true,
			Custom:      true,
			Options:     opts,
		})
	}
	title := "Claude Code Question"
	if len(fields) == 1 && fields[0].Title != "" {
		title = fields[0].Title
	}
	return &QuestionRequest{
		ID:        reqID,
		SessionID: sessionID,
		Title:     title,
		Fields:    fields,
	}
}

// claudeFallbackTextEvents builds text events from a result payload when no
// streamed text was seen, attributing usage to a lone reply. It reports done
// when that lone reply completes the response.
func claudeFallbackTextEvents(
	result string, usage PatchEvent, withSession func(PatchEvent) PatchEvent,
) (out []PatchEvent, done bool) {
	r := strings.TrimSpace(result)
	if r == "" {
		return nil, false
	}
	evs := textOrNestedPatches(r)
	if len(evs) == 1 && evs[0].Op == "" {
		evs[0].Kind = EventKindText
		evs[0].TokensIn = usage.TokensIn
		evs[0].TokensOut = usage.TokensOut
		evs[0].ContextTokens = usage.ContextTokens
		evs[0].ReasoningTokens = usage.ReasoningTokens
		evs[0].CacheReadTokens = usage.CacheReadTokens
		evs[0].CacheWriteTokens = usage.CacheWriteTokens
		evs[0].CostUSD = usage.CostUSD
		return []PatchEvent{withSession(evs[0])}, true
	}
	for i := range evs {
		if evs[i].Kind == "" {
			evs[i].Kind = EventKindText
		}
		out = append(out, withSession(evs[i]))
	}
	return out, false
}

func (d *LineDecoder) decodeClaudeResult(wire *claudeWireLine, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	tokRaw := pickFirstNonEmptyRaw(wire.Usage, wire.Tokens)
	var usageEv PatchEvent
	applyUsageToPatchEvent(&usageEv, tokRaw, max(wire.TotalCostUSD, wire.Cost))
	tokDetail := formatClaudeTokensDetail(tokRaw)
	if wire.IsError {
		detail := firstNonEmpty(strings.TrimSpace(wire.Result), strings.Join(wire.Errors, "; "), "claude run failed")
		return []PatchEvent{withSession(PatchEvent{
			Kind:             EventKindError,
			Status:           "error",
			Title:            "Agent error",
			Detail:           detail,
			TokensIn:         usageEv.TokensIn,
			TokensOut:        usageEv.TokensOut,
			ContextTokens:    usageEv.ContextTokens,
			ReasoningTokens:  usageEv.ReasoningTokens,
			CacheReadTokens:  usageEv.CacheReadTokens,
			CacheWriteTokens: usageEv.CacheWriteTokens,
			CostUSD:          usageEv.CostUSD,
		})}
	}
	var out []PatchEvent
	if !d.sawClaudeStreamText && !d.sawClaudeAssistantText {
		if evs, done := claudeFallbackTextEvents(wire.Result, usageEv, withSession); done {
			return evs
		} else {
			out = append(out, evs...)
		}
	}
	if usageEv.TokensIn > 0 || usageEv.TokensOut > 0 || usageEv.CostUSD > 0 {
		out = append(out, withSession(PatchEvent{
			Kind:             EventKindActivity,
			Status:           "finish",
			Title:            "Step finished",
			Detail:           tokDetail,
			TokensIn:         usageEv.TokensIn,
			TokensOut:        usageEv.TokensOut,
			ContextTokens:    usageEv.ContextTokens,
			ReasoningTokens:  usageEv.ReasoningTokens,
			CacheReadTokens:  usageEv.CacheReadTokens,
			CacheWriteTokens: usageEv.CacheWriteTokens,
			CostUSD:          usageEv.CostUSD,
		}))
	}
	return out
}

func formatClaudeTokensDetail(raw json.RawMessage) string {
	return formatTokensDetail(raw)
}
