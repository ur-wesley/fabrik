/**
 * Static registry of all Flow Studio tool and subagent MDI icons.
 * Keeping every `i-mdi-*` token statically referenced inside `src/` ensures
 * Tailwind v4 + `@iconify/tailwind4` generates `--svg` CSS rules for every
 * catalog item returned dynamically from Go over Wails RPC.
 */
export const FLOW_ICON_BY_KIND: Readonly<Record<string, string>> = {
  // Triggers
  'trigger.manual': 'i-mdi-play-circle-outline',
  'trigger.git_hook': 'i-mdi-source-branch-check',
  'trigger.file_watch': 'i-mdi-file-eye-outline',
  'trigger.schedule': 'i-mdi-clock-outline',
  'trigger.webhook_event': 'i-mdi-webhook',
  'trigger.fabrik_event': 'i-mdi-lightning-bolt-outline',
  'trigger.issue_ready': 'i-mdi-checkbox-marked-circle-outline',
  'trigger.canvas_thought': 'i-mdi-graph-outline',
  'trigger.git_diff': 'i-mdi-source-commit',

  // Fabrik native tools
  'fabrik.graph_explore': 'i-mdi-molecule',
  'fabrik.wiki_ops': 'i-mdi-book-open-page-variant-outline',
  'fabrik.issue_ops': 'i-mdi-clipboard-list-outline',
  'fabrik.memory_ops': 'i-mdi-brain',
  'fabrik.git_worktree': 'i-mdi-source-branch-plus',

  // Control flow
  'control.quality_gate': 'i-mdi-check-decagram-outline',
  'control.human_cta': 'i-mdi-account-check-outline',
  'control.foreach_issue': 'i-mdi-repeat',
  'control.parallel_rollup': 'i-mdi-merge',
  'control.condition': 'i-mdi-source-branch',

  // Connectors & Sandbox
  'connector.mcp_tool': 'i-mdi-puzzle-outline',
  'connector.app_cli': 'i-mdi-console-line',
  'connector.http_request': 'i-mdi-earth',
  'connector.cross_repo': 'i-mdi-folder-swap-outline',
  'connector.notify': 'i-mdi-bell-ring-outline',
  'sandbox.unkernel': 'i-mdi-linux',

  // Subagents
  'subagent.explore': 'i-mdi-magnify',
  'subagent.researcher': 'i-mdi-book-search-outline',
  'subagent.briefer': 'i-mdi-file-document-outline',
  'subagent.canvas-context': 'i-mdi-folder-pound-outline',
  'subagent.visualize': 'i-mdi-view-dashboard-outline',
  'subagent.plan': 'i-mdi-map-outline',
  'subagent.planner': 'i-mdi-clipboard-text-outline',
  'subagent.backlog': 'i-mdi-format-list-bulleted',
  'subagent.canvas-architect': 'i-mdi-draw',
  'subagent.canvas-planner': 'i-mdi-calendar-edit',
  'subagent.canvas-tasks': 'i-mdi-checkbox-multiple-marked-outline',
  'subagent.canvas-discuss': 'i-mdi-forum-outline',
  'subagent.builder': 'i-mdi-hammer-wrench',
  'subagent.build': 'i-mdi-cog-outline',
  'subagent.tester': 'i-mdi-test-tube',
  'subagent.canvas-writer': 'i-mdi-pencil-outline',
  'subagent.reviewer': 'i-mdi-eye-outline',
  'subagent.security': 'i-mdi-shield-check-outline',
  'subagent.style-smells': 'i-mdi-broom',
  'subagent.orchestrator': 'i-mdi-transit-connection-variant',
  'subagent.canvas-dispatch': 'i-mdi-send-outline',
  'subagent.canvas-queue': 'i-mdi-tray-full',
  'subagent.canvas-fabrik': 'i-mdi-factory',
  'subagent.agent': 'i-mdi-robot-outline',
  'subagent.canvas': 'i-mdi-graph-outline',
  'subagent.cta': 'i-mdi-gesture-tap-button',
};

const DEFAULT_TOOL_ICON = 'i-mdi-cube-outline';
const DEFAULT_AGENT_ICON = 'i-mdi-robot-outline';

export function resolveFlowIcon(kind: string, serverIcon?: string): string {
  const mapped = FLOW_ICON_BY_KIND[kind];
  if (mapped) {
    return mapped;
  }
  if (serverIcon && serverIcon.trim() !== '') {
    return serverIcon;
  }
  return kind.startsWith('subagent.') ? DEFAULT_AGENT_ICON : DEFAULT_TOOL_ICON;
}
