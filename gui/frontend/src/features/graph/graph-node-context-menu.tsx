import { For, Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';
import { isFormableToFeature, isSplittableKind, isTaskKind } from './inspector-header-actions';

/** Bound (thought-id already applied) menu callbacks. Missing = omit the item. */
export interface GraphNodeMenuCallbacks {
  readonly onOpenChat?: () => void;
  readonly onDiscuss?: () => void;
  readonly onMakeFeature?: () => void;
  readonly onSplit?: () => void;
  readonly onRollup?: () => void;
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

/**
 * Full card-action → menu items function. Kind gates mirror the quick-handle
 * strip (`GraphCardActions`) and the inspector gates (`isFormableToFeature`,
 * `isSplittableKind`, `isTaskKind`): `note`/`idea`/`root`/`discuss` show Form
 * Feature, `feature`/`spec`/`root`/`idea` show Split, `discuss`/`thread` show
 * Roll up, task kinds gate Materialize/Build on issue state, and Gantt needs a
 * feature-like kind, children, or jobs. A missing callback omits its item.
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
  if (callbacks.onOpenChat !== undefined) {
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
  if (isTaskKind(normalized) && !hasIssue && callbacks.onMaterialize !== undefined) {
    items.push({
      key: 'materialize',
      label: 'Materialize Issue',
      iconClass: 'i-mdi-checkbox-marked-outline',
      run: callbacks.onMaterialize,
    });
  }
  if (
    (isTaskKind(normalized) || normalized === 'spec') &&
    (hasIssue || normalized === 'spec') &&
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
  if (callbacks.onDebugFailed !== undefined) {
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
}

export function GraphNodeContextMenu(props: GraphNodeContextMenuProps): JSX.Element {
  const [local] = splitProps(props, ['kind', 'callbacks', 'context']);
  const items = (): readonly GraphNodeMenuItem[] =>
    getGraphNodeMenuItems(local.kind, local.callbacks, local.context ?? {});
  const mainItems = (): readonly GraphNodeMenuItem[] =>
    items().filter((item) => item.key !== 'delete');
  const destructiveItems = (): readonly GraphNodeMenuItem[] =>
    items().filter((item) => item.key === 'delete');
  return (
    <ContextMenuContent class="min-w-52">
      <For each={mainItems()}>
        {(item) => (
          <ContextMenuItem iconClass={item.iconClass} onSelect={() => item.run()}>
            {item.label}
          </ContextMenuItem>
        )}
      </For>
      <Show when={mainItems().length > 0 && destructiveItems().length > 0}>
        <ContextMenuSeparator />
      </Show>
      <For each={destructiveItems()}>
        {(item) => (
          <ContextMenuItem
            variant="destructive"
            iconClass={item.iconClass}
            onSelect={() => item.run()}
          >
            {item.label}
          </ContextMenuItem>
        )}
      </For>
    </ContextMenuContent>
  );
}
