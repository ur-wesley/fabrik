package mcpserver

import (
	"context"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

const serverInstructions = `1. mem_current_project then mem_context (cwd project full bodies; other ` +
	`projects titles). mem_search is machine-wide.
2. Code & architecture questions: consult wiki_read/wiki_search (when .fabrik/wiki exists) and ` +
	`graph_smart (when .fabrik/graph.db exists); do not grep the whole repo first.
3. Work queue: issue_claim (omit id for claim-next) → issue_show → implement → ` +
	`issue_transition (in_review / needs_testing) or issue_close (as assignee).
4. Hand off with mem_session_summary and mem_save for durable decisions.
5. Shared repo: human or script runs fabrik sync (git push); call sync_status/sync_import to merge ` +
	`a plain git pull into local stores. MCP sync_import never pushes.
6. Fabrik itself (Quick Reach, settings, docs, cross-project issues/memory): call fabrik_api, ` +
	`then fabrik_exec with a short JS script against fabrik.*.`

// NewServer builds the standalone stdio server: every handler resolves the
// repository and FABRIK_* policy from the process environment, exactly like a
// single-session fabrik process.
func NewServer() *mcp.Server {
	return NewServerWithConfig(SessionConfigFromEnv())
}

// NewServerWithConfig builds one MCP server whose handlers resolve the working
// directory and FABRIK_* policy from cfg (injected into every tool call's
// context) instead of the process globals. Several servers built with
// different configs can run concurrently in one process.
func NewServerWithConfig(cfg SessionConfig) *mcp.Server {
	impl := &mcp.Implementation{Name: "fabrik", Version: version.Get()}
	if len(cfg.Tools) == 0 && strings.EqualFold(strings.TrimSpace(cfg.RawTools), "chat") {
		srv := mcp.NewServer(impl, &mcp.ServerOptions{Instructions: chatInstructions})
		registerChatTools(srv, cfg)
		return srv
	}
	srv := mcp.NewServer(impl, &mcp.ServerOptions{Instructions: serverInstructions})
	registerToolsWithConfig(srv, enabledToolNamesForConfig(cfg), cfg)
	registerWikiResourcesWithConfig(srv, cfg)
	return srv
}

func Run(ctx context.Context) error {
	defer closeMCPChat()
	defer connectors.ClosePooledSessions()
	memory.EnableSharedPool(true)
	return runStdio(ctx, NewServer(), os.Stdin, os.Stdout)
}

func EnabledToolNames() []string {
	return ParseToolsSpec(os.Getenv("FABRIK_MCP_TOOLS"))
}

func allTools() []string {
	names := append([]string(nil), defaultTools...)
	names = append(names, extraTools...)
	return names
}

var defaultTools = []string{ //nolint:gochecknoglobals // read-only default tool table, intentionally package-level.
	"mem_current_project",
	"mem_context",
	"mem_search",
	"mem_get_observation",
	"mem_save",
	"mem_session_summary",
	"issue_ready",
	"issue_show",
	"issue_claim",
	"issue_transition",
	"issue_close",
	"agent_list",
	"squad_list",
	"squad_briefs",
	"squad_activity",
	"graph_smart",
	"wiki_read",
	"wiki_search",
	"fabrik_api",
	"fabrik_exec",
	"fabrik_changes",
	"chat_render_html",
	"sync_status",
	"sync_import",
}

var extraTools = []string{ //nolint:gochecknoglobals // read-only extra tool table, intentionally package-level.
	"mem_session_start",
	"mem_session_end",
	"mem_stats",
	"mem_update",
	"mem_delete",
	"mem_timeline",
	"mem_save_prompt",
	"mem_suggest_topic_key",
	"issue_list",
	"issue_create",
	"issue_update",
	"issue_dep",
	"issue_note",
	"issue_assign",
	"issue_comment",
	"issue_wakeup",
	"issue_wakeup_checkin",
	"graph_context360",
	"graph_impact",
	"graph_trace",
	"graph_detect_changes",
	"graph_rename",
	"graph_route_map",
	"graph_cypher",
	"graph_god_nodes",
	"graph_build",
	"graph_status",
	"canvas_state",
	"canvas_patch",
	"canvas_decide",
	"canvas_promote",
	"canvas_chat",
	"canvas_think",
	"canvas_autolink",
	"canvas_handoff",
	"canvas_sync_status",
	"canvas_queue",
	"thread_delegate",
	"thread_status",
	"thread_cancel",
	"thread_read",
	"thread_worktree",
	"git_ship",
	"session_switch_agent",
	"project_create",
	"session_move_project",
	"subagent_run",
	"subagent_targets",
	"flow_gate",
	"mcp_discover",
	"mcp_list_tools",
	"mcp_call_tool",
	"flow_catalog",
	"flow_list",
	"flow_get",
	"flow_validate",
	"flow_save",
	"flow_delete",
	"flow_sync",
	"flow_run",
	"flow_runs",
	"wiki_status",
	"wiki_list",
	"wiki_build",
	"wiki_ask",
}

var knownTools = map[string]bool{ //nolint:gochecknoglobals // read-only tool allow-list, intentionally package-level.
	"mem_context": true, "mem_search": true, "mem_save": true, "mem_session_summary": true,
	"mem_get_observation": true, "mem_session_start": true, "mem_session_end": true,
	"mem_current_project": true, "mem_stats": true,
	"mem_update": true, "mem_delete": true, "mem_timeline": true,
	"mem_save_prompt": true, "mem_suggest_topic_key": true,
	"issue_ready": true, "issue_show": true, "issue_claim": true, "issue_transition": true, "issue_close": true,
	"issue_list": true, "issue_create": true, "issue_update": true, "issue_dep": true, "issue_note": true,
	"issue_assign": true, "issue_comment": true,
	"issue_wakeup": true, "issue_wakeup_checkin": true,
	"agent_list": true, "squad_list": true, "squad_briefs": true, "squad_activity": true,
	"graph_smart": true, "graph_context360": true, "graph_impact": true,
	"graph_trace": true, "graph_detect_changes": true, "graph_rename": true,
	"graph_route_map": true, "graph_cypher": true, "graph_god_nodes": true,
	"graph_build": true, "graph_status": true,
	"canvas_state": true, "canvas_patch": true, "canvas_decide": true,
	"canvas_promote": true, "canvas_chat": true, "canvas_think": true,
	"canvas_autolink": true,
	"flow_gate":       true,
	"canvas_handoff":  true, "canvas_sync_status": true, "canvas_queue": true,
	"thread_delegate": true, "thread_status": true, "thread_cancel": true,
	"thread_read": true, "thread_worktree": true, "git_ship": true,
	"subagent_run": true, "subagent_targets": true,
	"mcp_discover": true, "mcp_list_tools": true, "mcp_call_tool": true,
	"flow_catalog": true, "flow_list": true, "flow_get": true,
	"flow_validate": true, "flow_save": true, "flow_delete": true,
	"flow_sync": true, "flow_run": true, "flow_runs": true,
	"wiki_status": true, "wiki_list": true, "wiki_read": true, "wiki_search": true, "wiki_build": true, "wiki_ask": true,
	"fabrik_api": true, "fabrik_exec": true, "fabrik_changes": true,
	"chat_render_html": true,
	"sync_status":      true, "sync_import": true, "session_switch_agent": true,
	"project_create": true, "session_move_project": true,
}
