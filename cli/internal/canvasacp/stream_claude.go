package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type claudeTrackedTool struct {
	startedAt    time.Time
	name         string
	inputSummary string
	title        string
	agent        string
	parentTaskID string
	inputRaw     json.RawMessage
}

// claudePermissionDenial is one entry of a result line's permission_denials: a
// tool call Claude refused to run without prompting.
type claudePermissionDenial struct {
	ToolName string `json:"tool_name"`
}

type claudeWireLine struct {
	Event *struct {
		Delta *struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
		ContentBlock *struct {
			Type  string          `json:"type"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content_block"`
		Message *struct {
			Usage json.RawMessage `json:"usage"`
		} `json:"message"`
		Type  string          `json:"type"`
		Usage json.RawMessage `json:"usage"`
	} `json:"event"`
	Message *struct {
		Content []claudeContentBlock `json:"content"`
		Usage   json.RawMessage      `json:"usage"`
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
	CompactMetadata *struct {
		Trigger   string `json:"trigger"`
		PreTokens int    `json:"pre_tokens"`
	} `json:"compact_metadata"`
	TimestampMS       *int64                   `json:"timestamp_ms"`
	Type              string                   `json:"type"`
	SessionID         string                   `json:"session_id"`
	Subtype           string                   `json:"subtype"`
	Status            string                   `json:"status"`
	RequestID         string                   `json:"request_id"`
	Result            string                   `json:"result"`
	ParentToolUseID   string                   `json:"parent_tool_use_id"`
	Errors            []string                 `json:"errors"`
	Usage             json.RawMessage          `json:"usage"`
	Tokens            json.RawMessage          `json:"tokens"`
	PermissionDenials []claudePermissionDenial `json:"permission_denials"`
	TotalCostUSD      float64                  `json:"total_cost_usd"`
	Cost              float64                  `json:"cost"`
	IsError           bool                     `json:"is_error"`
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
				Kind:   EventKindSession,
				Status: StatusInfo,
				Title:  d.sessionStartTitle(),
			})}, nil
		}
		if strings.EqualFold(strings.TrimSpace(wire.Subtype), "status") &&
			strings.EqualFold(strings.TrimSpace(wire.Status), "compacting") {
			return []PatchEvent{withSession(PatchEvent{
				Kind:   EventKindCompaction,
				Status: StatusRunning,
				Title:  "Compacting context…",
			})}, nil
		}
		if strings.EqualFold(strings.TrimSpace(wire.Subtype), "compact_boundary") {
			ev := PatchEvent{
				Kind:   EventKindCompaction,
				Status: "compacted",
				Title:  "Context compacted",
			}
			if wire.CompactMetadata != nil && wire.CompactMetadata.PreTokens > 0 {
				pre := wire.CompactMetadata.PreTokens
				ev.PreCompactTokens = pre
				verb := "Compacted"
				if strings.EqualFold(strings.TrimSpace(wire.CompactMetadata.Trigger), "auto") {
					verb = "Auto-compacted"
				}
				ev.Detail = fmt.Sprintf("%s from %s tokens", verb, formatCount(float64(pre)))
			}
			return []PatchEvent{withSession(ev)}, nil
		}
		if strings.EqualFold(strings.TrimSpace(wire.Subtype), "task_progress") {
			detail := firstNonEmpty(strings.TrimSpace(wire.Result), rawToDisplayString(wire.Usage))
			if detail == "" {
				detail = "Task progress"
			}
			return []PatchEvent{withSession(PatchEvent{
				Kind:   EventKindFocus,
				Status: "updated",
				Title:  "Focus updated",
				Detail: detail,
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
	if wire.Event == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(wire.Event.Type)) {
	case "content_block_start":
		return d.claudeContentBlockStart(wire, withSession)
	case "message_start", "message_delta":
		return claudeUsageEvent(wire, withSession)
	case "content_block_delta":
		return d.claudeBlockDeltaEvent(wire, withSession)
	default:
		return nil
	}
}

// claudeContentBlockStart emits the tool-start event of a tool_use block.
func (d *LineDecoder) claudeContentBlockStart(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	cb := wire.Event.ContentBlock
	if cb == nil || !strings.EqualFold(strings.TrimSpace(cb.Type), "tool_use") {
		return nil
	}
	name := strings.TrimSpace(cb.Name)
	if name == "" {
		return nil
	}
	tool := strings.ToLower(name)
	inputMap := parseInputMap(cb.Input)
	title := buildToolTitle(tool, "", "", inputMap)
	if title == "" {
		title = name
	}
	parentTaskID := strings.TrimSpace(wire.ParentToolUseID)
	taskID := strings.TrimSpace(cb.ID)
	d.trackClaudeToolStart(taskID, claudeTrackedTool{
		name:         name,
		inputRaw:     cb.Input,
		inputSummary: inputSummaryForDetail(inputMap),
		title:        title,
		agent:        detectAgent(tool, inputMap),
		parentTaskID: parentTaskID,
		startedAt:    time.Now(),
	})
	return []PatchEvent{withSession(PatchEvent{
		Kind:         EventKindToolStart,
		Tool:         tool,
		ToolKind:     classifyToolKind(tool),
		Title:        title,
		Status:       "running",
		TaskID:       taskID,
		ParentTaskID: parentTaskID,
		Agent:        detectAgent(tool, inputMap),
		Detail:       inputSummaryForDetail(inputMap),
		Edit:         extractToolEdit(tool, inputMap, ""),
		Exec:         extractToolExec(tool, inputMap, "", nil, 0, true),
		Locations:    extractToolLocations(tool, inputMap),
	})}
}

// trackClaudeToolStart records a tool_use block for its later result event.
func (d *LineDecoder) trackClaudeToolStart(taskID string, tool claudeTrackedTool) {
	if taskID == "" {
		return
	}
	if d.claudeTools == nil {
		d.claudeTools = make(map[string]claudeTrackedTool)
	}
	if _, ok := d.claudeTools[taskID]; ok {
		return
	}
	d.claudeTools[taskID] = tool
}

// claudeUsageEvent emits the context-update event of a usage-bearing line.
func claudeUsageEvent(wire *claudeWireLine, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	tokRaw := pickFirstNonEmptyRaw(wire.Event.Usage, wire.Usage, wire.Tokens)
	if len(tokRaw) == 0 && wire.Event.Message != nil {
		tokRaw = wire.Event.Message.Usage
	}
	if wire.Message != nil && len(wire.Message.Usage) > 0 {
		tokRaw = wire.Message.Usage
	}
	if len(tokRaw) == 0 {
		return nil
	}
	var usageEv PatchEvent
	if !applyUsageToPatchEvent(&usageEv, tokRaw, 0) {
		return nil
	}
	if usageEv.TokensIn == 0 && usageEv.TokensOut == 0 && usageEv.ContextTokens == 0 {
		return nil
	}
	return []PatchEvent{withSession(PatchEvent{
		Kind:                 EventKindActivity,
		Status:               "progress",
		Title:                "Context update",
		Detail:               formatTokensDetail(tokRaw),
		TokensIn:             usageEv.TokensIn,
		TokensOut:            usageEv.TokensOut,
		ContextTokens:        usageEv.ContextTokens,
		ReasoningTokens:      usageEv.ReasoningTokens,
		CacheReadTokens:      usageEv.CacheReadTokens,
		CacheWriteTokens:     usageEv.CacheWriteTokens,
		PromptCacheTTLMS:     usageEv.PromptCacheTTLMS,
		PromptCacheExpiresAt: usageEv.PromptCacheExpiresAt,
		AutoCompactThreshold: claudeAutoCompactThreshold("", 0),
		CostUSD:              usageEv.CostUSD,
	})}
}

// claudeBlockDeltaEvent emits the event of one content_block_delta.
func (d *LineDecoder) claudeBlockDeltaEvent(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	if wire.Event.Delta == nil {
		return nil
	}
	delta := wire.Event.Delta
	switch strings.ToLower(strings.TrimSpace(delta.Type)) {
	case "text_delta":
		if delta.Text == "" {
			return nil
		}
		d.sawClaudeStreamText = true
		return d.textPatches(delta.Text, withSession)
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
			parentTaskID := strings.TrimSpace(wire.ParentToolUseID)
			out = append(out, d.decodeClaudeToolUseBlockWithParent(block, parentTaskID, withSession)...)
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

func (d *LineDecoder) decodeClaudeToolUseBlockWithParent(
	block claudeContentBlock, parentTaskID string, withSession func(PatchEvent) PatchEvent,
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
		if existing, ok := d.claudeTools[block.ID]; ok && strings.TrimSpace(existing.name) != "" {
			// Early content_block_start already emitted; refresh with full input.
			existing.inputRaw = block.Input
			existing.inputSummary = inputSummary
			existing.title = title
			existing.agent = agent
			if strings.TrimSpace(parentTaskID) != "" {
				existing.parentTaskID = strings.TrimSpace(parentTaskID)
			}
			d.claudeTools[block.ID] = existing
			return nil
		}
		d.claudeTools[block.ID] = claudeTrackedTool{
			name:         name,
			inputRaw:     block.Input,
			inputSummary: inputSummary,
			title:        title,
			agent:        agent,
			parentTaskID: strings.TrimSpace(parentTaskID),
			startedAt:    time.Now(),
		}
	}
	out := []PatchEvent{withSession(PatchEvent{
		Kind:         EventKindToolStart,
		Tool:         tool,
		ToolKind:     classifyToolKind(tool),
		Title:        title,
		TaskID:       block.ID,
		ParentTaskID: strings.TrimSpace(parentTaskID),
		Agent:        agent,
		Detail:       inputSummary,
		Edit:         extractToolEdit(tool, inputMap, ""),
		Exec:         extractToolExec(tool, inputMap, "", nil, 0, true),
		Locations:    extractToolLocations(tool, inputMap),
	})}
	out = append(out, todosFocusEvents(tool, inputMap, withSession, block.ID)...)
	return out
}

func (d *LineDecoder) decodeClaudeUserMessage(
	wire *claudeWireLine, withSession func(PatchEvent) PatchEvent,
) []PatchEvent {
	d.resetCursorPartial()
	if wire.Message == nil || len(wire.Message.Content) == 0 {
		return nil
	}
	parentTaskID := strings.TrimSpace(wire.ParentToolUseID)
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
		durationMS := 0
		if !tracked.startedAt.IsZero() {
			durationMS = int(time.Since(tracked.startedAt).Milliseconds())
			if durationMS < 0 {
				durationMS = 0
			}
		}
		effectiveParent := firstNonEmpty(parentTaskID, tracked.parentTaskID)
		trackedInputMap := parseInputMap(tracked.inputRaw)
		if block.IsError {
			errMsg := firstNonEmpty(outputStr, "tool "+tool+" failed")
			out = append(out, withSession(PatchEvent{
				Kind:         EventKindError,
				Status:       "error",
				Title:        title,
				Detail:       truncateRunes(combineToolDetail(tracked.inputSummary, "", errMsg), 1400),
				Tool:         tool,
				ToolKind:     classifyToolKind(tool),
				TaskID:       block.ToolUseID,
				ParentTaskID: effectiveParent,
				Agent:        tracked.agent,
				DurationMS:   durationMS,
				Exec:         extractToolExec(tool, trackedInputMap, outputStr, nil, durationMS, false),
				Locations:    extractToolLocations(tool, trackedInputMap),
			}))
			continue
		}
		spec := completedToolSpec{
			tool:         tool,
			rawName:      rawName,
			title:        title,
			taskID:       block.ToolUseID,
			agent:        tracked.agent,
			detail:       detail,
			inputSummary: tracked.inputSummary,
			inputRaw:     tracked.inputRaw,
			durationMS:   durationMS,
			output:       outputStr,
		}
		completed := finalizeCompletedToolEvent(spec, withSession)
		if effectiveParent != "" {
			for i := range completed {
				if completed[i].Kind == EventKindToolEnd || completed[i].Kind == EventKindError {
					if strings.TrimSpace(completed[i].ParentTaskID) == "" {
						completed[i].ParentTaskID = effectiveParent
					}
				}
			}
		}
		out = append(out, completed...)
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
	toolLower := strings.ToLower(strings.TrimSpace(toolName))
	editEv := extractToolEdit(toolLower, inputMap, "")
	var command string
	if execEv := extractToolExec(toolLower, inputMap, "", nil, 0, false); execEv != nil {
		command = strings.TrimSpace(execEv.Command)
	}
	if command == "" {
		command = strings.TrimSpace(getFirstStringCaseVaried(inputMap,
			"command", "cmd", "CommandLine", "command_line", "script"))
	}
	perm := &PermissionRequest{
		Edit:      editEv,
		ID:        reqID,
		SessionID: localSessionID,
		Action:    firstNonEmpty(toolName, "tool"),
		Command:   command,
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
		evs[0].PromptCacheTTLMS = usage.PromptCacheTTLMS
		evs[0].PromptCacheExpiresAt = usage.PromptCacheExpiresAt
		evs[0].AutoCompactThreshold = usage.AutoCompactThreshold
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
	usageEv.AutoCompactThreshold = claudeAutoCompactThreshold("", 0)
	tokDetail := formatClaudeTokensDetail(tokRaw)
	if wire.IsError {
		detail := firstNonEmpty(strings.TrimSpace(wire.Result), strings.Join(wire.Errors, "; "), "claude run failed")
		return []PatchEvent{withSession(PatchEvent{
			Kind:                 EventKindError,
			Status:               "error",
			Title:                "Agent error",
			Detail:               detail,
			TokensIn:             usageEv.TokensIn,
			TokensOut:            usageEv.TokensOut,
			ContextTokens:        usageEv.ContextTokens,
			ReasoningTokens:      usageEv.ReasoningTokens,
			CacheReadTokens:      usageEv.CacheReadTokens,
			CacheWriteTokens:     usageEv.CacheWriteTokens,
			PromptCacheTTLMS:     usageEv.PromptCacheTTLMS,
			PromptCacheExpiresAt: usageEv.PromptCacheExpiresAt,
			AutoCompactThreshold: usageEv.AutoCompactThreshold,
			CostUSD:              usageEv.CostUSD,
		})}
	}
	var out []PatchEvent
	if !d.sawClaudeStreamText && !d.sawClaudeAssistantText && strings.TrimSpace(wire.Result) == "" {
		// A turn can stop right after Claude denied its tool calls, leaving no
		// text and no error flag. Surface the denials instead of staying silent.
		if detail := claudePermissionDenialDetail(wire.PermissionDenials); detail != "" {
			return []PatchEvent{withSession(PatchEvent{
				Kind:                 EventKindError,
				Status:               "error",
				Title:                "Agent error",
				Detail:               detail,
				TokensIn:             usageEv.TokensIn,
				TokensOut:            usageEv.TokensOut,
				ContextTokens:        usageEv.ContextTokens,
				ReasoningTokens:      usageEv.ReasoningTokens,
				CacheReadTokens:      usageEv.CacheReadTokens,
				CacheWriteTokens:     usageEv.CacheWriteTokens,
				PromptCacheTTLMS:     usageEv.PromptCacheTTLMS,
				PromptCacheExpiresAt: usageEv.PromptCacheExpiresAt,
				AutoCompactThreshold: usageEv.AutoCompactThreshold,
				CostUSD:              usageEv.CostUSD,
			})}
		}
	}
	if !d.sawClaudeStreamText && !d.sawClaudeAssistantText {
		if evs, done := claudeFallbackTextEvents(wire.Result, usageEv, withSession); done {
			return evs
		} else {
			out = append(out, evs...)
		}
	}
	if usageEv.TokensIn > 0 || usageEv.TokensOut > 0 || usageEv.CostUSD > 0 {
		out = append(out, withSession(PatchEvent{
			Kind:                 EventKindActivity,
			Status:               "finish",
			Title:                "Step finished",
			Detail:               tokDetail,
			TokensIn:             usageEv.TokensIn,
			TokensOut:            usageEv.TokensOut,
			ContextTokens:        usageEv.ContextTokens,
			ReasoningTokens:      usageEv.ReasoningTokens,
			CacheReadTokens:      usageEv.CacheReadTokens,
			CacheWriteTokens:     usageEv.CacheWriteTokens,
			PromptCacheTTLMS:     usageEv.PromptCacheTTLMS,
			PromptCacheExpiresAt: usageEv.PromptCacheExpiresAt,
			AutoCompactThreshold: usageEv.AutoCompactThreshold,
			CostUSD:              usageEv.CostUSD,
		}))
	}
	return out
}

// claudePermissionDenialDetail renders denied tool names for an error detail,
// or "" when there is nothing to report.
func claudePermissionDenialDetail(denials []claudePermissionDenial) string {
	var names []string
	for _, denial := range denials {
		if name := strings.TrimSpace(denial.ToolName); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Claude blocked tool calls: " + strings.Join(names, ", ")
}

func formatClaudeTokensDetail(raw json.RawMessage) string {
	return formatTokensDetail(raw)
}
