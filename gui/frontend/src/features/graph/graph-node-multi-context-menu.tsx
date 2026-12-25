import { For, Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
} from '../../components/ui/context-menu';
import type { GraphNodeMenuMove } from './graph-node-context-menu';
import type { SelectionCapabilities } from './graph-selection';
import { isChatAvailable } from '../../lib/embed';
import { STAGE_KINDS } from './inspector-header-actions';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphNodeMultiContextMenuProps {
  readonly selectedIds: ReadonlySet<string>;
  readonly capabilities: SelectionCapabilities;
  readonly move?: GraphNodeMenuMove;
  readonly onOpenChat?: (ids: readonly string[]) => void;
  readonly onConvertKind?: (ids: readonly string[], nextKind: string) => void;
  readonly onMaterialize?: (ids: readonly string[]) => void;
  readonly onBuild?: (ids: readonly string[]) => void;
  readonly onVerify?: (ids: readonly string[]) => void;
  readonly onFold?: (ids: readonly string[], fold: boolean) => void;
  readonly onShip?: (ids: readonly string[]) => void;
  readonly onArchive?: (ids: readonly string[]) => void;
  readonly onDelete?: (ids: readonly string[]) => void;
  readonly onClearSelection?: () => void;
}

/** Right-click context menu shown when right-clicking any card inside a multi-selection. */
export function GraphNodeMultiContextMenu(props: GraphNodeMultiContextMenuProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'selectedIds',
    'capabilities',
    'move',
    'onOpenChat',
    'onConvertKind',
    'onMaterialize',
    'onBuild',
    'onVerify',
    'onFold',
    'onShip',
    'onArchive',
    'onDelete',
    'onClearSelection',
  ]);
  const ids = (): readonly string[] => [...local.selectedIds];
  const count = (): number => local.selectedIds.size;
  const moveRefusal = (scope: 'node' | 'subtree'): string =>
    local.move?.disabledReasons[scope] ?? '';
  const moveLabel = (scope: 'node' | 'subtree'): string => {
    if (scope === 'node') {
      return local.move?.nodeLabel ?? `Move ${String(count())} nodes to project`;
    }
    return local.move?.subtreeLabel ?? `Move ${String(count())} subtrees to project`;
  };

  const renderMoveSub = (scope: 'node' | 'subtree', iconClass: string): JSX.Element => (
    <ContextMenuSub
      onOpenChange={(open) => {
        if (open) {
          local.move?.onOpen();
        }
      }}
    >
      <ContextMenuSubTrigger iconClass={iconClass}>{moveLabel(scope)}</ContextMenuSubTrigger>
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
    </ContextMenuSub>
  );

  return (
    <ContextMenuContent class="min-w-56">
      <Show when={local.onOpenChat !== undefined && isChatAvailable()}>
        <ContextMenuItem iconClass="i-mdi-forum-outline" onSelect={() => local.onOpenChat?.(ids())}>
          Open Chat ({String(count())} nodes)
        </ContextMenuItem>
      </Show>
      <Show
        when={local.onConvertKind !== undefined && local.capabilities.formableFeatureIds.length > 0}
      >
        <ContextMenuItem
          iconClass="i-mdi-star-four-points"
          onSelect={() => local.onConvertKind?.(local.capabilities.formableFeatureIds, 'feature')}
        >
          Form Feature ({String(local.capabilities.formableFeatureIds.length)})
        </ContextMenuItem>
      </Show>
      <Show when={local.onConvertKind !== undefined}>
        <ContextMenuSub>
          <ContextMenuSubTrigger iconClass="i-mdi-tag-outline">
            Change Stage ({String(count())})
          </ContextMenuSubTrigger>
          <ContextMenuSubContent>
            <For each={STAGE_KINDS}>
              {(kind) => (
                <ContextMenuItem onSelect={() => local.onConvertKind?.(ids(), kind.value)}>
                  {kind.label}
                  {local.capabilities.commonKind === kind.value ? ' ✓' : ''}
                </ContextMenuItem>
              )}
            </For>
          </ContextMenuSubContent>
        </ContextMenuSub>
      </Show>
      <Show
        when={local.onMaterialize !== undefined && local.capabilities.materializableIds.length > 0}
      >
        <ContextMenuItem
          iconClass="i-mdi-checkbox-marked-outline"
          onSelect={() => local.onMaterialize?.(local.capabilities.materializableIds)}
        >
          Materialize Issues ({String(local.capabilities.materializableIds.length)})
        </ContextMenuItem>
      </Show>
      <Show when={local.onBuild !== undefined && local.capabilities.buildableIds.length > 0}>
        <ContextMenuItem
          iconClass="i-mdi-hammer-wrench"
          onSelect={() => local.onBuild?.(local.capabilities.buildableIds)}
        >
          Build ({String(local.capabilities.buildableIds.length)})
        </ContextMenuItem>
      </Show>
      <Show when={local.onVerify !== undefined}>
        <ContextMenuItem
          iconClass="i-mdi-check-decagram-outline"
          onSelect={() => local.onVerify?.(ids())}
        >
          Verify ({String(count())})
        </ContextMenuItem>
      </Show>
      <Show when={local.onFold !== undefined && local.capabilities.foldableIds.length > 0}>
        <ContextMenuItem
          iconClass="i-mdi-unfold-less-horizontal"
          onSelect={() => local.onFold?.(local.capabilities.foldableIds, true)}
        >
          Fold Subtrees ({String(local.capabilities.foldableIds.length)})
        </ContextMenuItem>
      </Show>
      <Show when={local.onFold !== undefined && local.capabilities.unfoldableIds.length > 0}>
        <ContextMenuItem
          iconClass="i-mdi-unfold-more-horizontal"
          onSelect={() => local.onFold?.(local.capabilities.unfoldableIds, false)}
        >
          Unfold Subtrees ({String(local.capabilities.unfoldableIds.length)})
        </ContextMenuItem>
      </Show>
      <Show when={local.move !== undefined}>
        <ContextMenuSeparator />
        {renderMoveSub('node', 'i-mdi-file-move-outline')}
        {renderMoveSub('subtree', 'i-mdi-file-tree-outline')}
      </Show>
      <Show when={local.onShip !== undefined || local.onArchive !== undefined}>
        <ContextMenuSeparator />
        <Show when={local.onShip !== undefined}>
          <ContextMenuItem
            iconClass="i-mdi-archive-check-outline"
            onSelect={() => local.onShip?.(ids())}
            disabled={!perms.can(Capability.CapEdit)}
          >
            Ship &amp; Archive ({String(count())})
          </ContextMenuItem>
        </Show>
        <Show when={local.onArchive !== undefined}>
          <ContextMenuItem
            iconClass="i-mdi-archive-outline"
            onSelect={() => local.onArchive?.(ids())}
            disabled={!perms.can(Capability.CapEdit)}
          >
            Archive ({String(count())})
          </ContextMenuItem>
        </Show>
      </Show>
      <Show when={local.onClearSelection !== undefined}>
        <ContextMenuSeparator />
        <ContextMenuItem iconClass="i-mdi-select-off" onSelect={() => local.onClearSelection?.()}>
          Clear Selection
        </ContextMenuItem>
      </Show>
      <Show when={local.onDelete !== undefined}>
        <ContextMenuSeparator />
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-delete-outline"
          onSelect={() => local.onDelete?.(ids())}
          disabled={!perms.can(Capability.CapEdit)}
        >
          Delete {String(count())} nodes
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}
