import type { CanvasSuggestedAction } from '../../../types/canvas';

// Names must stay free of component imports so suggested-actions.ts can depend on them.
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

export interface BuildFlowAction {
  readonly name: BuildFlowActionName;
  readonly target: string | null;
}

export interface BuildFlowDeps {
  readonly boardId: () => string | null;
  readonly repoPath: () => string | null;
  readonly rootId: () => string | null;
  readonly latestRunId: () => string | null;
  readonly openThought: (thoughtId: string) => void;
  readonly openTracker: (jobOrRunId: string | null) => void;
  readonly openGantt: (boardId: string, rootId: string) => void;
  readonly acceptPlan: () => Promise<void>;
  readonly sendPrompt: (prompt: string) => void;
  readonly enqueueSubtreeBuild: (boardId: string, rootId: string) => Promise<string | null>;
  readonly enqueueVerify: (boardId: string, rootId: string) => Promise<string | null>;
  readonly retryRun: (boardId: string, runId: string) => Promise<string | null>;
  readonly archiveTree: (rootId: string) => Promise<string | null>;
  readonly notify: (kind: 'success' | 'error', message: string) => void;
}

export const SPLIT_TASKS_PROMPT =
  'Split the scoped feature card into buildable task cards (kind "task") on the Canvas: link each from the feature with a leads_to edge, order them with blocks edges, and give each acceptance criteria.';

export const DRAFT_PLAN_PROMPT =
  'Turn this conversation into a plan on the Canvas board: one feature card plus buildable task cards (kind "task"), each linked from the feature with a leads_to edge, ordered with blocks edges, and with acceptance criteria. Reply with the feature card id.';

export function isBuildFlowActionName(raw: string): raw is BuildFlowActionName {
  return (BUILD_FLOW_ACTION_NAMES as readonly string[]).includes(raw);
}

export function buildFlowActionFromSuggested(
  action: CanvasSuggestedAction,
): BuildFlowAction | null {
  if (action.kind !== 'action' || action.action === undefined) {
    return null;
  }
  if (!isBuildFlowActionName(action.action)) {
    return null;
  }
  const target = action.target?.trim() ?? '';
  return { name: action.action, target: target === '' ? null : target };
}

function requireBoard(deps: BuildFlowDeps): string | null {
  const board = deps.boardId();
  if (board === null || board === '') {
    deps.notify('error', 'No board selected');
    return null;
  }
  return board;
}

function requireBoardAndRoot(
  deps: BuildFlowDeps,
  root: string | null,
): { readonly board: string; readonly root: string } | null {
  const board = requireBoard(deps);
  if (board === null) {
    return null;
  }
  if (root === null || root === '') {
    deps.notify('error', 'No plan node yet');
    return null;
  }
  return { board, root };
}

async function settle(
  deps: BuildFlowDeps,
  pending: Promise<string | null>,
  successMessage: string,
): Promise<void> {
  const error = await pending;
  if (error !== null) {
    deps.notify('error', error);
    return;
  }
  deps.notify('success', successMessage);
}

export async function runBuildFlowAction(
  action: BuildFlowAction,
  deps: BuildFlowDeps,
): Promise<void> {
  const root = action.target ?? deps.rootId();

  switch (action.name) {
    case 'open_canvas': {
      if (root === null || root === '') {
        deps.notify('error', 'No plan node yet');
        return;
      }
      deps.openThought(root);
      return;
    }
    case 'open_tracker': {
      deps.openTracker(action.target ?? deps.latestRunId());
      return;
    }
    case 'open_gantt': {
      const ids = requireBoardAndRoot(deps, root);
      if (ids === null) {
        return;
      }
      deps.openGantt(ids.board, ids.root);
      return;
    }
    case 'accept_plan': {
      await deps.acceptPlan();
      return;
    }
    case 'split_tasks': {
      deps.sendPrompt(SPLIT_TASKS_PROMPT);
      return;
    }
    case 'draft_plan': {
      deps.sendPrompt(DRAFT_PLAN_PROMPT);
      return;
    }
    case 'build_subtree': {
      const ids = requireBoardAndRoot(deps, root);
      if (ids === null) {
        return;
      }
      await settle(deps, deps.enqueueSubtreeBuild(ids.board, ids.root), 'Build started');
      return;
    }
    case 'verify': {
      const ids = requireBoardAndRoot(deps, root);
      if (ids === null) {
        return;
      }
      await settle(deps, deps.enqueueVerify(ids.board, ids.root), 'Verify queued');
      return;
    }
    case 'retry_run': {
      const board = requireBoard(deps);
      if (board === null) {
        return;
      }
      const runId = action.target ?? deps.latestRunId();
      if (runId === null || runId === '') {
        deps.notify('error', 'No run to retry');
        return;
      }
      await settle(deps, deps.retryRun(board, runId), 'Retry queued');
      return;
    }
    case 'archive_tree': {
      const ids = requireBoardAndRoot(deps, root);
      if (ids === null) {
        return;
      }
      await settle(deps, deps.archiveTree(ids.root), 'Archived');
      return;
    }
  }
}
