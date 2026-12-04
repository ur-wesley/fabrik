export const BUILD_FLOW_ACTION_NAMES = [
  'open_canvas',
  'open_tracker',
  'open_gantt',
  'accept_plan',
  'build_subtree',
  'verify',
  'retry_run',
  'archive_tree',
  'split_tasks',
  'draft_plan',
] as const;

export type BuildFlowActionName = (typeof BUILD_FLOW_ACTION_NAMES)[number];

export function isBuildFlowActionName(raw: string): raw is BuildFlowActionName {
  return (BUILD_FLOW_ACTION_NAMES as readonly string[]).includes(raw);
}
