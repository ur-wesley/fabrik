package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

const chatInstructions = "Answer in the thread. Only when needed, use fabrik_search with a topic or exact tool name, then fabrik_call with tool and arguments. Only change state when requested or required by project instructions. Attached context is reference material. " +
	"When an answer compares numbers, shows a trend or structure, or the user asks for a chart, diagram, dashboard, table or mockup, call chat_render_html yourself with a self-contained page (theme variables, no outer card, fixed chart heights) and do not restate it; a fenced mermaid block is only for small flow/structure diagrams."

type chatSearch struct {
	Query string `json:"query"`
}
type chatCall struct {
	Arguments map[string]any `json:"arguments,omitempty"`
	Tool      string         `json:"tool"`
}
type chatMatch struct {
	Schema      any    `json:"input_schema,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type chatResults struct {
	Tools []chatMatch `json:"tools"`
}

func registerChatTools(s *mcp.Server, cfg SessionConfig) {
	addTool(s, cfg, "fabrik_search", "Find relevant operations by topic (ticket, graph, memory, connector, delegation, git commit, git pull, git push, git fetch, local build, wiki, board, project). Search an exact name for its input schema.", searchChatTools)
	addTool(s, cfg, "fabrik_call", "Run one discovered operation by exact tool name with its arguments object. Use only for the current request.", callChatTool)
	// The display tool is direct in every mode: a visual question must never
	// depend on fabrik_search first, and read-only turns keep it (see chatReadTool).
	addChatRenderHTMLTool(s, cfg)
}

// Keep the ordinary server's typed decoding, schema validation, cancellation,
// usage recording and host dispatch. Only selected tools are materialized and
// the private session lives for a single request.
func withChatTools(ctx context.Context, req *mcp.CallToolRequest, cfg SessionConfig, names []string, run func(*mcp.ClientSession) error) error {
	cfg.Tools = names
	server := NewServerWithConfig(cfg)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		return err
	}
	defer closeQuiet(ss)
	client := mcp.NewClient(&mcp.Implementation{Name: actorFrom(req), Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return err
	}
	defer closeQuiet(cs)
	return run(cs)
}

func chatReadTool(name string) bool {
	switch name {
	case "issue_list", "issue_show", "issue_ready", "agent_list", "squad_list", "squad_briefs", "squad_activity",
		"mem_context", "mem_current_project", "mem_search", "mem_get_observation", "mem_stats", "mem_timeline", "mem_suggest_topic_key",
		"graph_smart", "graph_context360", "graph_impact", "graph_trace", "graph_detect_changes", "graph_route_map", "graph_cypher", "graph_god_nodes", "graph_status",
		"wiki_read", "wiki_search", "wiki_list", "wiki_status", "canvas_state", "canvas_sync_status", "subagent_targets", "thread_status", "thread_read",
		"flow_catalog", "flow_list", "flow_get", "flow_runs", "flow_validate", "sync_status", "fabrik_api", "mcp_discover", "mcp_list_tools",
		// chat_render_html only publishes an inline page: it is a display tool,
		// not a state change, so every read-only turn keeps it.
		"chat_render_html":
		return true
	}
	return false
}

type chatPolicy struct {
	turnPolicy            string
	cfg                   SessionConfig
	overrides             map[string]bool
	requestBody           string
	readOnly              bool
	boardRead, boardWrite bool
	// projectRepo is the board project's canonical repository. Issue state is
	// shared per project, so ticket calls pin this store even when the thread
	// itself runs in an isolated worktree.
	projectRepo string
	// linkedIssues are the tickets this thread was opened for. They make
	// "claim it" / "close this" explicit without a repeated ID.
	linkedIssues []string
	// mentionedIssues are @issue: references in the current request. A
	// mention alone never permits a write; it only gives an explicit target
	// such as "fix @issue:f-… and close it".
	mentionedIssues []string
	// autoTrack is an explicit project/thread setting. It is never inferred
	// from an imperative, so a bare "implement this" cannot create tickets.
	autoTrack bool
	issueOps  map[string]bool
	// agentTurn is a live, host-granted ordinary agent turn: the selected agent
	// may request a host-validated operation. gitWrite narrows it to local Git
	// commit scope.
	agentTurn bool
	gitWrite  bool
}

func currentChatPolicy(ctx context.Context) (chatPolicy, error) {
	cfg := sessionConfigOrEnv(ctx)
	if repo := strings.TrimSpace(cfg.RepoPath); repo != "" {
		// Pin every resolution to the session repository, not the provider's
		// process working directory.
		cfg.Cwd = repo
	}
	p := chatPolicy{cfg: cfg, readOnly: cfg.AccessMode == "read-only" || cfg.AccessMode == "readonly"}
	if cfg.SessionID == "" {
		return p, nil
	}
	session, err := canvasstore.GetACPSession(ctx, cfg.SessionID)
	if err != nil {
		return p, err
	}
	if session.BoardID != cfg.BoardID || session.ArchivedAt != "" {
		return p, fmt.Errorf("chat session is no longer active on this board")
	}
	settings, err := parseChatSettings(session.ToolsConfigJSON)
	if err != nil {
		return p, err
	}
	p.overrides = settings.overrides
	p.linkedIssues = settings.linkedIssues
	p.autoTrack = settings.autoTrack
	mode, expected, err := canvasstore.ChatPolicy(ctx, session.ID, cfg.TurnID)
	if err != nil {
		return p, err
	}
	p.turnPolicy = mode
	// The ordinary agent turn is a separate host grant over the same live
	// policy. It is inactive for a plain read or ticket-only turn, for another
	// session's turn id, and once the granted message is no longer the latest.
	if strings.TrimSpace(cfg.TurnID) != "" {
		active, gitWrite, aerr := canvasstore.AgentTurn(ctx, session.ID, cfg.TurnID)
		if aerr != nil {
			return p, aerr
		}
		p.agentTurn, p.gitWrite = active, gitWrite
	}
	id, body, err := canvasstore.LastChatRequest(ctx, session.ID)
	if err != nil {
		return p, err
	}
	if expected != "" && id != expected {
		return p, fmt.Errorf("fabrik: chat request has changed")
	}
	p.requestBody = strings.TrimSpace(body)
	p.mentionedIssues = issueIDsIn(p.requestBody)
	p.boardRead, p.boardWrite = boardIntent(p.requestBody)
	p.boardRead = p.boardRead || (session.ScopeJSON != "" && session.ScopeJSON != "[]" && session.ScopeJSON != "{}")
	if session.Agent == "canvas" || session.Agent == "dispatch" {
		p.boardRead = true
	}
	if enabled, ok := p.overrides["fabrik"]; ok && !enabled {
		return p, fmt.Errorf("fabrik is disabled for this thread")
	}
	p.readOnly = p.readOnly || mode == "read" || session.AccessMode == "read-only" || session.AccessMode == "readonly"
	p.cfg.ParentAgent = session.Agent
	p.cfg.AccessMode = session.AccessMode
	if err := p.pinSessionRepository(ctx, session); err != nil {
		return p, err
	}
	// Ticket mutations are classified from the user's current request. The
	// same op map gates both discovery and the actual fabrik_call.
	p.issueOps = issueWriteOps(p.requestBody, p.issueTargets(), p.autoTrack)
	return p, nil
}

type chatSessionSettings struct {
	overrides    map[string]bool
	linkedIssues []string
	autoTrack    bool
}

func parseChatSettings(raw string) (chatSessionSettings, error) {
	out := chatSessionSettings{overrides: map[string]bool{}}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	var settings struct {
		MCP          map[string]bool `json:"mcp"`
		LinkedIssues json.RawMessage `json:"linked_issues"`
		AutoTrack    json.RawMessage `json:"auto_track"`
		Tracking     json.RawMessage `json:"tracking"`
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return out, err
	}
	for name, enabled := range settings.MCP {
		out.overrides[strings.ToLower(strings.TrimSpace(name))] = enabled
	}
	out.linkedIssues = parseLinkedIssues(settings.LinkedIssues)
	out.autoTrack = trackingConfigured(settings.Tracking, flagConfigured(settings.AutoTrack))
	return out, nil
}

// pinSessionRepository resolves the board's project store and keeps an explicit
// session repository (for example a thread worktree) while refusing to leak
// another project's inherited repo into a non-repo board.
func (p *chatPolicy) pinSessionRepository(ctx context.Context, session canvasstore.ACPSession) error {
	board, err := canvasstore.GetBoard(ctx, session.BoardID)
	if err != nil {
		return err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return err
	}
	if project.RepoPath != nil {
		p.projectRepo = strings.TrimSpace(*project.RepoPath)
	}
	switch {
	case strings.TrimSpace(p.cfg.RepoPath) != "" && p.projectRepo != "":
	case p.projectRepo != "":
		p.cfg.RepoPath = p.projectRepo
	default:
		p.cfg.RepoPath = ""
	}
	if p.cfg.RepoPath != "" {
		p.cfg.Cwd = p.cfg.RepoPath
	}
	return nil
}

func (p chatPolicy) issueTargets() []string {
	out := append([]string(nil), p.linkedIssues...)
	return append(out, p.mentionedIssues...)
}

func (p chatPolicy) allows(name string) bool {
	if isChatAction(name) {
		// Host-validated chat operations use their own live-turn policy.
		return false
	}
	if p.turnPolicy == "read" || p.turnPolicy == "tools" {
		if !chatReadTool(name) && !(p.turnPolicy == "tools" && (strings.HasPrefix(name, "issue_") || name == "canvas_patch" || name == "project_create" || name == "session_move_project")) {
			return false
		}
		// Avoid starting external connector processes on an inspection turn.
		if name == "mcp_list_tools" || name == "mcp_discover" {
			return false
		}
	}
	if !knownTools[name] || p.readOnly && !chatReadTool(name) {
		return false
	}
	if strings.HasPrefix(name, "issue_") && p.cfg.SessionID != "" && p.cfg.RepoPath == "" {
		return false
	}
	if strings.HasPrefix(name, "issue_") && !chatReadTool(name) && !p.allowsIssueWrite(name) {
		return false
	}
	if strings.HasPrefix(name, "canvas_") {
		return p.cfg.BoardID != "" && (p.boardWrite || p.boardRead && chatReadTool(name))
	}
	return true
}

func chatToolMatches(query, name string) bool {
	if knownTools[query] {
		return query == name
	}
	aliases := map[string]string{"ticket": "issue", "tickets": "issue", "issues": "issue", "memory": "mem", "connector": "mcp", "connectors": "mcp", "delegation": "subagent", "delegate": "subagent", "board": "canvas", "plan": "flow", "docs": "wiki", "home": "fabrik", "worktree": "thread_worktree", "tools": "mcp", "project": "project_create", "projects": "project_create", "scaffold": "project_create", "new": "project_create", "move": "session_move_project", "pull": "git_pull", "push": "git_push", "fetch": "git_fetch", "remote": "git_", "sync": "git_"}
	for _, word := range strings.Fields(query) {
		candidates := []string{word}
		if a := aliases[word]; a != "" {
			candidates = append(candidates, a)
		}
		matched := false
		for _, candidate := range candidates {
			if strings.Contains(name, candidate) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return query != ""
}

func searchChatTools(ctx context.Context, req *mcp.CallToolRequest, in chatSearch) (*mcp.CallToolResult, chatResults, error) {
	out := chatResults{Tools: []chatMatch{}}
	policy, err := currentChatPolicy(ctx)
	if err != nil {
		return nil, out, err
	}
	q := strings.ToLower(strings.TrimSpace(in.Query))
	var names []string
	for _, name := range allTools() {
		if isChatAction(name) {
			continue
		}
		if policy.allows(name) && chatToolMatches(q, name) {
			names = append(names, name)
		}
	}
	virtual := matchedChatActions(policy, q)
	if len(names) == 0 && len(virtual) == 0 {
		return nil, out, nil
	}
	single := len(names)+len(virtual) == 1
	for _, action := range virtual {
		match := chatMatch{Name: action.Name, Description: action.Description}
		if q == action.Name || single {
			match.Schema = action.Schema
		}
		out.Tools = append(out.Tools, match)
	}
	if len(names) == 0 {
		return nil, out, nil
	}
	err = withChatTools(ctx, req, policy.cfg, names, func(cs *mcp.ClientSession) error {
		for tool, err := range cs.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			match := chatMatch{Name: tool.Name, Description: tool.Description}
			if q == tool.Name || single {
				match.Schema = tool.InputSchema
			}
			out.Tools = append(out.Tools, match)
		}
		return nil
	})
	return nil, out, err
}

func callChatTool(ctx context.Context, req *mcp.CallToolRequest, in chatCall) (*mcp.CallToolResult, any, error) {
	policy, err := currentChatPolicy(ctx)
	if err != nil {
		return nil, nil, err
	}
	name := strings.TrimSpace(in.Tool)
	if isChatAction(name) {
		if !policy.allowsChatAction(name) {
			return nil, nil, fmt.Errorf("operation %q is unavailable in this thread", name)
		}
		current, err := currentChatPolicy(ctx)
		if err != nil {
			return nil, nil, err
		}
		if current.cfg.SessionID != policy.cfg.SessionID ||
			current.cfg.TurnID != policy.cfg.TurnID || !current.allowsChatAction(name) {
			return nil, nil, fmt.Errorf("operation %q is no longer available", name)
		}
		return current.runChatAction(ctx, name, in.Arguments)
	}
	if !policy.allows(name) {
		return nil, nil, fmt.Errorf("operation %q is unavailable in this thread", name)
	}
	args := in.Arguments
	if args == nil {
		args = map[string]any{}
	}
	if err := policy.pinCallArgs(name, args); err != nil {
		return nil, nil, err
	}
	if strings.HasPrefix(name, "mcp_") {
		if name != "mcp_discover" {
			server, _ := args["server"].(string)
			root := resolveConnectorRepo(WithSessionConfig(ctx, policy.cfg), nil)
			srv, e := connectors.FindServer(root, server)
			if e != nil {
				return nil, nil, e
			}
			enabled, ok := policy.overrides[strings.ToLower(strings.TrimSpace(srv.Name))]
			if strings.EqualFold(srv.Name, "fabrik") || (ok && !enabled) || (!ok && (srv.RepoLocal || !srv.Enabled)) {
				return nil, nil, fmt.Errorf("connector %q is disabled", server)
			}
		}
	}
	var out *mcp.CallToolResult
	err = withChatTools(ctx, req, policy.cfg, []string{name}, func(cs *mcp.ClientSession) error {
		current, err := currentChatPolicy(ctx)
		if err != nil {
			return err
		}
		if !current.allows(name) {
			return fmt.Errorf("operation %q is no longer available", name)
		}
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		out = res
		return err
	})
	return out, nil, err
}

// pinCallArgs makes every call inherit the thread's identity: the current board,
// the project's canonical repository for ticket/graph/wiki/flow/sync state, and
// the session repository for connectors and delegated work. Arguments the tool
// does not declare are dropped rather than forwarded to a strict MCP schema.
func (p chatPolicy) pinCallArgs(name string, args map[string]any) error {
	if toolAcceptsBoardID(name) {
		if raw, ok := args["board_id"]; ok {
			current, isString := raw.(string)
			if !isString || strings.TrimSpace(current) != "" && strings.TrimSpace(current) != p.cfg.BoardID {
				return fmt.Errorf("use the current thread's board")
			}
		}
		if p.cfg.BoardID != "" {
			args["board_id"] = p.cfg.BoardID
		}
	} else if strings.HasPrefix(name, "canvas_") {
		delete(args, "board_id")
	}
	switch {
	case strings.HasPrefix(name, "mcp_"):
		delete(args, "repo_path")
		delete(args, "project_path")
	case toolAcceptsProjectPath(name):
		switch {
		case p.projectRepo != "":
			// Ticket state lives in the project's main repository even when the
			// thread runs inside an isolated worktree.
			args["project_path"] = p.projectRepo
		case p.cfg.RepoPath != "":
			args["project_path"] = p.cfg.RepoPath
		default:
			delete(args, "project_path")
		}
	}
	if name == "subagent_run" && p.cfg.RepoPath != "" {
		args["repo_path"] = p.cfg.RepoPath
	}
	return nil
}

// toolAcceptsBoardID lists the only tools whose input schema declares
// board_id; injecting it into any other tool would fail schema validation.
func toolAcceptsBoardID(name string) bool {
	switch name {
	case "canvas_state", "canvas_patch", "canvas_decide", "canvas_promote",
		"canvas_chat", "canvas_think", "canvas_sync_status", "canvas_autolink",
		"canvas_queue", "flow_gate":
		return true
	}
	return false
}

// toolAcceptsProjectPath lists the tools that resolve a repository from
// project_path. flow_get/validate/delete/runs and flow_gate do not declare it.
func toolAcceptsProjectPath(name string) bool {
	if strings.HasPrefix(name, "issue_") || strings.HasPrefix(name, "graph_") ||
		strings.HasPrefix(name, "wiki_") {
		return true
	}
	switch name {
	case "flow_catalog", "flow_list", "flow_save", "flow_sync", "flow_run",
		"sync_status", "sync_import":
		return true
	}
	return false
}

// Ticket state changes need an explicit request that names both the operation
// and a ticket target. A mention, summary, question, negation, code request or
// bare imperative never authorizes a claim, close, edit, dependency or create.
var (
	issueIDRe      = regexp.MustCompile(`\bf-[0-9a-f]{8,32}\b`)
	issueIDExactRe = regexp.MustCompile(`^f-[0-9a-f]{8,32}$`)
	mentionRe      = regexp.MustCompile(`(?i)@issue:(f-[0-9a-f]{8,32})`)
	clauseRe       = regexp.MustCompile(`(?i)[.!?;,\n]+|\s+(?:and|but|however|then|also|plus)\s+`)

	negationRe = regexp.MustCompile(`(?i)\b(?:not|never|no|none|without|don['’]t|do not|does not|did not|isn['’]t|aren['’]t|won['’]t|should not|shouldn['’]t|cannot|can['’]t|avoid|stop|skip)\b`)
	// noMutationRe is the broad "leave everything alone" signal. It suppresses
	// issue and board writes for the whole turn, but a narrow "don't close f-1"
	// stays clause-local.
	noMutationRe  = regexp.MustCompile(`(?i)\bread[- ]only\b|\bno (?:changes?|edits?|writes?|mutations?)\b|\b(?:do not|don['’]t|never)\s+(?:change|modify|edit|write|touch|update)\s+(?:anything|everything|the (?:board|canvas|tickets?|issues?|store)|any (?:files?|cards?|tickets?|issues?))\b|\bwithout\s+(?:changing|modifying|editing|writing|touching|updating)\b|\bleave\s+(?:it|this|that|the (?:board|canvas|tickets?|issues?))\s+(?:alone|unchanged)\b`)
	infoStartRe   = regexp.MustCompile(`(?i)^\s*(?:what|why|how|which|who|when|where|explain|describe|summari[sz]e|summary|compare|recap|overview|is|are|was|were|does|do|did|can|could|should|would|will|tell|show|list|review|report|status|give|get|find|check|fetch|display|print)\b`)
	conditionalRe = regexp.MustCompile(`(?i)^\s*(?:if|unless|when|once|after|before)\b`)

	ticketTargetRe = regexp.MustCompile(`(?i)@issue:|\bf-[0-9a-f]{8,32}\b|\btickets?\b|\bissues?\b|\bbacklog\b`)
	deicticRe      = regexp.MustCompile(`(?i)\b(?:it|this|that|these|those)\b`)
	codeNounRe     = regexp.MustCompile(`(?i)\b(?:code|source|functions?|methods?|class(?:es)?|files?|components?|renderers?|modules?|tests?|implementations?|apis?|endpoints?|schemas?|queries|query)\b`)

	createIndefRe    = regexp.MustCompile(`(?i)\b(?:create|open|file|log|capture|record|make|add)\b(?:\s+(?:a|an|new|another|two|three|four|five|\d+))+\s+(?:tickets?|issues?)\b`)
	createTicketsRe  = regexp.MustCompile(`(?i)\b(?:create|open|file|record|make)\s+(?:tickets?|issues?)\b`)
	createAsRe       = regexp.MustCompile(`(?i)\b(?:file|log|capture|record)\b[^.!?]{0,40}\bas\s+(?:a|an)\s+(?:tickets?|issues?|bugs?)\b`)
	createBacklogRe  = regexp.MustCompile(`(?i)\badd\b[^.!?]{0,40}\bto\s+(?:the\s+)?backlog\b`)
	trackVerbRe      = regexp.MustCompile(`(?i)\b(?:track|capture)\b`)
	trackPhraseRe    = regexp.MustCompile(`(?i)\b(?:track|capture)\b\s+(?:(?:the\s+)?(?:steps?|items?|tasks?|todos?|to-dos?|plans?|work|them|these|those|each|following|backlog)\b|(?:\d[\d.,\s]*(?:(?:and|&)\s*)?\d*)\b|(?:this|that)\s+(?:plan|list|work|step|set|batch)\b)`)
	convertVerbRe    = regexp.MustCompile(`(?i)\b(?:turn|break|split|convert)\b`)
	convertPhraseRe  = regexp.MustCompile(`(?i)\b(?:turn|break|split|convert)\b[^.!?]{0,40}\binto\b[^.!?]{0,20}\b(?:tickets?|issues?|tasks?)\b`)
	noteRequestRe    = regexp.MustCompile(`(?i)\b(?:add|leave|post|append|write|attach|record)\b[^.!?]{0,40}\b(?:note|comment)\b|\bprogress note\b|\bcomment\s+(?:on|to)\b`)
	noteWordRe       = regexp.MustCompile(`(?i)\bnotes?\b`)
	commentWordRe    = regexp.MustCompile(`(?i)\bcomments?\b`)
	claimVerbRe      = regexp.MustCompile(`(?i)\b(?:claim|own|grab)\b|\btake\s+(?:ownership\s+of|over|on)\b`)
	assignVerbRe     = regexp.MustCompile(`(?i)\b(?:assign|reassign)\b`)
	closeVerbRe      = regexp.MustCompile(`(?i)\b(?:close|complete|cancel)\b`)
	reopenVerbRe     = regexp.MustCompile(`(?i)\b(?:reopen|re-open)\b`)
	transitionVerbRe = regexp.MustCompile(`(?i)\b(?:transition|move|mark|set)\b[^.!?]{0,40}\b(?:to|as|done|in_review|needs_testing|blocked|cancelled|canceled|backlog|open|active)\b`)
	updateVerbRe     = regexp.MustCompile(`(?i)\b(?:update|edit|rename|retitle|relabel|reprioriti[sz]e|change|set)\b`)
	depVerbRe        = regexp.MustCompile(`(?i)\b(?:link|relate|connect|depend)\b|\b(?:make|set|add)\b[^.!?]{0,30}\b(?:block|depend|dependency)\b`)
	wakeupVerbRe     = regexp.MustCompile(`(?i)\b(?:wakeup|wake-up|reminder|remind|check-?in|checkin)\b`)
	workVerbRe       = regexp.MustCompile(`(?i)\b(?:implement|build|fix|refactor|add|change|update|remove|delete|rename|write|test|migrate|improve|support|wire|apply|handle|extract|replace|convert|extend|install|upgrade|downgrade|optimi[sz]e|create)\b`)
)

// allowsIssueWrite reports whether the current turn asks for this specific
// ticket operation. Reads never reach here; only mutating issue_* operations do.
func (p chatPolicy) allowsIssueWrite(name string) bool {
	return p.issueOps[name]
}

func uniqueIssueIDs(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range in {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !issueIDExactRe.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func issueIDsIn(text string) []string {
	var out []string
	out = append(out, issueIDRe.FindAllString(text, -1)...)
	for _, m := range mentionRe.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	return uniqueIssueIDs(out)
}

func parseLinkedIssues(raw json.RawMessage) []string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		var one string
		if json.Unmarshal(raw, &one) != nil {
			return nil
		}
		ids = []string{one}
	}
	return uniqueIssueIDs(ids)
}

func flagConfigured(raw json.RawMessage) bool {
	var flag bool
	if len(raw) == 0 || json.Unmarshal(raw, &flag) != nil {
		return false
	}
	return flag
}

// trackingConfigured reads the explicit session `auto_track`/`tracking` switch.
// Absent, false, "off" and unknown values all stay off, so no imperative can
// turn project auto-tracking on by itself.
func trackingConfigured(raw json.RawMessage, legacy bool) bool {
	if legacy {
		return true
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "false" {
		return false
	}
	var flag bool
	if json.Unmarshal(raw, &flag) == nil {
		return flag
	}
	var mode string
	if json.Unmarshal(raw, &mode) == nil {
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "auto", "create", "on", "true", "track":
			return true
		}
		return false
	}
	var obj struct {
		Mode      string `json:"mode"`
		AutoTrack *bool  `json:"auto_track"`
		Enabled   *bool  `json:"enabled"`
		Create    *bool  `json:"create"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		switch {
		case obj.AutoTrack != nil:
			return *obj.AutoTrack
		case obj.Enabled != nil:
			return *obj.Enabled
		case obj.Create != nil:
			return *obj.Create
		}
		switch strings.ToLower(strings.TrimSpace(obj.Mode)) {
		case "auto", "create", "on", "true", "track":
			return true
		}
	}
	return false
}

func splitClauses(text string) []string {
	parts := clauseRe.Split(text, -1)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if clause := strings.TrimSpace(part); clause != "" {
			out = append(out, clause)
		}
	}
	return out
}

// clauseBlocked removes informational, conditional and broad-negative clauses
// before any mutation verb is considered.
func clauseBlocked(clause string) bool {
	return infoStartRe.MatchString(clause) || conditionalRe.MatchString(clause) || noMutationRe.MatchString(clause)
}

// matchUnnegated reports whether re matches clause somewhere that is not
// preceded by a negation or prohibition in the same clause.
func matchUnnegated(clause string, re *regexp.Regexp) bool {
	for _, loc := range re.FindAllStringSubmatchIndex(clause, -1) {
		if !negationRe.MatchString(clause[:loc[0]]) {
			return true
		}
	}
	return false
}

// issueWriteOps classifies the current request into the exact issue operations
// it permits. Unrelated mutations stay out even when the request mentions a
// ticket, and a bare imperative never creates one unless explicit tracking is
// configured for the thread/project.
func issueWriteOps(body string, targets []string, autoTrack bool) map[string]bool {
	ops := map[string]bool{}
	if strings.TrimSpace(body) == "" || noMutationRe.MatchString(body) {
		return ops
	}
	// A mention in the request is an explicit target for a later clause
	// ("fix @issue:f-… and close it"). It does not authorize a write by itself.
	targets = uniqueIssueIDs(append(append([]string(nil), targets...), issueIDsIn(body)...))
	hasTarget := len(targets) > 0
	for _, clause := range splitClauses(body) {
		if clauseBlocked(clause) {
			continue
		}
		if createRequested(clause) {
			ops["issue_create"] = true
		}
		if noteRequested(clause, hasTarget) {
			if noteWordRe.MatchString(clause) {
				ops["issue_note"] = true
			}
			if commentWordRe.MatchString(clause) {
				ops["issue_comment"] = true
			}
		}
		if claimRequested(clause, hasTarget) {
			ops["issue_claim"] = true
		}
		if assignRequested(clause, hasTarget) {
			ops["issue_assign"] = true
		}
		if closeRequested(clause, hasTarget) {
			ops["issue_close"] = true
		}
		if transitionRequested(clause, hasTarget) {
			ops["issue_transition"] = true
		}
		if updateRequested(clause, hasTarget) {
			ops["issue_update"] = true
		}
		if depRequested(clause) {
			ops["issue_dep"] = true
		}
		if matchUnnegated(clause, wakeupVerbRe) && issueIDRe.MatchString(clause) {
			ops["issue_wakeup"] = true
			ops["issue_wakeup_checkin"] = true
		}
	}
	if autoTrack && len(ops) == 0 && autoTrackTurn(body) {
		ops["issue_create"] = true
	}
	return ops
}

func createRequested(clause string) bool {
	if matchUnnegated(clause, createIndefRe) || matchUnnegated(clause, createTicketsRe) ||
		matchUnnegated(clause, createAsRe) || matchUnnegated(clause, createBacklogRe) {
		return true
	}
	if matchUnnegated(clause, trackVerbRe) && trackPhraseRe.MatchString(clause) {
		return true
	}
	return matchUnnegated(clause, convertVerbRe) && convertPhraseRe.MatchString(clause)
}

func noteRequested(clause string, hasTarget bool) bool {
	if !matchUnnegated(clause, noteRequestRe) {
		return false
	}
	if ticketTargetRe.MatchString(clause) {
		return true
	}
	// In a linked ticket thread a bare "add a progress note" targets the
	// thread; "add a comment to the code" stays code work.
	return hasTarget && !codeNounRe.MatchString(clause)
}

func claimRequested(clause string, hasTarget bool) bool {
	return ticketActionTarget(clause, hasTarget) && matchUnnegated(clause, claimVerbRe)
}

func assignRequested(clause string, hasTarget bool) bool {
	return ticketActionTarget(clause, hasTarget) && matchUnnegated(clause, assignVerbRe)
}

func closeRequested(clause string, hasTarget bool) bool {
	return ticketActionTarget(clause, hasTarget) && matchUnnegated(clause, closeVerbRe)
}

func transitionRequested(clause string, hasTarget bool) bool {
	if !ticketActionTarget(clause, hasTarget) {
		return false
	}
	return matchUnnegated(clause, transitionVerbRe) || matchUnnegated(clause, reopenVerbRe)
}

func updateRequested(clause string, hasTarget bool) bool {
	return ticketActionTarget(clause, hasTarget) && matchUnnegated(clause, updateVerbRe)
}

func ticketActionTarget(clause string, hasTarget bool) bool {
	if ticketTargetRe.MatchString(clause) {
		return true
	}
	// "close it" in a ticket thread targets the ticket; "close it" next to a
	// file/renderer/code noun is code work, not a ticket action.
	return hasTarget && deicticRe.MatchString(clause) && !codeNounRe.MatchString(clause)
}

func depRequested(clause string) bool {
	if !matchUnnegated(clause, depVerbRe) || !ticketTargetRe.MatchString(clause) {
		return false
	}
	lower := strings.ToLower(clause)
	return issueIDRe.MatchString(clause) || strings.Contains(lower, "ticket") || strings.Contains(lower, "backlog")
}

// autoTrackTurn recognizes implementation work that the explicit tracking
// setting may turn into tickets. Board-only clauses stay out.
func autoTrackTurn(body string) bool {
	for _, clause := range splitClauses(body) {
		if clauseBlocked(clause) || boardWriteText(clause) {
			continue
		}
		if matchUnnegated(clause, workVerbRe) {
			return true
		}
	}
	return false
}

// Board writes need a direct request. Ambiguous references stay read-only.
// /canvas is a language-independent opt-in, but only a write command on it
// authorizes a board change; /canvas show and /canvas-like prefixes do not.
var (
	boardNounRe      = regexp.MustCompile(`(?i)\b(cards?|nodes?|boards?|canvas)\b`)
	boardWriteVerbRe = regexp.MustCompile(`(?i)\b(add|create|insert|put|place|make|move|remove|delete|rename|reorder|arrange|organize|link|connect|sync|publish|post|send|update|change|edit)\b`)
	boardContextNoun = regexp.MustCompile(`(?i)\b(plans?|lists?|summar(?:y|ies)|reports?|breakdowns?|proposals?|specs?|checklists?|outlines?|notes?|comments?|descriptions?|explanations?|answers?|questions?|docs?|documents?|tickets?|issues?)\b`)
	boardDestination = regexp.MustCompile(`(?i)\b(to|onto|on|in|into|inside|within)\b`)
	boardCodeNoun    = regexp.MustCompile(`(?i)^(?:renderers?|components?|code|view|views|layouts?|logic|model|models|api|apis|schema|schemas|features?|pages?|screens?|ui|app|apps|plugins?|buttons?|drag|zoom|inspectors?|engines?|stores?|storage|editors?|packages?|types?|hooks?|tests?|css|styles?|files?|services?|clients?|servers?|workers?|daemons?|backend|frontend|sources?|implementations?|controllers?)\b`)
	boardFollowWord  = regexp.MustCompile(`(?i)^(?:['’]s\b|to|on|onto|into|in|at|from|for|with|below|above|under|near|next|again|now|please|then|so|and|or|but|as|status|title|body|text|label|labels|color|colour|position|size|name|parent|child|children|order|index|id|ids|x|y|width|height|note|notes|comment|comments|link|links|type|kind|priority)\b`)

	canvasWriteCmdRe = regexp.MustCompile(`(?i)^(?:publish|apply|create|add|put|place|move|remove|delete|rename|reorder|arrange|organi[sz]e|sync|promote|patch|update|change|edit|link|connect|post|send|draw|make|insert|write|build)\b`)
	canvasReadCmdRe  = regexp.MustCompile(`(?i)^(?:show|status|view|list|open|inspect|read|display|explain|describe|summari[sz]e|summary|board|state|snapshot|overview|what|how|why|which|who|when|where)\b`)
)

var boardWeakVerbs = map[string]bool{ //nolint:gochecknoglobals // read-only verb set, intentionally package-level.
	"add": true, "create": true, "insert": true, "put": true, "place": true,
	"make": true, "update": true, "change": true, "edit": true,
}

func boardIntent(body string) (bool, bool) {
	text := strings.TrimSpace(body)
	if ok, rest := canvasPrefix(text); ok {
		read, write := canvasCommand(rest)
		if write && noMutationRe.MatchString(text) {
			write = false
		}
		return read, write
	}
	if !boardReference(text) {
		return false, false
	}
	if noMutationRe.MatchString(text) {
		return true, false
	}
	for _, clause := range splitClauses(text) {
		if clauseBlocked(clause) {
			continue
		}
		if boardWriteText(clause) {
			return true, true
		}
	}
	return true, false
}

// canvasPrefix splits an explicit "/canvas" command from its argument. It only
// matches the command itself, not words such as "canvaslike".
func canvasPrefix(text string) (bool, string) {
	const prefix = "/canvas"
	if !strings.HasPrefix(strings.ToLower(text), prefix) {
		return false, text
	}
	if len(text) > len(prefix) {
		switch text[len(prefix)] {
		case ' ', '\t', ':', '-', ',':
		default:
			return false, text
		}
	}
	return true, strings.TrimSpace(text[len(prefix):])
}

func canvasCommand(rest string) (bool, bool) {
	text := strings.TrimSpace(strings.TrimLeft(rest, ":-,\t "))
	if text == "" {
		return true, false
	}
	if canvasWriteCmdRe.MatchString(text) {
		return true, true
	}
	if canvasReadCmdRe.MatchString(text) {
		return true, false
	}
	if boardWriteText(text) {
		return true, true
	}
	return true, false
}

// boardWriteText reports whether one clause asks for a board mutation. Each
// verb is checked against a preceding negation, and weak verbs ("add a plan for
// the board") must target the board rather than a context noun.
func boardWriteText(text string) bool {
	lower := strings.ToLower(text)
	for _, loc := range boardWriteVerbRe.FindAllStringSubmatchIndex(lower, -1) {
		if negationRe.MatchString(lower[:loc[0]]) {
			continue
		}
		verb := lower[loc[2]:loc[3]]
		rest := lower[loc[1]:]
		if end := strings.IndexAny(rest, ".!?;\n"); end >= 0 {
			rest = rest[:end]
		}
		if boardWeakVerbs[verb] {
			// "Make a plan for the board" names a plan, not a board target.
			if nounLoc := boardNounRe.FindStringIndex(rest); nounLoc != nil {
				before := rest[:nounLoc[0]]
				if boardContextNoun.MatchString(before) && !boardDestination.MatchString(before) {
					continue
				}
			}
		}
		if boardTargetIn(rest) {
			return true
		}
	}
	return false
}

// boardReference reports whether the text names board content rather than a
// compound such as "board renderer" or "card component".
func boardReference(text string) bool {
	for _, loc := range boardNounRe.FindAllStringIndex(text, -1) {
		rest := strings.TrimSpace(text[loc[1]:])
		if rest == "" || strings.ContainsRune(".!?\n;,)`", rune(rest[0])) {
			return true
		}
		if boardFollowWord.MatchString(rest) {
			return true
		}
		if boardCodeNoun.MatchString(rest) {
			continue
		}
		return true
	}
	return false
}

// boardTargetIn reports whether any board noun is the object of a mutation.
func boardTargetIn(text string) bool {
	for _, loc := range boardNounRe.FindAllStringIndex(text, -1) {
		rest := strings.TrimSpace(text[loc[1]:])
		if rest == "" || strings.ContainsRune(".!?\n;,)`", rune(rest[0])) {
			return true
		}
		if boardFollowWord.MatchString(rest) {
			return true
		}
	}
	return false
}
