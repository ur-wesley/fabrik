package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerTools(s *mcp.Server, names []string) {
	enabled := map[string]bool{}
	for _, n := range names {
		enabled[n] = true
	}
	if enabled["mem_context"] {
		addTool(s, "mem_context", "Load machine-wide memory context", handleMemContext)
	}
	if enabled["mem_search"] {
		addTool(s, "mem_search", "FTS search observations", handleMemSearch)
	}
	if enabled["mem_save"] {
		addTool(s, "mem_save", "Save an observation", handleMemSave)
	}
	if enabled["mem_session_summary"] {
		addTool(s, "mem_session_summary", "Summarize open session", handleMemSessionSummary)
	}
	if enabled["mem_get_observation"] {
		addTool(s, "mem_get_observation", "Get observation by id", handleMemGetObservation)
	}
	if enabled["mem_session_start"] {
		addTool(s, "mem_session_start", "Start global memory session", handleMemSessionStart)
	}
	if enabled["mem_session_end"] {
		addTool(s, "mem_session_end", "End open memory session", handleMemSessionEnd)
	}
	if enabled["mem_current_project"] {
		addTool(s, "mem_current_project", "Detect project from cwd", handleMemCurrentProject)
	}
	if enabled["mem_stats"] {
		addTool(s, "mem_stats", "Memory totals and project list", handleMemStats)
	}
	if enabled["mem_update"] {
		addTool(s, "mem_update", "Update an observation", handleMemUpdate)
	}
	if enabled["mem_delete"] {
		addTool(s, "mem_delete", "Soft-delete an observation", handleMemDelete)
	}
	if enabled["mem_timeline"] {
		addTool(s, "mem_timeline", "Timeline around an observation", handleMemTimeline)
	}
	if enabled["mem_save_prompt"] {
		addTool(s, "mem_save_prompt", "Save a prompt observation", handleMemSavePrompt)
	}
	if enabled["mem_suggest_topic_key"] {
		addTool(s, "mem_suggest_topic_key", "Suggest topic_key from title", handleMemSuggestTopicKey)
	}
	if enabled["issue_ready"] {
		addTool(s, "issue_ready", "List ready issues", handleIssueReady)
	}
	if enabled["issue_show"] {
		addTool(s, "issue_show", "Show one issue", handleIssueShow)
	}
	if enabled["issue_claim"] {
		addTool(s, "issue_claim", "Claim an issue", handleIssueClaim)
	}
	if enabled["issue_close"] {
		addTool(s, "issue_close", "Close an issue", handleIssueClose)
	}
	if enabled["issue_transition"] {
		addTool(s, "issue_transition", "Transition an issue to a workflow status (backlog, open, active, in_review, needs_testing, blocked, done, cancelled)", handleIssueTransition)
	}
	if enabled["issue_update"] {
		addTool(s, "issue_update", "Update issue fields (title, body, acceptance, priority, kind, status, parent_id, labels)", handleIssueUpdate)
	}
	if enabled["issue_list"] {
		addTool(s, "issue_list", "List issues", handleIssueList)
	}
	if enabled["issue_create"] {
		addTool(s, "issue_create", "Create an issue", handleIssueCreate)
	}
	if enabled["issue_dep"] {
		addTool(s, "issue_dep", "Add issue dependency", handleIssueDep)
	}
	if enabled["issue_note"] {
		addTool(s, "issue_note", "Add issue note", handleIssueNote)
	}
	if enabled["graph_smart"] {
		addTool(s, "graph_smart", "One-call lookup grouped by process+community. Budget tokens default 4000 max 16000; nodes default 40 max 200; snip adds source snippets (omitted otherwise).", handleGraphSmart)
	}
	if enabled["graph_context360"] {
		addTool(s, "graph_context360", "Symbol bundle with community+processes+routes. Same budget/nodes/snip caps as graph_smart.", handleGraphContext360)
	}
	if enabled["graph_impact"] {
		addTool(s, "graph_impact", "Symbol blast radius, depth-grouped (depth default 3 max 10). Same budget/nodes caps as graph_smart.", handleGraphImpact)
	}
	if enabled["graph_trace"] {
		addTool(s, "graph_trace", "Directed path with per-hop kind+confidence. Same budget/nodes caps as graph_smart.", handleGraphTrace)
	}
	if enabled["graph_detect_changes"] {
		addTool(s, "graph_detect_changes", "Map git diff to symbols+processes. Same budget/nodes caps as graph_smart.", handleGraphDetectChanges)
	}
	if enabled["graph_rename"] {
		addTool(s, "graph_rename", "Dry-run rename occurrences (godnode refused unless include_gods). Same budget/nodes caps as graph_smart.", handleGraphRename)
	}
	if enabled["graph_route_map"] {
		addTool(s, "graph_route_map", "Routes joined to handlers. Same budget/nodes caps as graph_smart.", handleGraphRouteMap)
	}
	if enabled["graph_cypher"] {
		addTool(s, "graph_cypher", "Read-only cypher-lite (LIMIT mandatory, default 50 max 200): MATCH (a:Kind {name:\"x\"})-[e:calls|references]->(b) WHERE ... RETURN a,b LIMIT n. Same budget/nodes caps as graph_smart.", handleGraphCypher)
	}
	if enabled["graph_god_nodes"] {
		addTool(s, "graph_god_nodes", "Flagged hubs with degree+pagerank (top default 20 max 200). Same budget/nodes caps as graph_smart.", handleGraphGodNodes)
	}
	if enabled["graph_build"] {
		addTool(s, "graph_build", "Build the code graph index", handleGraphBuild)
	}
	if enabled["canvas_state"] {
		addTool(s, "canvas_state", "Canvas board snapshot (thoughts+layout+edges+decisions). Large boards are trimmed to fit agent limits; pass focus_ids (+depth) to zoom into a feature, include_archived for archived cards", handleCanvasState)
	}
	if enabled["canvas_patch"] {
		addTool(s, "canvas_patch", "Apply canvas patch events transactionally (create supports optional parent_id/near_thought_id and x/y, auto-placed without stacking ~240x150 cards, >=264x180 clearance)", handleCanvasPatch)
	}
	if enabled["canvas_decide"] {
		addTool(s, "canvas_decide", "Canvas classify|upsert|commit", handleCanvasDecide)
	}
	if enabled["flow_gate"] {
		addTool(s, "flow_gate", "Evaluate a build-flow gate (shape|plan|approve|build|verify|ship): checks + decision-model verdict (auto|ask|block) with reasons. Agents ask; the app advances.", handleFlowGate)
	}
	if enabled["canvas_promote"] {
		addTool(s, "canvas_promote", "Canvas promote plan|commit (virtual guard, dry-run)", handleCanvasPromote)
	}
	if enabled["canvas_chat"] {
		addTool(s, "canvas_chat", "Canvas agent chat (start|send|cancel|history|close)", handleCanvasChat)
	}
	if enabled["canvas_think"] {
		addTool(s, "canvas_think", "Canvas think ops (split|cluster|sort|compare|merge|branch_create)", handleCanvasThink)
	}
	if enabled["canvas_handoff"] {
		addTool(s, "canvas_handoff", "Build or dispatch execution context packet for a thought", handleCanvasHandoff)
	}
	if enabled["canvas_sync_status"] {
		addTool(s, "canvas_sync_status", "Map board thoughts to linked Fabrik issue status", handleCanvasSyncStatus)
	}
	if enabled["canvas_autolink"] {
		addTool(s, "canvas_autolink", "Canvas verify refs against graph and auto-link edges", handleCanvasAutolink)
	}
	if enabled["canvas_queue"] {
		addTool(s, "canvas_queue", "Sequential build/verify queue (list|enqueue|cancel|process)", handleCanvasQueue)
	}
	if enabled["graph_status"] {
		addTool(s, "graph_status", "Graph index status", handleGraphStatus)
	}
	if enabled["mcp_discover"] {
		addTool(s, "mcp_discover", "Discover local MCP servers (redacts secrets)", handleMCPDiscover)
	}
	if enabled["mcp_list_tools"] {
		addTool(s, "mcp_list_tools", "List tools and schemas on a discovered MCP server", handleMCPListTools)
	}
	if enabled["mcp_call_tool"] {
		addTool(s, "mcp_call_tool", "Invoke a read-only tool on a discovered MCP server", handleMCPCallTool)
	}
	if enabled["flow_catalog"] {
		addTool(s, "flow_catalog", "List available Flow Studio native tools, subagents, skills, and presets", handleFlowCatalog)
	}
	if enabled["flow_list"] {
		addTool(s, "flow_list", "List workflow blueprints (optionally syncing .fabrik/flows/*.yaml)", handleFlowList)
	}
	if enabled["flow_get"] {
		addTool(s, "flow_get", "Get one workflow blueprint and its parsed nodes/edges by slug", handleFlowGet)
	}
	if enabled["flow_validate"] {
		addTool(s, "flow_validate", "Validate a workflow definition for port, config, and DAG correctness", handleFlowValidate)
	}
	if enabled["flow_save"] {
		addTool(s, "flow_save", "Validate and save a workflow blueprint (writes .fabrik/flows/<slug>.yaml for repo scope)", handleFlowSave)
	}
	if enabled["flow_delete"] {
		addTool(s, "flow_delete", "Delete a custom workflow blueprint by slug or id", handleFlowDelete)
	}
	if enabled["flow_sync"] {
		addTool(s, "flow_sync", "Sync .fabrik/flows/*.yaml files into the local workflow store", handleFlowSync)
	}
	if enabled["flow_run"] {
		addTool(s, "flow_run", "Execute a workflow by slug and return run and step outputs", handleFlowRun)
	}
	if enabled["flow_runs"] {
		addTool(s, "flow_runs", "List recent workflow runs and step outputs", handleFlowRuns)
	}
	if enabled["wiki_status"] {
		addTool(s, "wiki_status", "Check repo wiki freshness, version, git SHA, and timestamp", handleWikiStatus)
	}
	if enabled["wiki_list"] {
		addTool(s, "wiki_list", "List repo wiki pages, provenance, and discovered capabilities", handleWikiList)
	}
	if enabled["wiki_read"] {
		addTool(s, "wiki_read", "Read a generated wiki page (or llms/llms-full) with live staleness info", handleWikiRead)
	}
	if enabled["wiki_search"] {
		addTool(s, "wiki_search", "Fuzzy full-text search across repo wiki pages, headings, and capabilities", handleWikiSearch)
	}
	if enabled["wiki_build"] {
		addTool(s, "wiki_build", "Generate or incrementally refresh repo wiki, llms.txt, fuzzy index, and static site", handleWikiBuild)
	}
	if enabled["wiki_ask"] {
		addTool(s, "wiki_ask", "Answer a codebase question grounded in the wiki and code graph", handleWikiAsk)
	}
	if enabled["fabrik_api"] {
		addTool(s, "fabrik_api", "Describe the Fabrik home API operations (fabrik.<namespace>.<op>) for scripts run with fabrik_exec", handleFabrikAPI)
	}
	if enabled["fabrik_exec"] {
		addTool(s, "fabrik_exec", "Run a JS script against the Fabrik home API (fabrik.<namespace>.<op>); read and additive ops run now, change and destructive ops are staged", handleFabrikExec)
	}
	if enabled["fabrik_changes"] {
		addTool(s, "fabrik_changes", "List or discard staged Fabrik change sets (apply is done by the user in Fabrik)", handleFabrikChanges)
	}
}
