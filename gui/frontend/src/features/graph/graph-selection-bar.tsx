import { For, Show, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { IconButton } from '../../components/ui/icon-button';
import type { GraphNodeMenuMove } from './graph-node-context-menu';
import type { SelectionCapabilities } from './graph-selection';
import { isChatAvailable } from '../../lib/embed';
import { STAGE_KINDS } from './inspector-header-actions';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphSelectionBarProps {
  readonly selectedIds: ReadonlySet<string>;
  readonly capabilities: SelectionCapabilities;
  readonly moveMenu?: GraphNodeMenuMove;
  readonly onOpenChat: (ids: readonly string[]) => void;
  readonly onConvertKind: (ids: readonly string[], nextKind: string) => void;
  readonly onMaterialize: (ids: readonly string[]) => void;
  readonly onBuild: (ids: readonly string[]) => void;
  readonly onBuildParallel?: (ids: readonly string[]) => void;
  readonly onVerify: (ids: readonly string[]) => void;
  readonly onFold: (ids: readonly string[], fold: boolean) => void;
  readonly onShip: (ids: readonly string[]) => void;
  readonly onArchive: (ids: readonly string[]) => void;
  readonly onDelete: (ids: readonly string[]) => void;
  readonly onClear: () => void;
}

/** Floating bottom action bar rendered whenever 2 or more canvas nodes are selected. */
export function GraphSelectionBar(props: GraphSelectionBarProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'selectedIds',
    'capabilities',
    'moveMenu',
    'onOpenChat',
    'onConvertKind',
    'onMaterialize',
    'onBuild',
    'onBuildParallel',
    'onVerify',
    'onFold',
    'onShip',
    'onArchive',
    'onDelete',
    'onClear',
  ]);
  const ids = (): readonly string[] => [...local.selectedIds];
  const count = (): number => local.selectedIds.size;
  const moveRefusal = (scope: 'node' | 'subtree'): string =>
    local.moveMenu?.disabledReasons[scope] ?? '';
  const moveLabel = (scope: 'node' | 'subtree'): string => {
    if (scope === 'node') {
      return local.moveMenu?.nodeLabel ?? `Move ${String(count())} nodes to project`;
    }
    return local.moveMenu?.subtreeLabel ?? `Move ${String(count())} subtrees to project`;
  };

  const renderMoveSub = (scope: 'node' | 'subtree', iconClass: string): JSX.Element => (
    <DropdownMenuSub
      onOpenChange={(open) => {
        if (open) {
          local.moveMenu?.onOpen();
        }
      }}
    >
      <DropdownMenuSubTrigger iconClass={iconClass}>{moveLabel(scope)}</DropdownMenuSubTrigger>
      <DropdownMenuSubContent>
        <Show when={moveRefusal(scope) !== ''}>
          <DropdownMenuItem disabled>{moveRefusal(scope)}</DropdownMenuItem>
        </Show>
        <Show when={moveRefusal(scope) === ''}>
          <Show when={local.moveMenu?.loading === true}>
            <DropdownMenuItem disabled>Loading projects…</DropdownMenuItem>
          </Show>
          <Show when={local.moveMenu?.loading !== true}>
            <For each={local.moveMenu?.projects ?? []}>
              {(project) => (
                <DropdownMenuSub>
                  <DropdownMenuSubTrigger>{project.title}</DropdownMenuSubTrigger>
                  <DropdownMenuSubContent>
                    <Show
                      when={project.boards.length > 0}
                      fallback={
                        <DropdownMenuItem
                          onSelect={() => local.moveMenu?.onPick(scope, project.id, null)}
                          disabled={!perms.can(Capability.CapEdit)}
                        >
                          Create board “{local.moveMenu?.createBoardTitle ?? ''}”
                        </DropdownMenuItem>
                      }
                    >
                      <For each={project.boards}>
                        {(board) => (
                          <DropdownMenuItem
                            onSelect={() => local.moveMenu?.onPick(scope, project.id, board.id)}
                            disabled={!perms.can(Capability.CapEdit)}
                          >
                            {board.title}
                          </DropdownMenuItem>
                        )}
                      </For>
                    </Show>
                  </DropdownMenuSubContent>
                </DropdownMenuSub>
              )}
            </For>
          </Show>
        </Show>
      </DropdownMenuSubContent>
    </DropdownMenuSub>
  );

  return (
    <GlassSurface
      data-selection-bar="true"
      class="pointer-events-auto absolute bottom-4 left-1/2 z-20 flex max-w-[min(56rem,94vw)] -translate-x-1/2 flex-wrap items-center gap-1.5 px-2.5 py-1.5 text-body"
    >
      <span class="tnum px-1 font-medium text-fg">{String(count())} selected</span>
      <span class="h-4 w-px bg-line" aria-hidden="true" />
      <Show when={isChatAvailable()}>
        <Button
          variant="primary"
          size="sm"
          onClick={() => local.onOpenChat(ids())}
          class="h-7 gap-1 px-2.5"
        >
          <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
          Chat
        </Button>
      </Show>
      <DropdownMenuRoot>
        <div class="flex items-center">
          <FastTip label="Start a combined Build chat for the selection">
            <Button
              variant="outline"
              size="sm"
              onClick={() => local.onBuild(ids())}
              class="h-7 gap-1 rounded-r-none border-r-0 px-2"
            >
              <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
              Build
            </Button>
          </FastTip>
          <DropdownMenuTrigger
            as={Button}
            variant="outline"
            size="sm"
            aria-label="More build options"
            class="h-7 rounded-l-none px-1"
          >
            <span class="i-mdi-chevron-down size-3.5 text-muted" aria-hidden="true" />
          </DropdownMenuTrigger>
        </div>
        <DropdownMenuContent class="min-w-64">
          <DropdownMenuItem iconClass="i-mdi-hammer-wrench" onSelect={() => local.onBuild(ids())}>
            Build combined ({String(count())})
          </DropdownMenuItem>
          <DropdownMenuItem
            iconClass="i-mdi-source-branch"
            onSelect={() => local.onBuildParallel?.(ids()) ?? local.onBuild(ids())}
          >
            Build each in parallel worktree chats
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenuRoot>
      <Show when={local.moveMenu !== undefined}>
        <DropdownMenuRoot>
          <DropdownMenuTrigger
            as={Button}
            variant="outline"
            size="sm"
            class="h-7 gap-1 px-2"
            onClick={() => local.moveMenu?.onOpen()}
          >
            <span class="i-mdi-file-move-outline size-3.5" aria-hidden="true" />
            Move
            <span class="i-mdi-chevron-down size-3.5 text-muted" aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent class="min-w-56">
            {renderMoveSub('node', 'i-mdi-file-move-outline')}
            {renderMoveSub('subtree', 'i-mdi-file-tree-outline')}
          </DropdownMenuContent>
        </DropdownMenuRoot>
      </Show>
      <DropdownMenuRoot>
        <DropdownMenuTrigger as={Button} variant="outline" size="sm" class="h-7 gap-1 px-2">
          <span class="i-mdi-tag-outline size-3.5" aria-hidden="true" />
          Stage
          <span class="i-mdi-chevron-down size-3.5 text-muted" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent class="min-w-44">
          <Show when={local.capabilities.formableFeatureIds.length > 0}>
            <DropdownMenuItem
              iconClass="i-mdi-star-four-points"
              onSelect={() => local.onConvertKind(local.capabilities.formableFeatureIds, 'feature')}
            >
              Form Feature ({String(local.capabilities.formableFeatureIds.length)})
            </DropdownMenuItem>
            <DropdownMenuSeparator />
          </Show>
          <For each={STAGE_KINDS}>
            {(kind) => (
              <DropdownMenuItem onSelect={() => local.onConvertKind(ids(), kind.value)}>
                {kind.label}
                {local.capabilities.commonKind === kind.value ? ' ✓' : ''}
              </DropdownMenuItem>
            )}
          </For>
        </DropdownMenuContent>
      </DropdownMenuRoot>
      <DropdownMenuRoot>
        <DropdownMenuTrigger as={Button} variant="outline" size="sm" class="h-7 gap-1 px-2">
          <span class="i-mdi-lightning-bolt-outline size-3.5" aria-hidden="true" />
          Actions
          <span class="i-mdi-chevron-down size-3.5 text-muted" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent class="min-w-52">
          <Show when={local.capabilities.materializableIds.length > 0}>
            <DropdownMenuItem
              iconClass="i-mdi-checkbox-marked-outline"
              onSelect={() => local.onMaterialize(local.capabilities.materializableIds)}
            >
              Materialize Issues ({String(local.capabilities.materializableIds.length)})
            </DropdownMenuItem>
          </Show>
          <Show when={local.capabilities.buildableIds.length > 0}>
            <DropdownMenuItem
              iconClass="i-mdi-hammer-wrench"
              onSelect={() => local.onBuild(local.capabilities.buildableIds)}
            >
              Build ({String(local.capabilities.buildableIds.length)})
            </DropdownMenuItem>
          </Show>
          <DropdownMenuItem
            iconClass="i-mdi-check-decagram-outline"
            onSelect={() => local.onVerify(ids())}
          >
            Verify ({String(count())})
          </DropdownMenuItem>
          <Show
            when={
              local.capabilities.foldableIds.length > 0 ||
              local.capabilities.unfoldableIds.length > 0
            }
          >
            <DropdownMenuSeparator />
          </Show>
          <Show when={local.capabilities.foldableIds.length > 0}>
            <DropdownMenuItem
              iconClass="i-mdi-unfold-less-horizontal"
              onSelect={() => local.onFold(local.capabilities.foldableIds, true)}
            >
              Fold Subtrees ({String(local.capabilities.foldableIds.length)})
            </DropdownMenuItem>
          </Show>
          <Show when={local.capabilities.unfoldableIds.length > 0}>
            <DropdownMenuItem
              iconClass="i-mdi-unfold-more-horizontal"
              onSelect={() => local.onFold(local.capabilities.unfoldableIds, false)}
            >
              Unfold Subtrees ({String(local.capabilities.unfoldableIds.length)})
            </DropdownMenuItem>
          </Show>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            iconClass="i-mdi-archive-check-outline"
            onSelect={() => local.onShip(ids())}
          >
            Ship &amp; Archive ({String(count())})
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenuRoot>
      <Button
        variant="outline"
        size="sm"
        onClick={() => local.onArchive(ids())}
        disabled={!perms.can(Capability.CapEdit)}
        title={perms.deniedTitle(Capability.CapEdit)}
        class="h-7 gap-1 px-2"
      >
        <span class="i-mdi-archive-outline size-3.5" aria-hidden="true" />
        Archive
      </Button>
      <Button
        variant="danger"
        size="sm"
        onClick={() => local.onDelete(ids())}
        disabled={!perms.can(Capability.CapEdit)}
        title={perms.deniedTitle(Capability.CapEdit)}
        class="h-7 gap-1 px-2"
      >
        <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
        Delete
      </Button>
      <FastTip label="Clear selection (Esc)">
        <IconButton
          size="sm"
          icon="i-mdi-close"
          label="Clear selection"
          onClick={local.onClear}
          class="size-7 text-muted hover:text-fg"
        />
      </FastTip>
    </GlassSurface>
  );
}
