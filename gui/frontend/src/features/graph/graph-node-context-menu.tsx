import { For, Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
} from '../../components/ui/context-menu';
import { isFormableToFeature, isSplittableKind, isTaskKind } from './inspector-header-actions';
import { isChatAvailable } from '../../lib/embed';
import type { SwarmTarget } from './graph-swarm-links';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphNodeMenuMoveProject {
  readonly id: string;
  readonly title: string;
  readonly boards: readonly { readonly id: string; readonly title: string }[];
}

/** Bound cross-project move submenus. Missing = omit both items. */
export interface GraphNodeMenuMove {
  readonly nodeLabel: string;
  readonly subtreeLabel: string;
  readonly disabledReasons: { readonly node: string | null; readonly subtree: string | null };
  readonly loading: boolean;
  readonly projects: readonly GraphNodeMenuMoveProject[];
  readonly onOpen: () => void;
  readonly onPick: (scope: 'node' | 'subtree', projectId: string, boardId: string | null) => void;
  readonly createBoardTitle: string;
}

/** Bound (thought-id already applied) menu callbacks. Missing = omit the item. */
export interface GraphNodeMenuCallbacks {
  readonly onOpenChat?: () => void;
  readonly onDiscuss?: () => void;
  readonly onMakeFeature?: () => void;
  readonly onSplit?: () => void;
  readonly onRollup?: () => void;
  readonly onOpenIssue?: () => void;
  readonly onMaterialize?: () => void;
  readonly onBuild?: () => void;
  readonly onVerify?: () => void;
  readonly onDebugFailed?: () => void;
  readonly onOpenGantt?: () => void;
  readonly onSelectSubtree?: () => void;
  readonly onToggleFold?: () => void;
  readonly onCopyTitle?: () => void;
  readonly onCopyId?: () => void;
  readonly onCopyFileRefs?: () => void;
  readonly onShipArchive?: () => void;
  readonly onArchiveTree?: () => void;
  readonly onDelete?: () => void;
}

export interface GraphNodeMenuItem {
  readonly key:
    | 'chat'
    | 'discuss'
    | 'feature'
    | 'split'
    | 'rollup'
    | 'open-issue'
    | 'materialize'
    | 'build'
    | 'verify'
    | 'debug'
    | 'gantt'
    | 'select-subtree'
    | 'fold'
    | 'copy-title'
    | 'copy-id'
    | 'copy-file-refs'
    | 'ship'
    | 'archive-tree'
    | 'delete';
  readonly label: string;
  readonly iconClass: string;
  readonly destructive?: boolean;
  readonly run: () => void;
}

/** Structural context for kind + state gates. All fields optional for pure unit tests. */
export interface GraphNodeMenuContext {
  readonly hasIssue?: boolean;
  readonly hasChildren?: boolean;
  readonly totalJobs?: number;
  readonly folded?: boolean;
}

// Node menu items that change the graph (ship, archive, delete). Other items stay available to view-only devices.
const EDIT_NODE_ITEM_KEYS: ReadonlySet<string> = new Set(['ship', 'archive-tree', 'delete']);

function isEditNodeItem(key: string): boolean {
  return EDIT_NODE_ITEM_KEYS.has(key);
}

/**
 * Full card-action → menu items function. Kind gates mirror the quick-handle
 * strip (`GraphCardActions`) and the inspector gates (`isFormableToFeature`,
 * `isSplittableKind`, `isTaskKind`): `note`/`idea`/`root`/`discuss` show Form
 * Feature, `feature`/`spec`/`root`/`idea` show Split, `discuss`/`thread` show
 * Roll up, task kinds gate Materialize on issue state, and Gantt needs a
 * feature-like kind, children, or jobs. Build is available on every actionable
 * card kind (`idea`, `feature`, `spec`, `task`, `todo-draft`, `note`, `root`,
 * `build`) and spawns a new Build chat. A missing callback omits its item.
 */
export function getGraphNodeMenuItems(
  kind: string,
  callbacks: GraphNodeMenuCallbacks,
  context: GraphNodeMenuContext = {},
): readonly GraphNodeMenuItem[] {
  const normalized = kind.trim().toLowerCase();
  const hasIssue = context.hasIssue === true;
  const hasChildren = context.hasChildren === true;
  const folded = context.folded === true;
  const totalJobs = context.totalJobs ?? 0;
  const items: GraphNodeMenuItem[] = [];
  if (callbacks.onOpenChat !== undefined && isChatAvailable()) {
    items.push({
      key: 'chat',
      label: 'Open Chat',
      iconClass: 'i-mdi-forum-outline',
      run: callbacks.onOpenChat,
    });
  }
  if (callbacks.onDiscuss !== undefined) {
    items.push({
      key: 'discuss',
      label: 'Discuss',
      iconClass: 'i-mdi-call-split',
      run: callbacks.onDiscuss,
    });
  }
  if (isFormableToFeature(normalized) && callbacks.onMakeFeature !== undefined) {
    items.push({
      key: 'feature',
      label: 'Form Feature',
      iconClass: 'i-mdi-star-four-points',
      run: callbacks.onMakeFeature,
    });
  }
  if (isSplittableKind(normalized) && callbacks.onSplit !== undefined) {
    items.push({
      key: 'split',
      label: 'Split into Tasks',
      iconClass: 'i-mdi-source-branch',
      run: callbacks.onSplit,
    });
  }
  if ((normalized === 'discuss' || normalized === 'thread') && callbacks.onRollup !== undefined) {
    items.push({
      key: 'rollup',
      label: 'Roll up Outcome',
      iconClass: 'i-mdi-call-merge',
      run: callbacks.onRollup,
    });
  }
  if (hasIssue && callbacks.onOpenIssue !== undefined) {
    items.push({
      key: 'open-issue',
      label: 'Open Issue',
      iconClass: 'i-mdi-checkbox-marked-outline',
      run: callbacks.onOpenIssue,
    });
  }
  if (isTaskKind(normalized) && !hasIssue && callbacks.onMaterialize !== undefined) {
    items.push({
      key: 'materialize',
      label: 'Materialize Issue',
      iconClass: 'i-mdi-checkbox-marked-outline',
      run: callbacks.onMaterialize,
    });
  }
  if (
    (normalized === 'idea' ||
      normalized === 'feature' ||
      normalized === 'spec' ||
      normalized === 'task' ||
      normalized === 'todo-draft' ||
      normalized === 'note' ||
      normalized === 'root' ||
      normalized === 'build') &&
    callbacks.onBuild !== undefined
  ) {
    items.push({
      key: 'build',
      label: 'Build',
      iconClass: 'i-mdi-hammer-wrench',
      run: callbacks.onBuild,
    });
  }
  if (callbacks.onVerify !== undefined) {
    items.push({
      key: 'verify',
      label: 'Verify',
      iconClass: 'i-mdi-check-decagram-outline',
      run: callbacks.onVerify,
    });
  }
  if (callbacks.onDebugFailed !== undefined && isChatAvailable()) {
    items.push({
      key: 'debug',
      label: 'Debug',
      iconClass: 'i-mdi-bug-outline',
      run: callbacks.onDebugFailed,
    });
  }
  if (
    (normalized === 'root' ||
      normalized === 'feature' ||
      normalized === 'spec' ||
      hasChildren ||
      totalJobs > 0) &&
    callbacks.onOpenGantt !== undefined
  ) {
    items.push({
      key: 'gantt',
      label: 'Gantt',
      iconClass: 'i-mdi-chart-gantt',
      run: callbacks.onOpenGantt,
    });
  }
  if (callbacks.onSelectSubtree !== undefined) {
    items.push({
      key: 'select-subtree',
      label: 'Select Subtree',
      iconClass: 'i-mdi-select-all',
      run: callbacks.onSelectSubtree,
    });
  }
  if ((hasChildren || folded) && callbacks.onToggleFold !== undefined) {
    items.push({
      key: 'fold',
      label: folded ? 'Unfold Subtree' : 'Fold Subtree',
      iconClass: folded ? 'i-mdi-unfold-more-horizontal' : 'i-mdi-unfold-less-horizontal',
      run: callbacks.onToggleFold,
    });
  }
  if (callbacks.onCopyTitle !== undefined) {
    items.push({
      key: 'copy-title',
      label: 'Copy Title',
      iconClass: 'i-mdi-format-title',
      run: callbacks.onCopyTitle,
    });
  }
  if (callbacks.onCopyId !== undefined) {
    items.push({
      key: 'copy-id',
      label: 'Copy Node ID',
      iconClass: 'i-mdi-identifier',
      run: callbacks.onCopyId,
    });
  }
  if (callbacks.onCopyFileRefs !== undefined) {
    items.push({
      key: 'copy-file-refs',
      label: 'Copy File Refs',
      iconClass: 'i-mdi-file-multiple-outline',
      run: callbacks.onCopyFileRefs,
    });
  }
  if (callbacks.onShipArchive !== undefined) {
    items.push({
      key: 'ship',
      label: 'Ship',
      iconClass: 'i-mdi-archive-check-outline',
      run: callbacks.onShipArchive,
    });
  }
  if (callbacks.onArchiveTree !== undefined) {
    items.push({
      key: 'archive-tree',
      label: 'Archive Tree',
      iconClass: 'i-mdi-archive-outline',
      run: callbacks.onArchiveTree,
    });
  }
  if (callbacks.onDelete !== undefined) {
    items.push({
      key: 'delete',
      label: 'Delete Node',
      iconClass: 'i-mdi-delete-outline',
      destructive: true,
      run: callbacks.onDelete,
    });
  }
  return items;
}

export interface GraphNodeContextMenuProps {
  readonly kind: string;
  readonly callbacks: GraphNodeMenuCallbacks;
  readonly context?: GraphNodeMenuContext;
  readonly move?: GraphNodeMenuMove;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onRunWithSwarm?: (agentRef: string) => void;
}

export function GraphNodeContextMenu(props: GraphNodeContextMenuProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'kind',
    'callbacks',
    'context',
    'move',
    'swarmTargets',
    'onRunWithSwarm',
  ]);
  const items = (): readonly GraphNodeMenuItem[] =>
    getGraphNodeMenuItems(local.kind, local.callbacks, local.context ?? {});
  const mainItems = (): readonly GraphNodeMenuItem[] =>
    items().filter((item) => item.key !== 'delete');
  const destructiveItems = (): readonly GraphNodeMenuItem[] =>
    items().filter((item) => item.key === 'delete');
  const shipIndex = (): number => {
    const index = mainItems().findIndex((item) => item.key === 'ship');
    return index === -1 ? mainItems().length : index;
  };
  const beforeMoveItems = (): readonly GraphNodeMenuItem[] => mainItems().slice(0, shipIndex());
  const afterMoveItems = (): readonly GraphNodeMenuItem[] => mainItems().slice(shipIndex());
  const hasMove = (): boolean => local.move !== undefined;
  const swarmTargets = (): readonly SwarmTarget[] => local.swarmTargets ?? [];
  const showSwarmMenu = (): boolean =>
    swarmTargets().length > 0 && local.onRunWithSwarm !== undefined;
  const moveRefusal = (scope: 'node' | 'subtree'): string =>
    local.move?.disabledReasons[scope] ?? '';
  const moveLabel = (scope: 'node' | 'subtree'): string => {
    if (scope === 'node') {
      return local.move?.nodeLabel ?? 'Move node to project';
    }
    return local.move?.subtreeLabel ?? 'Move subtree to project';
  };

  const renderMoveItems = (scope: 'node' | 'subtree'): JSX.Element => (
    <ContextMenuSubContent>
      <Show when={moveRefusal(scope) !== ''}>
        <ContextMenuItem disabled>{moveRefusal(scope)}</ContextMenuItem>
      </Show>
      <Show when={moveRefusal(scope) === ''}>
        <Show when={local.move?.loading === true}>
          <ContextMenuItem disabled>Loading projects…</ContextMenuItem>
        </Show>
        <Show when={local.move?.loading !== true}>
          <For each={local.move?.projects ?? []}>
            {(project) => (
              <ContextMenuSub>
                <ContextMenuSubTrigger>{project.title}</ContextMenuSubTrigger>
                <ContextMenuSubContent>
                  <Show
                    when={project.boards.length > 0}
                    fallback={
                      <ContextMenuItem
                        onSelect={() => local.move?.onPick(scope, project.id, null)}
                        disabled={!perms.can(Capability.CapEdit)}
                      >
                        Create board “{local.move?.createBoardTitle ?? ''}”
                      </ContextMenuItem>
                    }
                  >
                    <For each={project.boards}>
                      {(board) => (
                        <ContextMenuItem
                          onSelect={() => local.move?.onPick(scope, project.id, board.id)}
                          disabled={!perms.can(Capability.CapEdit)}
                        >
                          {board.title}
                        </ContextMenuItem>
                      )}
                    </For>
                  </Show>
                </ContextMenuSubContent>
              </ContextMenuSub>
            )}
          </For>
        </Show>
      </Show>
    </ContextMenuSubContent>
  );

  const renderMoveSub = (scope: 'node' | 'subtree', iconClass: string): JSX.Element => (
    <ContextMenuSub
      onOpenChange={(open) => {
        if (open) {
          local.move?.onOpen();
        }
      }}
    >
      <ContextMenuSubTrigger iconClass={iconClass}>{moveLabel(scope)}</ContextMenuSubTrigger>
      {renderMoveItems(scope)}
    </ContextMenuSub>
  );

  return (
    <ContextMenuContent class="min-w-52">
      <For each={beforeMoveItems()}>
        {(item) => (
          <ContextMenuItem
            iconClass={item.iconClass}
            disabled={isEditNodeItem(item.key) && !perms.can(Capability.CapEdit)}
            onSelect={() => item.run()}
          >
            {item.label}
          </ContextMenuItem>
        )}
      </For>
      <Show when={hasMove()}>
        <Show when={beforeMoveItems().length > 0}>
          <ContextMenuSeparator />
        </Show>
        {renderMoveSub('node', 'i-mdi-file-move-outline')}
        {renderMoveSub('subtree', 'i-mdi-file-tree-outline')}
        <Show when={afterMoveItems().length > 0}>
          <ContextMenuSeparator />
        </Show>
      </Show>
      <For each={afterMoveItems()}>
        {(item) => (
          <ContextMenuItem
            iconClass={item.iconClass}
            disabled={isEditNodeItem(item.key) && !perms.can(Capability.CapEdit)}
            onSelect={() => item.run()}
          >
            {item.label}
          </ContextMenuItem>
        )}
      </For>
      <Show when={showSwarmMenu()}>
        <Show when={mainItems().length > 0 || hasMove()}>
          <ContextMenuSeparator />
        </Show>
        <ContextMenuSub>
          <ContextMenuSubTrigger iconClass="i-mdi-account-group-outline">
            Run with Squad / Agent
          </ContextMenuSubTrigger>
          <ContextMenuSubContent>
            <For each={swarmTargets().filter((target) => target.kind === 'squad')}>
              {(target) => (
                <ContextMenuItem
                  iconClass="i-mdi-account-group-outline"
                  disabled={!perms.can(Capability.CapRun)}
                  onSelect={() => local.onRunWithSwarm?.(target.ref)}
                >
                  {target.label}
                </ContextMenuItem>
              )}
            </For>
            <Show
              when={
                swarmTargets().some((target) => target.kind === 'squad') &&
                swarmTargets().some((target) => target.kind === 'agent')
              }
            >
              <ContextMenuSeparator />
            </Show>
            <For each={swarmTargets().filter((target) => target.kind === 'agent')}>
              {(target) => (
                <ContextMenuItem
                  iconClass="i-mdi-account-outline"
                  disabled={!perms.can(Capability.CapRun)}
                  onSelect={() => local.onRunWithSwarm?.(target.ref)}
                >
                  {target.label}
                </ContextMenuItem>
              )}
            </For>
          </ContextMenuSubContent>
        </ContextMenuSub>
      </Show>
      <Show when={(mainItems().length > 0 || showSwarmMenu()) && destructiveItems().length > 0}>
        <ContextMenuSeparator />
      </Show>
      <For each={destructiveItems()}>
        {(item) => (
          <ContextMenuItem
            variant="destructive"
            iconClass={item.iconClass}
            disabled={!perms.can(Capability.CapEdit)}
            onSelect={() => item.run()}
          >
            {item.label}
          </ContextMenuItem>
        )}
      </For>
    </ContextMenuContent>
  );
}
