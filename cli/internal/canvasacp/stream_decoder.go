package canvasacp

import (
	"encoding/json"
	"strings"
)

// LineDecoder buffers partial stdout lines for streaming parses (every ACP).
// Provider is the ACP backend being decoded; cursor-agent and antigravity reuse
// wire shapes handled by the Claude decoder, so it decides provider-specific
// labels (e.g. the session-start title).
type LineDecoder struct {
	claudeTools           map[string]claudeTrackedTool
	Provider              Provider
	buf                   strings.Builder
	cursorPartialBuf      strings.Builder
	cursorPartialThinkBuf strings.Builder
	// antigravityOpenSteps maps an index-less step key to its task id until the
	// step terminates; antigravityThinking holds thinking rows still open.
	antigravityOpenSteps   map[string]string
	antigravityThinking    map[string]bool
	antigravityNextTask    int
	sawAntigravityText     bool
	sawAntigravityUsage    bool
	sawClaudeStreamText    bool
	sawClaudeStreamThink   bool
	sawClaudeAssistantText bool
	sawCursorPartialText   bool
	sawCursorPartialThink  bool
}

func (d *LineDecoder) resetCursorPartial() {
	d.sawCursorPartialText = false
	d.cursorPartialBuf.Reset()
	d.sawCursorPartialThink = false
	d.cursorPartialThinkBuf.Reset()
}

// sessionStartTitle labels the activity row for a stream init line. The wire
// format is Claude stream-json even for cursor, so without the provider a
// cursor session would be labeled "Claude Code session".
func (d *LineDecoder) sessionStartTitle() string {
	switch d.Provider {
	case ProviderCursor:
		return "Cursor session"
	case ProviderAntigravity:
		return "Antigravity session"
	case ProviderOpenCode, ProviderClaude, ProviderACP:
		return "Claude Code session"
	default:
		return "Claude Code session"
	}
}

// Push appends a stdout chunk and returns PatchEvents for complete lines.
func (d *LineDecoder) Push(chunk string) []PatchEvent {
	if chunk == "" {
		return nil
	}
	d.buf.WriteString(chunk)
	s := d.buf.String()
	lastNL := strings.LastIndex(s, "\n")
	if lastNL < 0 {
		return nil
	}
	complete := s[:lastNL]
	rest := s[lastNL+1:]
	d.buf.Reset()
	d.buf.WriteString(rest)
	return d.parseLines(complete)
}

// Flush parses any remaining bytes in the buffer.
func (d *LineDecoder) Flush() []PatchEvent {
	remaining := strings.TrimSpace(d.buf.String())
	d.buf.Reset()
	if remaining == "" {
		return nil
	}
	return d.parseLine(remaining)
}

func parseStdoutLines(block string) []PatchEvent {
	var d LineDecoder
	return d.parseLines(block)
}

func (d *LineDecoder) parseLines(block string) []PatchEvent {
	var out []PatchEvent
	for _, line := range strings.Split(block, "\n") {
		if evs := d.parseLine(line); len(evs) > 0 {
			out = append(out, evs...)
		}
	}
	return out
}

func (d *LineDecoder) parseLine(line string) []PatchEvent {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	raw := []byte(line)
	var ev PatchEvent
	if err := json.Unmarshal(raw, &ev); err == nil {
		if err := ev.Validate(); err == nil {
			return []PatchEvent{ev}
		}
	}
	if isKnownClaudeLineType(raw) {
		return d.decodeClaudeStreamLine(raw)
	}
	if evs := decodeStreamProtocolLine(raw); len(evs) > 0 {
		for _, ev := range evs {
			if ev.Kind == EventKindToolStart || ev.Kind == EventKindToolEnd {
				d.resetCursorPartial()
				break
			}
		}
		return evs
	}
	if evs := d.decodeAntigravityStreamLine(raw); len(evs) > 0 {
		return evs
	}
	if text, ok := openCodeTextLine(raw); ok {
		return textOrNestedPatches(text)
	}
	if reply, ok := replyField(raw); ok && !suppressReplyOnProtocolLine(raw) {
		return textOrNestedPatches(reply)
	}
	if isProtocolNoise(line) || isAntigravityProtocolNoise(raw) ||
		strings.HasPrefix(line, "{") || strings.HasPrefix(line, "[") {
		return nil
	}
	return []PatchEvent{{Kind: EventKindText, Reply: line}}
}

func isAntigravityProtocolNoise(raw []byte) bool {
	var wire struct {
		Event string `json:"event"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return false
	}
	return strings.TrimSpace(wire.Event) != ""
}

func textOrNestedPatches(text string) []PatchEvent {
	if nested, ok := parseNestedPatchArray(text); ok {
		return nested
	}
	return []PatchEvent{{Kind: EventKindText, Reply: text}}
}

func canvasBoardDirtyTool(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimPrefix(n, "mcp__fabrik__")
	n = strings.TrimPrefix(n, "fabrik_")
	n = strings.TrimPrefix(n, "tools.fabrik.")
	switch n {
	case "canvas_patch", "canvas_think", "canvas_promote", "canvas_decide", "canvas_autolink", "canvas_queue":
		return true
	default:
		return false
	}
}

func canvasBoardDirtyToolCall(name, input string) bool {
	if canvasBoardDirtyTool(name) {
		return true
	}
	if strings.ToLower(strings.TrimSpace(name)) != "execute" {
		return false
	}
	low := strings.ToLower(input)
	for _, marker := range []string{
		"canvas_patch", "canvas_think", "canvas_promote", "canvas_decide", "canvas_autolink", "canvas_queue",
		"tools.fabrik.canvas_patch", "mcp__fabrik__canvas_patch",
	} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

// streamProtocolWire captures the overlapping fields across opencode and cursor
// streaming protocol lines so protocol/tool decoders share one layout.
type streamProtocolWire struct {
	Error struct {
		Message string `json:"message"`
		Data    struct {
			Message string `json:"message"`
		} `json:"data"`
	} `json:"error"`
	ProviderSessionID string `json:"provider_session_id"`
	CallID            string `json:"call_id"`
	Text              string `json:"text"`
	Result            string `json:"result"`
	Reason            string `json:"reason"`
	StopReason        string `json:"stop_reason"`
	StopReasonCamel   string `json:"stopReason"`
	Subtype           string `json:"subtype"`
	ID                string `json:"id"`
	SessionID         string `json:"session_id"`
	Type              string `json:"type"`
	Name              string `json:"name"`
	ToolCall          struct {
		Name        string          `json:"name"`
		CallID      string          `json:"call_id"`
		CallIDCamel string          `json:"callID"`
		ID          string          `json:"id"`
		Args        json.RawMessage `json:"args"`
		Input       json.RawMessage `json:"input"`
		Arguments   json.RawMessage `json:"arguments"`
	} `json:"tool_call"`
	Message struct {
		Content []assistantContentBlock `json:"content"`
	} `json:"message"`
	Args      json.RawMessage `json:"args"`
	Input     json.RawMessage `json:"input"`
	Arguments json.RawMessage `json:"arguments"`
	Output    json.RawMessage `json:"output"`
	Tokens    json.RawMessage `json:"tokens"`
	Usage     json.RawMessage `json:"usage"`
	Reasoning json.RawMessage `json:"reasoning"`
	Delta     json.RawMessage `json:"delta"`
	Part      struct {
		Reason     string `json:"reason"`
		StopReason string `json:"stop_reason"`
		CallIDSn   string `json:"call_id"`
		Type       string `json:"type"`
		Text       string `json:"text"`
		ReasonAlt  string `json:"stopReason"`
		CallID     string `json:"callID"`
		Tool       string `json:"tool"`
		ID         string `json:"id"`
		State      struct {
			Status   string `json:"status"`
			Title    string `json:"title"`
			Error    string `json:"error"`
			Metadata struct {
				Title       string          `json:"title"`
				SessionID   string          `json:"sessionId"`
				SessionIDSn string          `json:"session_id"`
				Summary     string          `json:"summary"`
				Diff        json.RawMessage `json:"diff"`
				FileDiff    json.RawMessage `json:"filediff"`
				FileDiffAlt json.RawMessage `json:"file_diff"`
				Exit        json.RawMessage `json:"exit"`
				ExitCode    json.RawMessage `json:"exitCode"`
				ExitCodeSn  json.RawMessage `json:"exit_code"`
				Extra       json.RawMessage `json:"-"`
			} `json:"metadata"`
			Time struct {
				Start json.RawMessage `json:"start"`
				End   json.RawMessage `json:"end"`
			} `json:"time"`
			Input  json.RawMessage `json:"input"`
			Output json.RawMessage `json:"output"`
		} `json:"state"`
		Reasoning json.RawMessage `json:"reasoning"`
		Thinking  json.RawMessage `json:"thinking"`
		Delta     json.RawMessage `json:"delta"`
		Tokens    json.RawMessage `json:"tokens"`
		Cost      float64         `json:"cost"`
	} `json:"part"`
	Cost    float64 `json:"cost"`
	IsError bool    `json:"is_error"`
}

type assistantContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  json.RawMessage `json:"thinking"`
	Reasoning json.RawMessage `json:"reasoning"`
	Delta     json.RawMessage `json:"delta"`
}

func (w *streamProtocolWire) partOrTopTaskID() string {
	return firstNonEmpty(w.Part.ID, w.Part.CallID, w.Part.CallIDSn, w.ID, w.CallID)
}

func decodeStreamProtocolLine(raw []byte) []PatchEvent {
	var wire streamProtocolWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	typ := strings.TrimSpace(wire.Type)
	if typ == "" {
		return nil
	}
	withSession := func(ev PatchEvent) PatchEvent {
		if sid := firstNonEmpty(wire.ProviderSessionID, wire.SessionID); sid != "" {
			ev.ProviderSessionID = sid
		}
		return ev
	}
	switch strings.ToLower(typ) {
	case "error":
		msg := decodeProtocolErrorMessage(raw)
		if msg == "" {
			return nil
		}
		return []PatchEvent{withSession(PatchEvent{
			Kind: EventKindError, Status: "error", Title: "Agent error", Detail: msg,
		})}
	case "text":
		text, ok := openCodeTextLine(raw)
		if !ok || text == "" {
			return nil
		}
		out := textOrNestedPatches(text)
		for i := range out {
			out[i].Kind = EventKindText
			if out[i].ProviderSessionID == "" {
				out[i] = withSession(out[i])
			}
		}
		return out
	case "thinking", "reasoning":
		detail := extractThinkingDetail(
			raw, wire.Part.Text, wire.Text, wire.Part.Delta, wire.Delta,
			wire.Part.Reasoning, wire.Reasoning, wire.Part.Thinking,
		)
		if strings.TrimSpace(detail) == "" {
			return nil
		}
		return []PatchEvent{withSession(PatchEvent{Kind: EventKindThinking, Detail: detail})}
	case "assistant":
		return decodeAssistantContent(raw, withSession)
	case "tool_use":
		return decodeOpenCodeToolUse(raw, withSession)
	case "tool_call":
		return decodeGenericToolCall(raw, withSession)
	case "tool_result":
		return decodeGenericToolResult(raw, withSession)
	case "result", "turn.completed":
		return decodeProtocolResult(&wire, withSession)
	case "step_start":
		return []PatchEvent{withSession(PatchEvent{
			Kind: EventKindActivity, Title: "step", Status: "start", TaskID: wire.partOrTopTaskID(),
		})}
	case "step_finish":
		return decodeProtocolStepFinish(&wire, withSession)
	default:
		return nil
	}
}
