package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// JSON-RPC 2.0 envelope for the generic ACP stdio adapter
// (agentclientprotocol.com).
type acpRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *acpRPCError    `json:"error,omitempty"`
}

type acpRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// ACP method constants.
const (
	acpMethodInitialize          = "initialize"
	acpMethodSessionNew          = "session/new"
	acpMethodSessionLoad         = "session/load"
	acpMethodSessionPrompt       = "session/prompt"
	acpMethodSessionCancel       = "session/cancel"
	acpMethodSessionUpdate       = "session/update"
	acpMethodRequestPermission   = "session/request_permission"
	acpMethodFSRead              = "fs/read_text_file"
	acpMethodFSWrite             = "fs/write_text_file"
	acpMethodTerminalCreate      = "terminal/create"
	acpMethodTerminalOutput      = "terminal/output"
	acpMethodTerminalWait        = "terminal/wait_for_exit"
	acpMethodTerminalKill        = "terminal/kill"
	acpMethodTerminalRelease     = "terminal/release"
	acpMethodSessionSetMode      = "session/set_mode"
	acpMethodSessionSetModel     = "session/set_model"
	acpRPCVersion                = "2.0"
	acpProtocolVersion           = "0.1.0"
	acpReadOnlyErrorCode         = -32001
)

// acpContentBlock is one block inside a tool_call content array.
type acpContentBlock struct {
	Type       string          `json:"type"`
	Path       string          `json:"path,omitempty"`
	OldText    string          `json:"oldText,omitempty"`
	OldTextAlt string          `json:"old_text,omitempty"`
	NewText    string          `json:"newText,omitempty"`
	NewTextAlt string          `json:"new_text,omitempty"`
	Text       string          `json:"text,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"`
	TerminalID string          `json:"terminalId,omitempty"`
	TerminalIDAlt string       `json:"terminal_id,omitempty"`
}

// acpToolCall mirrors the session/update tool_call payload.
type acpToolCall struct {
	ToolCallID string             `json:"toolCallId"`
	ToolCallIDAlt string          `json:"tool_call_id,omitempty"`
	Title      string             `json:"title,omitempty"`
	Kind       string             `json:"kind,omitempty"`
	Status     string             `json:"status,omitempty"`
	RawInput   json.RawMessage    `json:"rawInput,omitempty"`
	RawInputAlt json.RawMessage   `json:"raw_input,omitempty"`
	RawOutput  json.RawMessage    `json:"rawOutput,omitempty"`
	RawOutputAlt json.RawMessage  `json:"raw_output,omitempty"`
	Locations  []acpToolLocation  `json:"locations,omitempty"`
	Content    []acpContentBlock  `json:"content,omitempty"`
}

type acpToolLocation struct {
	Path string `json:"path"`
	Line *int   `json:"line,omitempty"`
	LineAlt *int `json:"line_number,omitempty"`
}

// acpPlanEntry is one entry in a plan update.
type acpPlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority,omitempty"`
	Status   string `json:"status,omitempty"`
}

// acpSessionUpdate is the decoded `update` object of a session/update notification.
type acpSessionUpdate struct {
	SessionUpdate  string           `json:"sessionUpdate"`
	SessionUpdateAlt string         `json:"session_update,omitempty"`
	// agent_message_chunk / agent_thought_chunk
	Content *acpUpdateContent `json:"content,omitempty"`
	// tool_call / tool_call_update
	ToolCall *acpToolCall `json:"toolCall,omitempty"`
	// plan
	Entries []acpPlanEntry `json:"entries,omitempty"`
	// current_mode_update
	ModeID string `json:"modeId,omitempty"`
	ModeIDAlt string `json:"mode_id,omitempty"`
	// available_commands_update
	Commands []json.RawMessage `json:"availableCommands,omitempty"`
	CommandsAlt []json.RawMessage `json:"available_commands,omitempty"`
}

type acpUpdateContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// acpPermissionOption is one option in session/request_permission.
type acpPermissionOption struct {
	OptionID string `json:"optionId"`
	OptionIDAlt string `json:"option_id,omitempty"`
	Name     string `json:"name"`
	Kind     string `json:"kind,omitempty"`
}

func (o acpPermissionOption) id() string {
	if s := strings.TrimSpace(o.OptionID); s != "" {
		return s
	}
	return strings.TrimSpace(o.OptionIDAlt)
}

// acpPermissionParams decodes session/request_permission params.
type acpPermissionParams struct {
	SessionID string              `json:"sessionId"`
	SessionIDAlt string           `json:"session_id,omitempty"`
	ToolCall  *acpToolCall        `json:"toolCall,omitempty"`
	ToolCallAlt *acpToolCall      `json:"tool_call,omitempty"`
	Options   []acpPermissionOption `json:"options,omitempty"`
}

func (p *acpPermissionParams) sessionID() string {
	if s := strings.TrimSpace(p.SessionID); s != "" {
		return s
	}
	return strings.TrimSpace(p.SessionIDAlt)
}

func (p *acpPermissionParams) call() *acpToolCall {
	if p.ToolCall != nil {
		return p.ToolCall
	}
	return p.ToolCallAlt
}

func acpNorm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func acpUpdateKind(u *acpSessionUpdate) string {
	if s := acpNorm(u.SessionUpdate); s != "" {
		return s
	}
	return acpNorm(u.SessionUpdateAlt)
}

// decodeACPSessionUpdate converts one session/update `update` object into PatchEvents.
// terminalSnapshot resolves terminalId -> *ToolExecEvent for terminal content blocks.
func decodeACPSessionUpdate(update json.RawMessage, terminalSnapshot func(string) *ToolExecEvent) []PatchEvent {
	var u acpSessionUpdate
	if err := json.Unmarshal(update, &u); err != nil {
		return nil
	}
	switch acpUpdateKind(&u) {
	case "agent_message_chunk":
		text := ""
		if u.Content != nil {
			text = strings.TrimSpace(u.Content.Text)
		}
		if text == "" {
			// Fallback: content may be inline {text} at update level.
			var aux struct {
				Text string `json:"text"`
			}
			if jerr := json.Unmarshal(update, &aux); jerr == nil {
				text = strings.TrimSpace(aux.Text)
			}
		}
		if text == "" {
			return nil
		}
		return []PatchEvent{{Kind: EventKindText, Reply: text}}
	case "agent_thought_chunk":
		text := ""
		if u.Content != nil {
			text = strings.TrimSpace(u.Content.Text)
		}
		if text == "" {
			var aux struct {
				Text string `json:"text"`
			}
			if jerr := json.Unmarshal(update, &aux); jerr == nil {
				text = strings.TrimSpace(aux.Text)
			}
		}
		if text == "" {
			return nil
		}
		return []PatchEvent{{Kind: EventKindThinking, Detail: text}}
	case "tool_call", "tool_call_update":
		if u.ToolCall == nil {
			return nil
		}
		return decodeACPToolCall(u.ToolCall, terminalSnapshot)
	case "plan":
		todos := make([]TodoItem, 0, len(u.Entries))
		for i, e := range u.Entries {
			content := strings.TrimSpace(e.Content)
			if content == "" {
				continue
			}
			status, cancelled := acpPlanStatus(e.Status)
			todos = append(todos, TodoItem{
				ID:       fmt.Sprintf("plan-%d", i+1),
				Content:  content,
				Status:   status,
				Priority: strings.TrimSpace(e.Priority),
				Cancelled: cancelled,
			})
		}
		if len(todos) == 0 {
			return nil
		}
		return []PatchEvent{{Kind: EventKindTodos, Title: "Plan updated", Status: "updated", Todos: todos}}
	case "current_mode_update", "current_mode":
		mode := strings.TrimSpace(u.ModeID)
		if mode == "" {
			mode = strings.TrimSpace(u.ModeIDAlt)
		}
		if mode == "" {
			// Fallback: modeId nested under mode object.
			var aux struct {
				Mode struct {
					ID string `json:"id"`
				} `json:"mode"`
				CurrentModeID string `json:"currentModeId"`
			}
			if jerr := json.Unmarshal(update, &aux); jerr == nil {
				mode = strings.TrimSpace(aux.Mode.ID)
				if mode == "" {
					mode = strings.TrimSpace(aux.CurrentModeID)
				}
			}
		}
		if mode == "" {
			return nil
		}
		return []PatchEvent{{Kind: EventKindFocus, Title: "Mode: " + mode, Status: "updated", Detail: mode}}
	case "available_commands_update", "available_commands":
		cmds := u.Commands
		if len(cmds) == 0 {
			cmds = u.CommandsAlt
		}
		if len(cmds) == 0 {
			return nil
		}
		return []PatchEvent{{Kind: EventKindActivity, Status: "info", Title: "Commands updated", Detail: fmt.Sprintf("%d commands available", len(cmds))}}
	default:
		return nil
	}
}

func acpPlanStatus(s string) (string, bool) {
	switch acpNorm(s) {
	case "completed", "complete", "done", "finished", "success":
		return "completed", false
	case "in_progress", "in-progress", "inprogress", "active", "running", "doing":
		return "in_progress", false
	case "cancelled", "canceled", "skipped", "removed":
		return "completed", true
	default:
		return "pending", false
	}
}

// decodeACPToolCall converts a tool_call payload into start/end/error PatchEvents.
func decodeACPToolCall(tc *acpToolCall, terminalSnapshot func(string) *ToolExecEvent) []PatchEvent {
	toolID := strings.TrimSpace(tc.ToolCallID)
	if toolID == "" {
		toolID = strings.TrimSpace(tc.ToolCallIDAlt)
	}
	title := strings.TrimSpace(tc.Title)
	kind := acpNorm(tc.Kind)
	if kind == "" {
		kind = ToolKindOther
	} else {
		kind = normalizeACPToolKind(kind)
	}
	toolName := acpToolNameForKind(kind, title)
	status := acpNorm(tc.Status)
	taskID := toolID
	if taskID == "" {
		taskID = strings.TrimSpace(title)
	}

	// Locations: [{path, line}].
	var locs []ToolLocation
	for _, l := range tc.Locations {
		p := strings.TrimSpace(l.Path)
		if p == "" {
			continue
		}
		line := 0
		if l.Line != nil {
			line = *l.Line
		} else if l.LineAlt != nil {
			line = *l.LineAlt
		}
		entry := ToolLocation{Path: p}
		if line > 0 {
			entry.StartLine = line
		}
		locs = append(locs, entry)
	}

	// Content blocks.
	var edit *ToolEditEvent
	var artifact *ArtifactEvent
	var execEv *ToolExecEvent
	var snippets []string
	for _, b := range tc.Content {
		t := acpNorm(b.Type)
		switch t {
		case "diff":
			path := strings.TrimSpace(b.Path)
			oldText := b.OldText
			if oldText == "" {
				oldText = b.OldTextAlt
			}
			newText := b.NewText
			if newText == "" {
				newText = b.NewTextAlt
			}
			diff, adds, dels := buildUnifiedDiff(path, oldText, newText, 1)
			ev := &ToolEditEvent{Path: path, Operation: "update", Adds: adds, Dels: dels}
			trunc := false
			if c, cut := capStructuredString(diff); cut {
				diff = c
				trunc = true
			}
			ev.Diff = diff
			if oldText != "" {
				if c, cut := capStructuredString(oldText); cut {
					oldText = c
					trunc = true
				}
				ev.OldText = oldText
			}
			if newText != "" {
				if c, cut := capStructuredString(newText); cut {
					newText = c
					trunc = true
				}
				ev.NewText = newText
			}
			ev.Truncated = trunc
			if path == "" && strings.TrimSpace(diff) == "" {
				continue
			}
			edit = ev
			if status == "completed" || status == "complete" || status == "done" || status == "success" {
				artifact = &ArtifactEvent{Path: path, Operation: "update", Title: title}
				if strings.TrimSpace(title) != "" {
					artifact.Title = title
				}
			}
		case "terminal":
			termID := strings.TrimSpace(b.TerminalID)
			if termID == "" {
				termID = strings.TrimSpace(b.TerminalIDAlt)
			}
			if termID != "" && terminalSnapshot != nil {
				if snap := terminalSnapshot(termID); snap != nil {
					execEv = snap
				}
			}
		case "content":
			s := ""
			if len(b.Content) > 0 {
				s = strings.TrimSpace(rawToDisplayString(b.Content))
			}
			if s == "" {
				s = strings.TrimSpace(b.Text)
			}
			if s != "" {
				snippets = append(snippets, outputSnippetString(s))
			}
		}
	}

	// Fallbacks from rawInput/rawOutput when structured content is absent.
	rawIn := tc.RawInput
	if len(rawIn) == 0 {
		rawIn = tc.RawInputAlt
	}
	rawOut := tc.RawOutput
	if len(rawOut) == 0 {
		rawOut = tc.RawOutputAlt
	}
	inputMap := parseInputMap(rawIn)
	if len(locs) == 0 {
		locs = extractToolLocations(toolName, inputMap)
	}
	if edit == nil {
		edit = extractToolEdit(toolName, inputMap, "")
	}
	if execEv == nil {
		outStr := strings.TrimSpace(rawToDisplayString(rawOut))
		if outStr == "" && len(snippets) > 0 {
			outStr = strings.Join(snippets, "\n")
		}
		execEv = extractToolExec(toolName, inputMap, outputSnippetString(outStr), nil, 0, status == "pending" || status == "in_progress" || status == "in-progress")
	}
	if todos, ok := extractTodosFromTool(toolName, inputMap); ok && len(todos) > 0 {
		// Surface todos alongside tool events via a second event below.
		_ = todos
	}

	detail := strings.Join(snippets, "\n")
	if detail == "" {
		detail = strings.TrimSpace(inputSummaryForDetail(inputMap))
		if outStr := strings.TrimSpace(rawToDisplayString(rawOut)); outStr != "" && detail != "" {
			if !strings.Contains(detail, truncateRunes(outStr, 200)) {
				detail += "\n" + outputSnippetString(outStr)
			}
		} else if outStr != "" {
			detail = outputSnippetString(outStr)
		}
	}
	if len([]rune(detail)) > 1400 {
		detail = truncateRunes(detail, 1400)
	}

	toolKind := classifyToolKind(toolName)
	if toolKind == ToolKindOther && kind != "" {
		toolKind = kind
	}

	switch status {
	case "completed", "complete", "done", "success":
		ev := PatchEvent{
			Kind: EventKindToolEnd, Tool: toolName, ToolKind: toolKind,
			Title: title, Status: "done", TaskID: taskID,
			Detail: detail, Edit: edit, Exec: execEv, Locations: locs, Artifact: artifact,
		}
		if ev.Title == "" {
			ev.Title = toolName
		}
		// Surface todos as a companion event when the tool carries them.
		if todos, ok := extractTodosFromTool(toolName, inputMap); ok && len(todos) > 0 {
			return []PatchEvent{ev, {Kind: EventKindTodos, TaskID: taskID, Tool: toolName, Title: "Todos updated", Status: "updated", Todos: todos}}
		}
		return []PatchEvent{ev}
	case "failed", "failure", "error":
		errDetail := detail
		if errDetail == "" {
			errDetail = "tool " + toolName + " failed"
		}
		return []PatchEvent{{
			Kind: EventKindError, Status: "error", Tool: toolName, ToolKind: toolKind,
			Title: title, TaskID: taskID, Detail: truncateRunes(errDetail, 1400),
			Edit: edit, Exec: execEv, Locations: locs,
		}}
	default:
		// pending | in_progress -> ToolStart.
		st := status
		if st == "" {
			st = "running"
		}
		ev := PatchEvent{
			Kind: EventKindToolStart, Tool: toolName, ToolKind: toolKind,
			Title: title, Status: st, TaskID: taskID,
			Detail: detail, Edit: edit, Exec: execEv, Locations: locs,
		}
		if ev.Title == "" {
			ev.Title = toolName
		}
		out := []PatchEvent{ev}
		if todos, ok := extractTodosFromTool(toolName, inputMap); ok && len(todos) > 0 {
			out = append(out, PatchEvent{Kind: EventKindTodos, TaskID: taskID, Tool: toolName, Title: "Todos updated", Status: "updated", Todos: todos})
		}
		if focus, ok := extractFocusFromTool(toolName, inputMap); ok {
			out = append(out, PatchEvent{Kind: EventKindFocus, TaskID: taskID, Tool: toolName, Title: "Focus updated", Status: "updated", Detail: focus})
		}
		return out
	}
}

func normalizeACPToolKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "read":
		return ToolKindRead
	case "edit":
		return ToolKindEdit
	case "delete":
		return ToolKindDelete
	case "move":
		return ToolKindMove
	case "search":
		return ToolKindSearch
	case "execute":
		return ToolKindExecute
	case "fetch":
		return ToolKindFetch
	case "think":
		return ToolKindThink
	case "other":
		return ToolKindOther
	default:
		return ToolKindOther
	}
}

func acpToolNameForKind(kind, title string) string {
	switch kind {
	case ToolKindRead:
		return "read"
	case ToolKindEdit:
		return "edit"
	case ToolKindDelete:
		return "delete"
	case ToolKindMove:
		return "move"
	case ToolKindSearch:
		return "search"
	case ToolKindExecute:
		return "execute"
	case ToolKindFetch:
		return "fetch"
	case ToolKindThink:
		return "think"
	default:
		if t := strings.TrimSpace(title); t != "" {
			low := strings.ToLower(t)
			if strings.Contains(low, "read") {
				return "read"
			}
			if strings.Contains(low, "edit") || strings.Contains(low, "write") {
				return "edit"
			}
		}
		return "tool"
	}
}

// decodeACPPermission converts session/request_permission params into a PatchEvent
// plus the raw option list for ReplyPermission mapping.
func decodeACPPermission(raw json.RawMessage) (PatchEvent, string, []acpPermissionOption) {
	var p acpPermissionParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return PatchEvent{Kind: EventKindPermission, Status: "pending", Title: "Permission requested"}, "", nil
	}
	call := p.call()
	action := ""
	title := "Permission requested"
	var resources []string
	var edit *ToolEditEvent
	var command string
	msgID := ""
	if call != nil {
		msgID = strings.TrimSpace(call.ToolCallID)
		if msgID == "" {
			msgID = strings.TrimSpace(call.ToolCallIDAlt)
		}
		action = strings.TrimSpace(call.Title)
		if action == "" {
			action = acpNorm(call.Kind)
		}
		if action == "" {
			action = "tool"
		}
		title = action
		// Extract edit/command preview from structured content or rawInput fallback.
		for _, b := range call.Content {
			t := acpNorm(b.Type)
			switch t {
			case "diff":
				path := strings.TrimSpace(b.Path)
				oldText := b.OldText
				if oldText == "" {
					oldText = b.OldTextAlt
				}
				newText := b.NewText
				if newText == "" {
					newText = b.NewTextAlt
				}
				diff, adds, dels := buildUnifiedDiff(path, oldText, newText, 1)
				ev := &ToolEditEvent{Path: path, Operation: "update", Adds: adds, Dels: dels}
				trunc := false
				if c, cut := capStructuredString(diff); cut {
					diff = c
					trunc = true
				}
				ev.Diff = diff
				if oldText != "" {
					if c, cut := capStructuredString(oldText); cut {
						oldText = c
						trunc = true
					}
					ev.OldText = oldText
				}
				if newText != "" {
					if c, cut := capStructuredString(newText); cut {
						newText = c
						trunc = true
					}
					ev.NewText = newText
				}
				ev.Truncated = trunc
				edit = ev
				if path != "" {
					resources = append(resources, path)
				}
			case "terminal":
				// Terminal preview: surface terminal id as command placeholder.
				termID := strings.TrimSpace(b.TerminalID)
				if termID == "" {
					termID = strings.TrimSpace(b.TerminalIDAlt)
				}
				if command == "" && termID != "" {
					command = "terminal:" + termID
				}
			case "content":
				s := ""
				if len(b.Content) > 0 {
					s = strings.TrimSpace(rawToDisplayString(b.Content))
				}
				if s == "" {
					s = strings.TrimSpace(b.Text)
				}
				if s != "" && len(resources) < 8 {
					resources = append(resources, truncateRunes(s, 240))
				}
			}
		}
		rawIn := call.RawInput
		if len(rawIn) == 0 {
			rawIn = call.RawInputAlt
		}
		inputMap := parseInputMap(rawIn)
		if edit == nil {
			toolName := acpToolNameForKind(normalizeACPToolKind(call.Kind), call.Title)
			edit = extractToolEdit(toolName, inputMap, "")
		}
		if command == "" {
			toolName := acpToolNameForKind(normalizeACPToolKind(call.Kind), call.Title)
			if ex := extractToolExec(toolName, inputMap, strings.TrimSpace(rawToDisplayString(call.RawOutput)), nil, 0, true); ex != nil {
				command = strings.TrimSpace(ex.Command)
				if command == "" {
					command = strings.TrimSpace(ex.Output)
				}
			} else {
				command = strings.TrimSpace(getFirstStringCaseVaried(inputMap, "command", "cmd", "CommandLine", "command_line", "Command", "script"))
			}
		}
		if len(resources) == 0 {
			if locs := extractToolLocations(acpToolNameForKind(normalizeACPToolKind(call.Kind), call.Title), inputMap); len(locs) > 0 {
				for _, l := range locs {
					if strings.TrimSpace(l.Path) != "" {
						resources = append(resources, strings.TrimSpace(l.Path))
					}
				}
			}
		}
		if len(resources) == 0 {
			if path := strings.TrimSpace(getToolPath(inputMap)); path != "" {
				resources = append(resources, path)
			}
		}
	}
	sid := p.sessionID()
	ev := PatchEvent{
		Kind:   EventKindPermission,
		Status: "pending",
		Title:  title,
		Detail: action,
		Permission: &PermissionRequest{
			ID:        msgID,
			SessionID: sid,
			Action:    action,
			Resources: resources,
			Message:   title,
			Edit:      edit,
			Command:   command,
		},
		TaskID: msgID,
		Tool:   action,
	}
	return ev, sid, p.Options
}

// acpOutcomeForDecision maps a user decision to the ACP optionId/outcome payload.
func acpOutcomeForDecision(decision string, options []acpPermissionOption) (map[string]any, bool) {
	dec := acpNorm(decision)
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.ReplaceAll(s, "-", "_")
		s = strings.ReplaceAll(s, " ", "_")
		return s
	}
	byNorm := map[string]string{}
	for _, o := range options {
		id := strings.TrimSpace(o.id())
		if id == "" {
			id = strings.TrimSpace(o.Name)
		}
		if id == "" {
			continue
		}
		byNorm[norm(id)] = id
	}
	pick := func(candidates ...string) (string, bool) {
		for _, c := range candidates {
			if id, ok := byNorm[norm(c)]; ok {
				return id, true
			}
		}
		// Substring fallback: option containing the stem.
		for n, id := range byNorm {
			for _, c := range candidates {
				if strings.Contains(n, norm(c)) {
					return id, true
				}
			}
		}
		return "", false
	}
	switch dec {
	case "once", "allow", "allow_once", "allow-once", "yes":
		if id, ok := pick("allow_once", "allow-once", "allow once"); ok {
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": id}}, true
		}
		if len(options) > 0 {
			if id := strings.TrimSpace(options[0].id()); id != "" {
				return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": id}}, true
			}
		}
		return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": "allow_once"}}, true
	case "always", "allow_always", "allow-always":
		if id, ok := pick("allow_always", "allow-always", "allow always"); ok {
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": id}}, true
		}
		if len(options) > 0 {
			// Prefer an option whose name mentions always, else first.
			for _, o := range options {
				if strings.Contains(strings.ToLower(o.Name+" "+o.id()), "always") {
					return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": strings.TrimSpace(o.id())}}, true
				}
			}
			if id := strings.TrimSpace(options[0].id()); id != "" {
				return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": id}}, true
			}
		}
		return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": "allow_always"}}, true
	default:
		// reject / deny / cancel
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, true
	}
}
