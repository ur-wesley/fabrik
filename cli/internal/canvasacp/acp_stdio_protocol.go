package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// JSON-RPC 2.0 envelope for the generic ACP stdio adapter
// (agentclientprotocol.com).
type acpRPCMessage struct {
	Error   *acpRPCError    `json:"error,omitempty"`
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
}

type acpRPCError struct {
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
	Code    int             `json:"code"`
}

// ACP method constants.
const (
	acpMethodInitialize        = "initialize"
	acpMethodSessionNew        = "session/new"
	acpMethodSessionLoad       = "session/load"
	acpMethodSessionPrompt     = "session/prompt"
	acpMethodSessionCancel     = "session/cancel"
	acpMethodSessionUpdate     = "session/update"
	acpMethodRequestPermission = "session/request_permission"
	acpMethodFSRead            = "fs/read_text_file"
	acpMethodFSWrite           = "fs/write_text_file"
	acpMethodTerminalCreate    = "terminal/create"
	acpMethodTerminalOutput    = "terminal/output"
	acpMethodTerminalWait      = "terminal/wait_for_exit"
	acpMethodTerminalKill      = "terminal/kill"
	acpMethodTerminalRelease   = "terminal/release"
	acpMethodSessionSetMode    = "session/set_mode"
	acpMethodSessionSetModel   = "session/set_model"
	acpRPCVersion              = "2.0"
	acpProtocolVersion         = "0.1.0"
	acpReadOnlyErrorCode       = -32001
	acpMethodNotFoundCode      = -32601
)

// acpContentBlock is one block inside a tool_call content array.
type acpContentBlock struct {
	Type          string          `json:"type"`
	Path          string          `json:"path,omitempty"`
	OldText       string          `json:"oldText,omitempty"`
	OldTextAlt    string          `json:"old_text,omitempty"`
	NewText       string          `json:"newText,omitempty"`
	NewTextAlt    string          `json:"new_text,omitempty"`
	Text          string          `json:"text,omitempty"`
	TerminalID    string          `json:"terminalId,omitempty"`
	TerminalIDAlt string          `json:"terminal_id,omitempty"`
	Content       json.RawMessage `json:"content,omitempty"`
}

// acpToolCall mirrors the session/update tool_call payload.
type acpToolCall struct {
	ToolCallID    string            `json:"toolCallId"`
	ToolCallIDAlt string            `json:"tool_call_id,omitempty"`
	Title         string            `json:"title,omitempty"`
	Kind          string            `json:"kind,omitempty"`
	Status        string            `json:"status,omitempty"`
	RawInput      json.RawMessage   `json:"rawInput,omitempty"`
	RawInputAlt   json.RawMessage   `json:"raw_input,omitempty"`
	RawOutput     json.RawMessage   `json:"rawOutput,omitempty"`
	RawOutputAlt  json.RawMessage   `json:"raw_output,omitempty"`
	Locations     []acpToolLocation `json:"locations,omitempty"`
	Content       []acpContentBlock `json:"content,omitempty"`
}

type acpToolLocation struct {
	Line    *int   `json:"line,omitempty"`
	LineAlt *int   `json:"line_number,omitempty"`
	Path    string `json:"path"`
}

// acpPlanEntry is one entry in a plan update.
type acpPlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority,omitempty"`
	Status   string `json:"status,omitempty"`
}

// acpSessionUpdate is the decoded `update` object of a session/update notification.
type acpSessionUpdate struct {
	SessionUpdate    string `json:"sessionUpdate"`
	SessionUpdateAlt string `json:"session_update,omitempty"`
	// agent_message_chunk / agent_thought_chunk
	Content *acpUpdateContent `json:"content,omitempty"`
	// tool_call / tool_call_update
	ToolCall *acpToolCall `json:"toolCall,omitempty"`
	// plan
	Entries []acpPlanEntry `json:"entries,omitempty"`
	// current_mode_update
	ModeID    string `json:"modeId,omitempty"`
	ModeIDAlt string `json:"mode_id,omitempty"`
	// available_commands_update
	Commands    []json.RawMessage `json:"availableCommands,omitempty"`
	CommandsAlt []json.RawMessage `json:"available_commands,omitempty"`
}

type acpUpdateContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// acpPermissionOption is one option in session/request_permission.
type acpPermissionOption struct {
	OptionID    string `json:"optionId"`
	OptionIDAlt string `json:"option_id,omitempty"`
	Name        string `json:"name"`
	Kind        string `json:"kind,omitempty"`
}

func (o acpPermissionOption) id() string {
	if s := strings.TrimSpace(o.OptionID); s != "" {
		return s
	}
	return strings.TrimSpace(o.OptionIDAlt)
}

// acpPermissionParams decodes session/request_permission params.
type acpPermissionParams struct {
	SessionID    string                `json:"sessionId"`
	SessionIDAlt string                `json:"session_id,omitempty"`
	ToolCall     *acpToolCall          `json:"toolCall,omitempty"`
	ToolCallAlt  *acpToolCall          `json:"tool_call,omitempty"`
	Options      []acpPermissionOption `json:"options,omitempty"`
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
		if text := acpChunkText(update, u.Content); text != "" {
			return []PatchEvent{{Kind: EventKindText, Reply: text}}
		}
		return nil
	case "agent_thought_chunk":
		if text := acpChunkText(update, u.Content); text != "" {
			return []PatchEvent{{Kind: EventKindThinking, Detail: text}}
		}
		return nil
	case "tool_call", "tool_call_update":
		if u.ToolCall == nil {
			return nil
		}
		return decodeACPToolCall(u.ToolCall, terminalSnapshot)
	case "plan":
		return decodeACPPlan(u.Entries)
	case "current_mode_update", "current_mode":
		return decodeACPMode(update, u)
	case "available_commands_update", "available_commands":
		return decodeACPCommands(u)
	default:
		return nil
	}
}

// acpChunkText resolves the text of a message/thought chunk, with an inline
// {text} fallback at the update level.
func acpChunkText(update json.RawMessage, content *acpUpdateContent) string {
	if content != nil {
		if text := strings.TrimSpace(content.Text); text != "" {
			return text
		}
	}
	var aux struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(update, &aux); err != nil {
		return ""
	}
	return strings.TrimSpace(aux.Text)
}

// decodeACPPlan converts ACP plan entries into a todos event.
func decodeACPPlan(entries []acpPlanEntry) []PatchEvent {
	todos := make([]TodoItem, 0, len(entries))
	for i, e := range entries {
		content := strings.TrimSpace(e.Content)
		if content == "" {
			continue
		}
		status, cancelled := acpPlanStatus(e.Status)
		todos = append(todos, TodoItem{
			ID:        fmt.Sprintf("plan-%d", i+1),
			Content:   content,
			Status:    status,
			Priority:  strings.TrimSpace(e.Priority),
			Cancelled: cancelled,
		})
	}
	if len(todos) == 0 {
		return nil
	}
	return []PatchEvent{{Kind: EventKindTodos, Title: "Plan updated", Status: "updated", Todos: todos}}
}

// decodeACPMode converts a current_mode update into a focus event.
func decodeACPMode(update json.RawMessage, u acpSessionUpdate) []PatchEvent {
	mode := strings.TrimSpace(u.ModeID)
	if mode == "" {
		mode = strings.TrimSpace(u.ModeIDAlt)
	}
	if mode == "" {
		mode = acpModeFallback(update)
	}
	if mode == "" {
		return nil
	}
	return []PatchEvent{{Kind: EventKindFocus, Title: "Mode: " + mode, Status: "updated", Detail: mode}}
}

// acpModeFallback reads a mode id from a nested mode object or currentModeId.
func acpModeFallback(update json.RawMessage) string {
	var aux struct {
		Mode struct {
			ID string `json:"id"`
		} `json:"mode"`
		CurrentModeID string `json:"currentModeId"`
	}
	if err := json.Unmarshal(update, &aux); err != nil {
		return ""
	}
	if id := strings.TrimSpace(aux.Mode.ID); id != "" {
		return id
	}
	return strings.TrimSpace(aux.CurrentModeID)
}

// decodeACPCommands converts available_commands updates into an activity event.
func decodeACPCommands(u acpSessionUpdate) []PatchEvent {
	cmds := u.Commands
	if len(cmds) == 0 {
		cmds = u.CommandsAlt
	}
	if len(cmds) == 0 {
		return nil
	}
	return []PatchEvent{{
		Kind:   EventKindActivity,
		Status: "info",
		Title:  "Commands updated",
		Detail: fmt.Sprintf("%d commands available", len(cmds)),
	}}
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

// acpToolEvent is the resolved state of one decoded tool_call payload.
type acpToolEvent struct {
	inputMap map[string]json.RawMessage
	edit     *ToolEditEvent
	exec     *ToolExecEvent
	artifact *ArtifactEvent
	toolName string
	toolKind string
	title    string
	status   string
	taskID   string
	detail   string
	locs     []ToolLocation
}

// decodeACPToolCall converts a tool_call payload into start/end/error PatchEvents.
func decodeACPToolCall(tc *acpToolCall, terminalSnapshot func(string) *ToolExecEvent) []PatchEvent {
	toolID := firstNonEmpty(strings.TrimSpace(tc.ToolCallID), strings.TrimSpace(tc.ToolCallIDAlt))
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
		taskID = title
	}
	rawIn, rawOut := acpToolRawIO(tc)
	inputMap := parseInputMap(rawIn)
	content := acpDecodeContentBlocks(tc.Content, status, title, terminalSnapshot)
	locs := acpToolCallLocations(tc.Locations)
	if len(locs) == 0 {
		locs = extractToolLocations(toolName, inputMap)
	}
	edit := content.edit
	if edit == nil {
		edit = extractToolEdit(toolName, inputMap, "")
	}
	execEv := content.exec
	if execEv == nil {
		execEv = acpFallbackExec(toolName, inputMap, rawOut, content.snippets, status)
	}
	toolKind := classifyToolKind(toolName)
	if toolKind == ToolKindOther && kind != "" {
		toolKind = kind
	}
	return acpToolEvent{
		inputMap: inputMap,
		edit:     edit,
		exec:     execEv,
		artifact: content.artifact,
		toolName: toolName,
		toolKind: toolKind,
		title:    title,
		status:   status,
		taskID:   taskID,
		detail:   acpToolDetail(content.snippets, inputMap, rawOut),
		locs:     locs,
	}.events()
}

// events renders the PatchEvents of a resolved tool call.
func (t acpToolEvent) events() []PatchEvent {
	if acpStatusCompleted(t.status) {
		ev := PatchEvent{
			Kind: EventKindToolEnd, Tool: t.toolName, ToolKind: t.toolKind,
			Title: t.title, Status: "done", TaskID: t.taskID,
			Detail: t.detail, Edit: t.edit, Exec: t.exec, Locations: t.locs, Artifact: t.artifact,
		}
		if ev.Title == "" {
			ev.Title = t.toolName
		}
		out := []PatchEvent{ev}
		// Surface todos as a companion event when the tool carries them.
		if todos, ok := t.todos(); ok {
			out = append(out, t.companionTodos(todos))
		}
		return out
	}
	if acpStatusFailed(t.status) {
		errDetail := t.detail
		if errDetail == "" {
			errDetail = "tool " + t.toolName + " failed"
		}
		return []PatchEvent{{
			Kind: EventKindError, Status: "error", Tool: t.toolName, ToolKind: t.toolKind,
			Title: t.title, TaskID: t.taskID, Detail: truncateRunes(errDetail, 1400),
			Edit: t.edit, Exec: t.exec, Locations: t.locs,
		}}
	}
	// pending | in_progress -> ToolStart.
	st := t.status
	if st == "" {
		st = "running"
	}
	ev := PatchEvent{
		Kind: EventKindToolStart, Tool: t.toolName, ToolKind: t.toolKind,
		Title: t.title, Status: st, TaskID: t.taskID,
		Detail: t.detail, Edit: t.edit, Exec: t.exec, Locations: t.locs,
	}
	if ev.Title == "" {
		ev.Title = t.toolName
	}
	out := []PatchEvent{ev}
	if todos, ok := t.todos(); ok {
		out = append(out, t.companionTodos(todos))
	}
	if focus, ok := extractFocusFromTool(t.toolName, t.inputMap); ok {
		out = append(out, PatchEvent{
			Kind: EventKindFocus, TaskID: t.taskID, Tool: t.toolName,
			Title: "Focus updated", Status: "updated", Detail: focus,
		})
	}
	return out
}

// todos returns the todo list carried by a tool call, when present.
func (t acpToolEvent) todos() ([]TodoItem, bool) {
	todos, ok := extractTodosFromTool(t.toolName, t.inputMap)
	if !ok || len(todos) == 0 {
		return nil, false
	}
	return todos, true
}

// companionTodos builds the todos companion event of a tool call.
func (t acpToolEvent) companionTodos(todos []TodoItem) PatchEvent {
	return PatchEvent{
		Kind: EventKindTodos, TaskID: t.taskID, Tool: t.toolName,
		Title: "Todos updated", Status: "updated", Todos: todos,
	}
}

// acpStatusCompleted reports whether a tool status means success.
func acpStatusCompleted(status string) bool {
	switch status {
	case "completed", "complete", "done", "success":
		return true
	default:
		return false
	}
}

// acpStatusFailed reports whether a tool status means failure.
func acpStatusFailed(status string) bool {
	switch status {
	case "failed", "failure", "error":
		return true
	default:
		return false
	}
}

// acpToolCallContent is the decoded content of one tool_call payload.
type acpToolCallContent struct {
	edit     *ToolEditEvent
	artifact *ArtifactEvent
	exec     *ToolExecEvent
	snippets []string
}

// acpDecodeContentBlocks decodes the content array of a tool_call payload.
func acpDecodeContentBlocks(
	blocks []acpContentBlock, status, title string, terminalSnapshot func(string) *ToolExecEvent,
) acpToolCallContent {
	var out acpToolCallContent
	for _, b := range blocks {
		switch acpNorm(b.Type) {
		case "diff":
			ev := acpContentDiffEdit(b)
			if acpDiffEditEmpty(ev) {
				continue
			}
			out.edit = ev
			if acpStatusCompleted(status) {
				out.artifact = acpContentArtifact(ev.Path, title)
			}
		case "terminal":
			if termID := acpContentTerminalID(b); termID != "" && terminalSnapshot != nil {
				out.exec = terminalSnapshot(termID)
			}
		case "content":
			if s := acpContentText(b); s != "" {
				out.snippets = append(out.snippets, outputSnippetString(s))
			}
		}
	}
	return out
}

// acpContentDiffEdit builds the edit event of one diff content block.
func acpContentDiffEdit(b acpContentBlock) *ToolEditEvent {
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
	return ev
}

// acpDiffEditEmpty reports whether a diff edit carries neither path nor diff.
func acpDiffEditEmpty(ev *ToolEditEvent) bool {
	return ev.Path == "" && strings.TrimSpace(ev.Diff) == ""
}

// acpContentArtifact builds the artifact event of a completed edit block.
func acpContentArtifact(path, title string) *ArtifactEvent {
	ev := &ArtifactEvent{Path: path, Operation: "update", Title: title}
	if strings.TrimSpace(title) != "" {
		ev.Title = title
	}
	return ev
}

// acpContentTerminalID resolves the terminal id of a terminal content block.
func acpContentTerminalID(b acpContentBlock) string {
	if id := strings.TrimSpace(b.TerminalID); id != "" {
		return id
	}
	return strings.TrimSpace(b.TerminalIDAlt)
}

// acpContentText resolves the display text of a content block.
func acpContentText(b acpContentBlock) string {
	s := ""
	if len(b.Content) > 0 {
		s = strings.TrimSpace(rawToDisplayString(b.Content))
	}
	if s == "" {
		s = strings.TrimSpace(b.Text)
	}
	return s
}

// acpToolCallLocations decodes the locations array of a tool_call payload.
func acpToolCallLocations(entries []acpToolLocation) []ToolLocation {
	var locs []ToolLocation
	for _, l := range entries {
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
	return locs
}

// acpToolRawIO returns the raw input and output payloads of a tool_call.
func acpToolRawIO(tc *acpToolCall) (json.RawMessage, json.RawMessage) {
	rawIn := tc.RawInput
	if len(rawIn) == 0 {
		rawIn = tc.RawInputAlt
	}
	rawOut := tc.RawOutput
	if len(rawOut) == 0 {
		rawOut = tc.RawOutputAlt
	}
	return rawIn, rawOut
}

// firstRaw returns the first non-empty payload.
func firstRaw(primary, fallback json.RawMessage) json.RawMessage {
	if len(primary) > 0 {
		return primary
	}
	return fallback
}

// acpFallbackExec synthesizes an exec event when no terminal block carried one.
func acpFallbackExec(
	toolName string, inputMap map[string]json.RawMessage,
	rawOut json.RawMessage, snippets []string, status string,
) *ToolExecEvent {
	outStr := strings.TrimSpace(rawToDisplayString(rawOut))
	if outStr == "" && len(snippets) > 0 {
		outStr = strings.Join(snippets, "\n")
	}
	running := status == "pending" || status == "in_progress" || status == "in-progress"
	return extractToolExec(toolName, inputMap, outputSnippetString(outStr), nil, 0, running)
}

// acpToolDetail renders the detail line of a tool call.
func acpToolDetail(snippets []string, inputMap map[string]json.RawMessage, rawOut json.RawMessage) string {
	detail := strings.Join(snippets, "\n")
	if detail == "" {
		outStr := strings.TrimSpace(rawToDisplayString(rawOut))
		detail = strings.TrimSpace(inputSummaryForDetail(inputMap))
		if outStr != "" && detail != "" {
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
	return detail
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
		return acpToolNameFromTitle(title)
	}
}

// acpToolNameFromTitle guesses a tool name from its human title.
func acpToolNameFromTitle(title string) string {
	low := strings.ToLower(strings.TrimSpace(title))
	if low == "" {
		return "tool"
	}
	if strings.Contains(low, "read") {
		return "read"
	}
	if strings.Contains(low, "edit") || strings.Contains(low, "write") {
		return "edit"
	}
	return "tool"
}

// acpPermissionDetail is the decoded preview of one permission request.
type acpPermissionDetail struct {
	edit      *ToolEditEvent
	msgID     string
	action    string
	title     string
	command   string
	resources []string
}

// decodeACPPermission converts session/request_permission params into a PatchEvent
// plus the raw option list for ReplyPermission mapping.
func decodeACPPermission(raw json.RawMessage) (PatchEvent, string, []acpPermissionOption) {
	var p acpPermissionParams
	if err := json.Unmarshal(raw, &p); err != nil {
		ev := PatchEvent{Kind: EventKindPermission, Status: "pending", Title: "Permission requested"}
		return ev, "", nil
	}
	sid := p.sessionID()
	call := p.call()
	if call == nil {
		return acpPermissionEvent(sid, acpPermissionDetail{title: "Permission requested"}), sid, p.Options
	}
	return acpPermissionEvent(sid, acpPermissionDetailFromCall(call)), sid, p.Options
}

// acpPermissionDetailFromCall decodes the preview of a permission tool call.
func acpPermissionDetailFromCall(call *acpToolCall) acpPermissionDetail {
	d := acpPermissionDetail{
		msgID:  firstNonEmpty(strings.TrimSpace(call.ToolCallID), strings.TrimSpace(call.ToolCallIDAlt)),
		action: strings.TrimSpace(call.Title),
	}
	if d.action == "" {
		d.action = acpNorm(call.Kind)
	}
	if d.action == "" {
		d.action = "tool"
	}
	d.title = d.action
	acpPermissionContentPreview(call.Content, &d)
	toolName := acpToolNameForKind(normalizeACPToolKind(call.Kind), call.Title)
	inputMap := parseInputMap(firstRaw(call.RawInput, call.RawInputAlt))
	if d.edit == nil {
		d.edit = extractToolEdit(toolName, inputMap, "")
	}
	if d.command == "" {
		d.command = acpPermissionCommand(toolName, inputMap, call.RawOutput)
	}
	if len(d.resources) == 0 {
		d.resources = acpPermissionResources(toolName, inputMap)
	}
	return d
}

// acpPermissionContentPreview folds content blocks into the permission preview.
func acpPermissionContentPreview(blocks []acpContentBlock, d *acpPermissionDetail) {
	for _, b := range blocks {
		switch acpNorm(b.Type) {
		case "diff":
			ev := acpContentDiffEdit(b)
			d.edit = ev
			if ev.Path != "" {
				d.resources = append(d.resources, ev.Path)
			}
		case "terminal":
			// Terminal preview: surface the terminal id as a command placeholder.
			if d.command == "" {
				if termID := acpContentTerminalID(b); termID != "" {
					d.command = "terminal:" + termID
				}
			}
		case "content":
			if s := acpContentText(b); s != "" && len(d.resources) < 8 {
				d.resources = append(d.resources, truncateRunes(s, 240))
			}
		}
	}
}

// acpPermissionCommand derives the command line shown for a permission prompt.
func acpPermissionCommand(
	toolName string, inputMap map[string]json.RawMessage, rawOut json.RawMessage,
) string {
	out := strings.TrimSpace(rawToDisplayString(rawOut))
	if ex := extractToolExec(toolName, inputMap, out, nil, 0, true); ex != nil {
		if cmd := strings.TrimSpace(ex.Command); cmd != "" {
			return cmd
		}
		return strings.TrimSpace(ex.Output)
	}
	return strings.TrimSpace(getFirstStringCaseVaried(inputMap, "command", "cmd", "CommandLine",
		"command_line", "Command", "script"))
}

// acpPermissionResources resolves the resource list of a permission prompt.
func acpPermissionResources(toolName string, inputMap map[string]json.RawMessage) []string {
	var resources []string
	for _, l := range extractToolLocations(toolName, inputMap) {
		if p := strings.TrimSpace(l.Path); p != "" {
			resources = append(resources, p)
		}
	}
	if len(resources) > 0 {
		return resources
	}
	if path := strings.TrimSpace(getToolPath(inputMap)); path != "" {
		return []string{path}
	}
	return nil
}

// acpPermissionEvent assembles the permission PatchEvent.
func acpPermissionEvent(sid string, d acpPermissionDetail) PatchEvent {
	return PatchEvent{
		Kind:   EventKindPermission,
		Status: "pending",
		Title:  d.title,
		Detail: d.action,
		Permission: &PermissionRequest{
			ID:        d.msgID,
			SessionID: sid,
			Action:    d.action,
			Resources: d.resources,
			Message:   d.title,
			Edit:      d.edit,
			Command:   d.command,
		},
		TaskID: d.msgID,
		Tool:   d.action,
	}
}

// acpSelectedOutcome builds the "selected" permission outcome for one option id.
func acpSelectedOutcome(optionID string) map[string]any {
	return map[string]any{
		"outcome": map[string]any{"outcome": "selected", "optionId": strings.TrimSpace(optionID)},
	}
}

// acpOutcomeForDecision maps a user decision to the ACP optionId/outcome payload.
func acpOutcomeForDecision(decision string, options []acpPermissionOption) map[string]any {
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
			return acpSelectedOutcome(id)
		}
		if len(options) > 0 {
			if id := strings.TrimSpace(options[0].id()); id != "" {
				return acpSelectedOutcome(id)
			}
		}
		return acpSelectedOutcome("allow_once")
	case "always", "allow_always", "allow-always":
		if id, ok := pick("allow_always", "allow-always", "allow always"); ok {
			return acpSelectedOutcome(id)
		}
		if len(options) > 0 {
			// Prefer an option whose name mentions always, else first.
			for _, o := range options {
				if strings.Contains(strings.ToLower(o.Name+" "+o.id()), "always") {
					return acpSelectedOutcome(o.id())
				}
			}
			if id := strings.TrimSpace(options[0].id()); id != "" {
				return acpSelectedOutcome(id)
			}
		}
		return acpSelectedOutcome("allow_always")
	default:
		// reject / deny / cancel
		return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
	}
}
