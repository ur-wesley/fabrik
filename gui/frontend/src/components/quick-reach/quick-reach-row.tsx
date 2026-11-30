import { For, Show, splitProps, type JSX } from 'solid-js';
import {
  canPreviewInRepoViewer,
  copyTargetToClipboard,
  kindDisplayLabel,
  resolveAccentClasses,
} from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type { QuickReachGroup, QuickReachItem } from '../../types/quick-reach';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { RowButton } from '../ui/row-button';
import { QuickReachIcon } from './quick-reach-icon';
import { QuickReachStackIcon } from './quick-reach-stack-icon';
import { Button } from '../ui/button';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from '../ui/context-menu';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';

export const QUICK_REACH_DRAG_MIME = 'application/x-fabrik-quickreach-item';

export interface QuickReachRowProps {
  readonly item: QuickReachItem;
  readonly groups: readonly QuickReachGroup[];
  readonly repoPath: string | null;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly manualSortable: boolean;
  readonly onLaunch: (
    item: QuickReachItem,
    actionOverride?: 'default' | 'open' | 'editor' | 'reveal' | 'terminal' | 'viewer',
  ) => void;
  readonly onCustomize: (item: QuickReachItem) => void;
  readonly onTogglePinRail: (item: QuickReachItem) => void;
  readonly onToggleScope: (item: QuickReachItem) => void;
  readonly onMoveToGroup: (item: QuickReachItem, groupId: string) => void;
  readonly onMoveStep: (item: QuickReachItem, delta: -1 | 1) => void;
  readonly onDelete: (item: QuickReachItem) => void;
  readonly onDropOnRow: (draggedId: string, targetItem: QuickReachItem) => void;
}

export function QuickReachRow(props: QuickReachRowProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'groups',
    'repoPath',
    'activeProjectKey',
    'activeProjectLabel',
    'manualSortable',
    'onLaunch',
    'onCustomize',
    'onTogglePinRail',
    'onToggleScope',
    'onMoveToGroup',
    'onMoveStep',
    'onDelete',
    'onDropOnRow',
  ]);

  const accent = (): ReturnType<typeof resolveAccentClasses> =>
    resolveAccentClasses(local.item.color);
  const canReveal = (): boolean =>
    local.item.kind !== 'url' && local.item.kind !== 'command' && local.item.kind !== 'stack';
  const canViewer = (): boolean =>
    (local.item.kind === 'file' || local.item.kind === 'image') &&
    canPreviewInRepoViewer(local.item.target, local.repoPath);
  const canTerminal = (): boolean =>
    local.item.kind === 'dir' || local.item.kind === 'binary' || local.item.kind === 'command';
  const isScoped = (): boolean => local.item.project_key.trim() !== '';

  const renderMenuBody = (kind: 'context' | 'dropdown'): JSX.Element => {
    const Item = kind === 'context' ? ContextMenuItem : DropdownMenuItem;
    const Sep = kind === 'context' ? ContextMenuSeparator : DropdownMenuSeparator;
    const Sub = kind === 'context' ? ContextMenuSub : DropdownMenuSub;
    const SubTrig = kind === 'context' ? ContextMenuSubTrigger : DropdownMenuSubTrigger;
    const SubCont = kind === 'context' ? ContextMenuSubContent : DropdownMenuSubContent;
    return (
      <>
        <Item iconClass="i-mdi-play-outline" onSelect={() => local.onLaunch(local.item, 'default')}>
          {local.item.kind === 'binary' ||
          local.item.kind === 'command' ||
          local.item.kind === 'stack'
            ? 'Launch'
            : 'Open'}
        </Item>
        <Show when={local.item.kind === 'file' || local.item.kind === 'dir'}>
          <Item iconClass="i-mdi-open-in-new" onSelect={() => local.onLaunch(local.item, 'editor')}>
            Open in Code Editor
          </Item>
        </Show>
        <Show when={canViewer()}>
          <Item iconClass="i-mdi-eye-outline" onSelect={() => local.onLaunch(local.item, 'viewer')}>
            Preview in File Viewer
          </Item>
        </Show>
        <Show when={canTerminal()}>
          <Item iconClass="i-mdi-console" onSelect={() => local.onLaunch(local.item, 'terminal')}>
            Open in Fabrik Terminal
          </Item>
        </Show>
        <Show when={canReveal()}>
          <Item
            iconClass="i-mdi-folder-open-outline"
            onSelect={() => local.onLaunch(local.item, 'reveal')}
          >
            Reveal in Explorer
          </Item>
        </Show>
        <Sep />
        <Item
          iconClass={local.item.pinned_to_rail ? 'i-mdi-pin-off-outline' : 'i-mdi-pin-outline'}
          onSelect={() => local.onTogglePinRail(local.item)}
        >
          {local.item.pinned_to_rail ? 'Unpin from Collapsed Rail' : 'Pin to Collapsed Rail'}
        </Item>
        <Sub>
          <SubTrig iconClass="i-mdi-folder-move-outline">Move to Group</SubTrig>
          <SubCont>
            <Item onSelect={() => local.onMoveToGroup(local.item, '')}>Ungrouped</Item>
            <For each={local.groups}>
              {(grp) => (
                <Item iconClass={grp.icon} onSelect={() => local.onMoveToGroup(local.item, grp.id)}>
                  {grp.name}
                </Item>
              )}
            </For>
          </SubCont>
        </Sub>
        <Show when={local.activeProjectKey !== '' || isScoped()}>
          <Item
            iconClass={isScoped() ? 'i-mdi-earth' : 'i-mdi-folder-outline'}
            onSelect={() => local.onToggleScope(local.item)}
          >
            {isScoped() ? 'Make Global' : `Scope to ${local.activeProjectLabel}`}
          </Item>
        </Show>
        <Show when={local.manualSortable}>
          <Item iconClass="i-mdi-arrow-up" onSelect={() => local.onMoveStep(local.item, -1)}>
            Move Up
          </Item>
          <Item iconClass="i-mdi-arrow-down" onSelect={() => local.onMoveStep(local.item, 1)}>
            Move Down
          </Item>
        </Show>
        <Sep />
        <Item
          iconClass="i-mdi-content-copy"
          onSelect={() => copyTargetToClipboard(local.item.target)}
        >
          Copy Path / Target
        </Item>
        <Item iconClass="i-mdi-tune" onSelect={() => local.onCustomize(local.item)}>
          Customize…
        </Item>
        <Item
          variant="destructive"
          iconClass="i-mdi-trash-can-outline"
          onSelect={() => local.onDelete(local.item)}
        >
          Delete
        </Item>
      </>
    );
  };

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="li"
        draggable={local.manualSortable}
        onDragStart={(event: DragEvent) => {
          if (!local.manualSortable) {
            return;
          }
          event.dataTransfer?.setData(QUICK_REACH_DRAG_MIME, local.item.id);
          if (event.dataTransfer !== null) {
            event.dataTransfer.effectAllowed = 'move';
          }
        }}
        onDragOver={(event: DragEvent) => {
          if (
            local.manualSortable &&
            event.dataTransfer?.types.includes(QUICK_REACH_DRAG_MIME) === true
          ) {
            event.preventDefault();
          }
        }}
        onDrop={(event: DragEvent) => {
          const draggedId = event.dataTransfer?.getData(QUICK_REACH_DRAG_MIME) ?? '';
          if (draggedId !== '' && draggedId !== local.item.id) {
            event.preventDefault();
            event.stopPropagation();
            local.onDropOnRow(draggedId, local.item);
          }
        }}
        class="group flex items-center gap-1 rounded-card border border-card-line bg-card px-1.5 py-1 text-card-fg transition-colors hover:border-accent/40"
      >
        <RowButton
          onClick={() => local.onLaunch(local.item)}
          aria-label={`Launch ${local.item.label}`}
          class="min-w-0 flex-1 gap-2.5 px-1 py-0.5 outline-hidden focus-visible:ring-2 focus-visible:ring-accent"
        >
          <Show
            when={local.item.kind === 'stack' && local.item.stack_id !== ''}
            fallback={
              <QuickReachIcon
                kind={local.item.kind}
                target={local.item.target}
                workingDir={local.item.working_dir}
                customIcon={local.item.icon}
                repoPath={local.repoPath}
                class="size-9"
              />
            }
          >
            <QuickReachStackIcon
              stackId={local.item.stack_id}
              customIcon={local.item.icon}
              repoPath={local.repoPath}
              size="lg"
            />
          </Show>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <Show when={local.item.color !== 'default'}>
                <span class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)} />
              </Show>
              <TruncateTooltip
                title={`${local.item.label} — ${local.item.target}`}
                triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
              >
                {local.item.label}
              </TruncateTooltip>
            </div>
            <div class="flex items-center gap-1.5 text-meta">
              <span class="truncate">{kindDisplayLabel(local.item.kind)}</span>
              <Show when={isScoped()}>
                <span class="truncate text-accent-text">· {local.activeProjectLabel}</span>
              </Show>
            </div>
          </div>
        </RowButton>

        <div class="flex shrink-0 items-center opacity-70 transition-opacity group-hover:opacity-100">
          <Show when={local.item.pinned_to_rail}>
            <FastTip label="Pinned to collapsed rail">
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Unpin ${local.item.label} from rail`}
                onClick={() => local.onTogglePinRail(local.item)}
                class="size-6 text-accent-text"
              >
                <span class="i-mdi-pin size-3.5" aria-hidden="true" />
              </Button>
            </FastTip>
          </Show>
          <DropdownMenuRoot>
            <DropdownMenuTrigger
              as={Button}
              variant="ghost"
              size="icon"
              aria-label={`Actions for ${local.item.label}`}
              class="size-6"
            >
              <span class="i-mdi-dots-vertical size-3.5" aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent>{renderMenuBody('dropdown')}</DropdownMenuContent>
          </DropdownMenuRoot>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>{renderMenuBody('context')}</ContextMenuContent>
    </ContextMenuRoot>
  );
}
