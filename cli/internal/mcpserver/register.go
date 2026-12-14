package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolEnabled reports whether a tool name is in the enabled set.
func toolEnabled(enabled map[string]bool, name string) bool {
	return enabled[name]
}

// registerTools registers names using the process environment as the session
// config.
func registerTools(s *mcp.Server, names []string) {
	registerToolsWithConfig(s, names, SessionConfigFromEnv())
}

// registerToolsWithConfig registers names and binds cfg into every handler.
func registerToolsWithConfig(s *mcp.Server, names []string, cfg SessionConfig) {
	enabled := map[string]bool{}
	for _, n := range names {
		enabled[n] = true
	}
	registerMemTools(s, enabled, cfg)
	registerIssueTools(s, enabled, cfg)
	registerTeamTools(s, enabled, cfg)
	registerGraphTools(s, enabled, cfg)
	registerCanvasTools(s, enabled, cfg)
	registerProjectTools(s, enabled, cfg)
	registerConnectorTools(s, enabled, cfg)
	registerFlowTools(s, enabled, cfg)
	registerWikiTools(s, enabled, cfg)
	registerHomeTools(s, enabled, cfg)
	registerSyncTools(s, enabled, cfg)
	registerHTMLRenderTools(s, enabled, cfg)
}

func registerMemTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "mem_context") {
		addTool(s, cfg, "mem_context", "Load machine-wide memory context", handleMemContext)
	}
	if toolEnabled(enabled, "mem_search") {
		addTool(s, cfg, "mem_search", "FTS search observations", handleMemSearch)
	}
	if toolEnabled(enabled, "mem_save") {
		addTool(s, cfg, "mem_save", "Save an observation", handleMemSave)
	}
	if toolEnabled(enabled, "mem_session_summary") {
		addTool(s, cfg, "mem_session_summary", "Summarize open session", handleMemSessionSummary)
	}
	if toolEnabled(enabled, "mem_get_observation") {
		addTool(s, cfg, "mem_get_observation", "Get observation by id", handleMemGetObservation)
	}
	if toolEnabled(enabled, "mem_session_start") {
		addTool(s, cfg, "mem_session_start", "Start global memory session", handleMemSessionStart)
	}
	if toolEnabled(enabled, "mem_session_end") {
		addTool(s, cfg, "mem_session_end", "End open memory session", handleMemSessionEnd)
	}
	if toolEnabled(enabled, "mem_current_project") {
		addTool(s, cfg, "mem_current_project", "Detect project from cwd", handleMemCurrentProject)
	}
	if toolEnabled(enabled, "mem_stats") {
		addTool(s, cfg, "mem_stats", "Memory totals and project list", handleMemStats)
	}
	if toolEnabled(enabled, "mem_update") {
		addTool(s, cfg, "mem_update", "Update an observation", handleMemUpdate)
	}
	if toolEnabled(enabled, "mem_delete") {
		addTool(s, cfg, "mem_delete", "Soft-delete an observation", handleMemDelete)
	}
	if toolEnabled(enabled, "mem_timeline") {
		addTool(s, cfg, "mem_timeline", "Timeline around an observation", handleMemTimeline)
	}
	if toolEnabled(enabled, "mem_save_prompt") {
		addTool(s, cfg, "mem_save_prompt", "Save a prompt observation", handleMemSavePrompt)
	}
	if toolEnabled(enabled, "mem_suggest_topic_key") {
		addTool(s, cfg, "mem_suggest_topic_key", "Suggest topic_key from title", handleMemSuggestTopicKey)
	}
}

func registerIssueTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "issue_ready") {
		addTool(s, cfg, "issue_ready", "List ready issues", handleIssueReady)
	}
	if toolEnabled(enabled, "issue_show") {
		addTool(s, cfg, "issue_show", "Show one issue", handleIssueShow)
	}
	if toolEnabled(enabled, "issue_claim") {
		addTool(s, cfg, "issue_claim", "Claim an issue", handleIssueClaim)
	}
	if toolEnabled(enabled, "issue_close") {
		addTool(s, cfg, "issue_close", "Close an issue", handleIssueClose)
	}
	if toolEnabled(enabled, "issue_transition") {
		addTool(s, cfg, "issue_transition", "Transition an issue to a workflow status (backlog, open, active, "+
			"in_review, needs_testing, blocked, done, cancelled)", handleIssueTransition)
	}
	if toolEnabled(enabled, "issue_update") {
		addTool(s, cfg, "issue_update", "Update issue fields (title, body, acceptance, priority, kind, status, "+
			"parent_id, labels)", handleIssueUpdate)
	}
	if toolEnabled(enabled, "issue_list") {
		addTool(s, cfg, "issue_list", "List issues", handleIssueList)
	}
	if toolEnabled(enabled, "issue_create") {
		addTool(s, cfg, "issue_create", "Create an issue", handleIssueCreate)
	}
	if toolEnabled(enabled, "issue_dep") {
		addTool(s, cfg, "issue_dep", "Add issue dependency", handleIssueDep)
	}
	if toolEnabled(enabled, "issue_note") {
		addTool(s, cfg, "issue_note", "Add issue note", handleIssueNote)
	}
	if toolEnabled(enabled, "issue_assign") {
		addTool(s, cfg, "issue_assign", "Assign an issue", handleIssueAssign)
	}
	if toolEnabled(enabled, "issue_comment") {
		addTool(s, cfg, "issue_comment", "Post issue comment", handleIssueComment)
	}
	if toolEnabled(enabled, "issue_wakeup") {
		addTool(s, cfg, "issue_wakeup",
			"Manage issue wakeups (create|list|get|runs|disable|enable|trigger|delete|checkin)", handleIssueWakeup)
	}
	if toolEnabled(enabled, "issue_wakeup_checkin") {
		addTool(s, cfg, "issue_wakeup_checkin", "Silent wakeup check-in", handleIssueWakeupCheckin)
	}
}

func registerGraphTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "graph_smart") {
		addTool(s, cfg, "graph_smart", "One-call lookup grouped by process+community. "+
			"Budget tokens default 4000 max 16000; nodes default 40 max 200; snip adds source snippets (omitted otherwise).",
			handleGraphSmart)
	}
	if toolEnabled(enabled, "graph_context360") {
		addTool(s, cfg, "graph_context360", "Symbol bundle with community+processes+routes. "+
			"Same budget/nodes/snip caps as graph_smart.", handleGraphContext360)
	}
	if toolEnabled(enabled, "graph_impact") {
		addTool(s, cfg, "graph_impact", "Symbol blast radius, depth-grouped (depth default 3 max 10). "+
			"Same budget/nodes caps as graph_smart.", handleGraphImpact)
	}
	if toolEnabled(enabled, "graph_trace") {
		addTool(s, cfg, "graph_trace", "Directed path with per-hop kind+confidence. "+
			"Same budget/nodes caps as graph_smart.", handleGraphTrace)
	}
	if toolEnabled(enabled, "graph_detect_changes") {
		addTool(s, cfg, "graph_detect_changes", "Map git diff to symbols+processes. "+
			"Same budget/nodes caps as graph_smart.", handleGraphDetectChanges)
	}
	if toolEnabled(enabled, "graph_rename") {
		addTool(s, cfg, "graph_rename", "Dry-run rename occurrences (godnode refused unless include_gods). "+
			"Same budget/nodes caps as graph_smart.", handleGraphRename)
	}
	if toolEnabled(enabled, "graph_route_map") {
		addTool(s, cfg, "graph_route_map", "Routes joined to handlers. Same budget/nodes caps as graph_smart.",
			handleGraphRouteMap)
	}
	if toolEnabled(enabled, "graph_cypher") {
		addTool(s, cfg, "graph_cypher", "Read-only cypher-lite (LIMIT mandatory, default 50 max 200): "+
			"MATCH (a:Kind {name:\"x\"})-[e:calls|references]->(b) WHERE ... RETURN a,b LIMIT n. "+
			"Same budget/nodes caps as graph_smart.", handleGraphCypher)
	}
	if toolEnabled(enabled, "graph_god_nodes") {
		addTool(s, cfg, "graph_god_nodes", "Flagged hubs with degree+pagerank (top default 20 max 200). "+
			"Same budget/nodes caps as graph_smart.", handleGraphGodNodes)
	}
	if toolEnabled(enabled, "graph_build") {
		addTool(s, cfg, "graph_build", "Build the code graph index", handleGraphBuild)
	}
	if toolEnabled(enabled, "graph_status") {
		addTool(s, cfg, "graph_status", "Graph index status", handleGraphStatus)
	}
}

func registerCanvasTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "canvas_state") {
		addTool(s, cfg, "canvas_state", "Canvas board snapshot (thoughts+layout+edges+decisions). "+
			"Large boards are trimmed to fit agent limits; pass focus_ids (+depth) to zoom into a feature, "+
			"include_archived for archived cards", handleCanvasState)
	}
	if toolEnabled(enabled, "canvas_patch") {
		addTool(s, cfg, "canvas_patch", "Apply canvas patch events transactionally (create supports optional "+
			"parent_id/near_thought_id and x/y, auto-placed without stacking ~240x150 cards, >=264x180 clearance)",
			handleCanvasPatch)
	}
	if toolEnabled(enabled, "canvas_decide") {
		addTool(s, cfg, "canvas_decide", "Canvas classify|upsert|commit", handleCanvasDecide)
	}
	if toolEnabled(enabled, "flow_gate") {
		addTool(s, cfg, "flow_gate", "Evaluate a build-flow gate (shape|plan|approve|build|verify|ship): checks + "+
			"decision-model verdict (auto|ask|block) with reasons. Agents ask; the app advances.", handleFlowGate)
	}
	if toolEnabled(enabled, "canvas_promote") {
		addTool(s, cfg, "canvas_promote", "Canvas promote plan|commit (virtual guard, dry-run)", handleCanvasPromote)
	}
	if toolEnabled(enabled, "canvas_chat") {
		addTool(s, cfg, "canvas_chat", "Canvas agent chat (start|send|cancel|history|close)", handleCanvasChat)
	}
	if toolEnabled(enabled, "canvas_think") {
		addTool(s, cfg, "canvas_think",
			"Canvas think ops (split|cluster|sort|compare|merge|branch_create)", handleCanvasThink)
	}
	if toolEnabled(enabled, "canvas_handoff") {
		addTool(s, cfg, "canvas_handoff", "Build or dispatch execution context packet for a thought", handleCanvasHandoff)
	}
	if toolEnabled(enabled, "canvas_sync_status") {
		addTool(s, cfg, "canvas_sync_status", "Map board thoughts to linked Fabrik issue status", handleCanvasSyncStatus)
	}
	if toolEnabled(enabled, "canvas_autolink") {
		addTool(s, cfg, "canvas_autolink", "Canvas verify refs against graph and auto-link edges", handleCanvasAutolink)
	}
	if toolEnabled(enabled, "canvas_queue") {
		addTool(s, cfg, "canvas_queue", "Sequential build/verify queue "+
			"(list|enqueue|enqueue_subtree|start|process|pause|resume|cancel|retry|status)", handleCanvasQueue)
	}
	if toolEnabled(enabled, "thread_delegate") {
		addTool(s, cfg, "thread_delegate", "Spawn an async child subagent thread on the live host "+
			"(agent, prompt; optional provider|model|isolation shared|worktree|title)", handleThreadDelegate)
	}
	if toolEnabled(enabled, "thread_status") {
		addTool(s, cfg, "thread_status", "Delegated task status (task_id, or parent_session_id to list)", handleThreadStatus)
	}
	if toolEnabled(enabled, "thread_cancel") {
		addTool(s, cfg, "thread_cancel", "Cancel a delegated task (task_id)", handleThreadCancel)
	}
	if toolEnabled(enabled, "thread_read") {
		addTool(s, cfg, "thread_read", "Read a delegated task transcript (task_id, limit)", handleThreadRead)
	}
	if toolEnabled(enabled, "thread_worktree") {
		addTool(s, cfg, "thread_worktree",
			"Thread git worktree (action create|status|remove, branch_slug, force)", handleThreadWorktree)
	}
	if toolEnabled(enabled, "git_ship") {
		addTool(s, cfg, "git_ship", "Ship from chat "+
			"(action capabilities|commit|push|pr|merge, message, stage_all, set_upstream, title, body, base,"+
			"draft, remove_after)",
			handleGitShip)
	}
	if toolEnabled(enabled, "session_switch_agent") {
		addTool(s, cfg, "session_switch_agent", "Switch this chat session's primary agent for the next "+
			"turn in the same session (agent: plan|build|discuss|canvas|architect|dispatch|general, reason, "+
			"continue_prompt to queue the next turn). Switch here and announce it in one line instead of telling "+
			"the user to open a new session; ask first only when the switch would raise access from read-only to write.",
			handleSessionSwitchAgent)
	}
	if toolEnabled(enabled, "subagent_run") {
		addTool(s, cfg, "subagent_run", "Run one Fabrik subagent (explore|builder|tester|reviewer|... or canvas-*) "+
			"on a possibly cross-provider target. Common aliases (general, research, review, test, implement) "+
			"are accepted. target: '<instance>[:<model>]' e.g. 'vibe', "+
			"'vibe:devstral-2', 'opencode:opencode-go/deepseek-v4-flash'. Call subagent_targets to list. "+
			"Inherits the parent provider unless target/provider/model is given",
			handleSubagentRun)
	}
	if toolEnabled(enabled, "subagent_targets") {
		addTool(s, cfg, "subagent_targets", "List the subagent_run targets (built-in providers + agent "+
			"instances) with driver, enabled, healthy, default_model and models; pass an id as "+
			"subagent_run target '<id>[:<model>]'", handleSubagentTargets)
	}
}

func registerConnectorTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "mcp_discover") {
		addTool(s, cfg, "mcp_discover", "Discover local MCP servers (redacts secrets)", handleMCPDiscover)
	}
	if toolEnabled(enabled, "mcp_list_tools") {
		addTool(s, cfg, "mcp_list_tools", "List tools and schemas on a discovered MCP server", handleMCPListTools)
	}
	if toolEnabled(enabled, "mcp_call_tool") {
		addTool(s, cfg, "mcp_call_tool", "Invoke a read-only tool on a discovered MCP server", handleMCPCallTool)
	}
}

func registerFlowTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "flow_catalog") {
		addTool(s, cfg, "flow_catalog", "List available Flow Studio native tools, subagents, skills, and presets",
			handleFlowCatalog)
	}
	if toolEnabled(enabled, "flow_list") {
		addTool(s, cfg, "flow_list", "List workflow blueprints (optionally syncing .fabrik/flows/*.yaml)", handleFlowList)
	}
	if toolEnabled(enabled, "flow_get") {
		addTool(s, cfg, "flow_get", "Get one workflow blueprint and its parsed nodes/edges by slug", handleFlowGet)
	}
	if toolEnabled(enabled, "flow_validate") {
		addTool(s, cfg, "flow_validate", "Validate a workflow definition for port, config, and DAG correctness",
			handleFlowValidate)
	}
	if toolEnabled(enabled, "flow_save") {
		addTool(s, cfg, "flow_save",
			"Validate and save a workflow blueprint (writes .fabrik/flows/<slug>.yaml for repo scope)",
			handleFlowSave)
	}
	if toolEnabled(enabled, "flow_delete") {
		addTool(s, cfg, "flow_delete", "Delete a custom workflow blueprint by slug or id", handleFlowDelete)
	}
	if toolEnabled(enabled, "flow_sync") {
		addTool(s, cfg, "flow_sync", "Sync .fabrik/flows/*.yaml files into the local workflow store", handleFlowSync)
	}
	if toolEnabled(enabled, "flow_run") {
		addTool(s, cfg, "flow_run", "Execute a workflow by slug and return run and step outputs", handleFlowRun)
	}
	if toolEnabled(enabled, "flow_runs") {
		addTool(s, cfg, "flow_runs", "List recent workflow runs and step outputs", handleFlowRuns)
	}
}

func registerWikiTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "wiki_status") {
		addTool(s, cfg, "wiki_status", "Check repo wiki freshness, version, git SHA, and timestamp", handleWikiStatus)
	}
	if toolEnabled(enabled, "wiki_list") {
		addTool(s, cfg, "wiki_list", "List repo wiki pages, provenance, and discovered capabilities", handleWikiList)
	}
	if toolEnabled(enabled, "wiki_read") {
		addTool(s, cfg, "wiki_read",
			"Read a generated wiki page (or llms/llms-full) with live staleness info", handleWikiRead)
	}
	if toolEnabled(enabled, "wiki_search") {
		addTool(s, cfg, "wiki_search", "Fuzzy full-text search across repo wiki pages, headings, and capabilities",
			handleWikiSearch)
	}
	if toolEnabled(enabled, "wiki_build") {
		addTool(s, cfg, "wiki_build", "Generate or incrementally refresh repo wiki, llms.txt, fuzzy index, and static site",
			handleWikiBuild)
	}
	if toolEnabled(enabled, "wiki_ask") {
		addTool(s, cfg, "wiki_ask", "Answer a codebase question grounded in the wiki and code graph", handleWikiAsk)
	}
}

func registerHomeTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "fabrik_api") {
		addTool(s, cfg, "fabrik_api", "Describe the Fabrik home API operations (fabrik.<namespace>.<op>) "+
			"for scripts run with fabrik_exec", handleFabrikAPI)
	}
	if toolEnabled(enabled, "fabrik_exec") {
		addTool(s, cfg, "fabrik_exec", "Run a JS script against the Fabrik home API (fabrik.<namespace>.<op>); "+
			"read and additive ops run now, change and destructive ops are staged", handleFabrikExec)
	}
	if toolEnabled(enabled, "fabrik_changes") {
		addTool(s, cfg, "fabrik_changes", "List or discard staged Fabrik change sets (apply is done by the user in Fabrik)",
			handleFabrikChanges)
	}
}

func registerSyncTools(s *mcp.Server, enabled map[string]bool, cfg SessionConfig) {
	if toolEnabled(enabled, "sync_status") {
		addTool(s, cfg, "sync_status", "Show repo sync mode, remote, branch, and enabled stores", handleSyncStatus)
	}
	if toolEnabled(enabled, "sync_import") {
		addTool(s, cfg, "sync_import", "Hash-gated import of local .fabrik/export snapshots (never pushes)", handleSyncImport)
	}
}
