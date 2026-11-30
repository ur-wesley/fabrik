import { For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import {
  type QuickReachGroupMode,
  type QuickReachPanelTab,
  type QuickReachScopeFilter,
  type QuickReachSortMode,
  toQuickReachPanelTab,
} from '../../types/quick-reach';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { Input } from '../ui/input';
import { SegmentedControl } from '../ui/segmented-control';

const SORT_OPTIONS: readonly { readonly mode: QuickReachSortMode; readonly label: string }[] = [
  { mode: 'manual', label: 'Manual' },
  { mode: 'name', label: 'Name (A–Z)' },
  { mode: 'kind', label: 'Type' },
  { mode: 'recent', label: 'Recently Used' },
  { mode: 'frequent', label: 'Most Used' },
];

const GROUP_MODE_OPTIONS: readonly {
  readonly mode: QuickReachGroupMode;
  readonly label: string;
}[] = [
  { mode: 'custom', label: 'Custom Groups' },
  { mode: 'kind', label: 'By Type' },
  { mode: 'flat', label: 'Flat List' },
];

export interface QuickReachControlsProps {
  readonly countBadge: number;
  readonly runningCount: number;
  readonly collapsed: boolean;
  readonly panelTab: QuickReachPanelTab;
  readonly sortMode: QuickReachSortMode;
  readonly groupMode: QuickReachGroupMode;
  readonly scopeFilter: QuickReachScopeFilter;
  readonly activeRepoKey: string;
  readonly projectLabel: string;
  readonly query: string;
  readonly onQueryInput: (next: string) => void;
  readonly onSearchRef: (el: HTMLInputElement) => void;
  readonly onPickPaths: (mode: 'file' | 'dir') => void;
  readonly onAddItem: (defaultKind: 'binary' | 'url') => void;
  readonly onNewGroup: () => void;
  readonly onOpenStackManager: () => void;
  readonly onOpenBundle: () => void;
  readonly onSetSortMode: (mode: QuickReachSortMode) => void;
  readonly onSetGroupMode: (mode: QuickReachGroupMode) => void;
  readonly onSetPanelTab: (tab: QuickReachPanelTab) => void;
  readonly onSetScopeFilter: (scope: QuickReachScopeFilter) => void;
  readonly onToggleCollapse?: () => void;
}

export function QuickReachControls(props: QuickReachControlsProps): JSX.Element {
  const [local] = splitProps(props, [
    'countBadge',
    'runningCount',
    'collapsed',
    'panelTab',
    'sortMode',
    'groupMode',
    'scopeFilter',
    'activeRepoKey',
    'projectLabel',
    'query',
    'onQueryInput',
    'onSearchRef',
    'onPickPaths',
    'onAddItem',
    'onNewGroup',
    'onOpenStackManager',
    'onOpenBundle',
    'onSetSortMode',
    'onSetGroupMode',
    'onSetPanelTab',
    'onSetScopeFilter',
    'onToggleCollapse',
  ]);

  return (
    <>
      <div class="flex shrink-0 items-center gap-1 border-b border-line-subtle px-2.5 py-1.5">
        <span
          class="i-mdi-lightning-bolt-outline size-4 shrink-0 text-accent-text"
          aria-hidden="true"
        />
        <p class="min-w-0 flex-1 truncate text-label">Quick Reach</p>
        <span class="rounded-pill bg-fg/8 px-1.5 py-0.5 text-meta font-medium text-muted tnum">
          {local.countBadge}
        </span>

        <DropdownMenuRoot>
          <FastTip label="Add to Quick Reach">
            <DropdownMenuTrigger
              as={Button}
              variant="ghost"
              size="icon"
              aria-label="Add Quick Reach entry"
              class="size-7"
            >
              <span class="i-mdi-plus size-4" aria-hidden="true" />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent>
            <DropdownMenuItem
              iconClass="i-mdi-file-plus-outline"
              onSelect={() => local.onPickPaths('file')}
            >
              Add File(s)…
            </DropdownMenuItem>
            <DropdownMenuItem
              iconClass="i-mdi-folder-plus-outline"
              onSelect={() => local.onPickPaths('dir')}
            >
              Add Folder(s)…
            </DropdownMenuItem>
            <DropdownMenuItem
              iconClass="i-mdi-rocket-launch-outline"
              onSelect={() => local.onAddItem('binary')}
            >
              Add Binary / Command…
            </DropdownMenuItem>
            <DropdownMenuItem iconClass="i-mdi-web" onSelect={() => local.onAddItem('url')}>
              Add URL / Link…
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem iconClass="i-mdi-folder-multiple-outline" onSelect={local.onNewGroup}>
              New Group…
            </DropdownMenuItem>
            <DropdownMenuItem iconClass="i-mdi-layers-plus" onSelect={local.onOpenStackManager}>
              Workspace Launcher (Stacks)…
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem iconClass="i-mdi-swap-horizontal" onSelect={local.onOpenBundle}>
              Export / Import JSON…
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>

        <DropdownMenuRoot>
          <FastTip label="Sort & grouping options">
            <DropdownMenuTrigger
              as={Button}
              variant="ghost"
              size="icon"
              aria-label="Quick Reach sort and group options"
              class="size-7"
            >
              <span class="i-mdi-sort-variant size-4" aria-hidden="true" />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent>
            <For each={SORT_OPTIONS}>
              {(opt) => (
                <DropdownMenuItem
                  iconClass={local.sortMode === opt.mode ? 'i-mdi-check' : undefined}
                  onSelect={() => local.onSetSortMode(opt.mode)}
                >
                  Sort: {opt.label}
                </DropdownMenuItem>
              )}
            </For>
            <DropdownMenuSeparator />
            <For each={GROUP_MODE_OPTIONS}>
              {(opt) => (
                <DropdownMenuItem
                  iconClass={local.groupMode === opt.mode ? 'i-mdi-check' : undefined}
                  onSelect={() => local.onSetGroupMode(opt.mode)}
                >
                  Group: {opt.label}
                </DropdownMenuItem>
              )}
            </For>
          </DropdownMenuContent>
        </DropdownMenuRoot>

        <Show when={local.onToggleCollapse !== undefined}>
          <FastTip label={local.collapsed ? 'Expand Quick Reach' : 'Collapse Quick Reach'}>
            <Button
              variant="ghost"
              size="icon"
              aria-label={local.collapsed ? 'Expand Quick Reach' : 'Collapse Quick Reach'}
              onClick={() => local.onToggleCollapse?.()}
              class="size-7"
            >
              <span
                class={cn('size-4', local.collapsed ? 'i-mdi-chevron-up' : 'i-mdi-chevron-down')}
                aria-hidden="true"
              />
            </Button>
          </FastTip>
        </Show>
      </div>

      <Show when={!local.collapsed}>
        <div class="flex shrink-0 flex-col gap-1.5 border-b border-line-subtle px-2 py-1.5">
          <SegmentedControl
            aria-label="Quick Reach panel"
            fullWidth
            value={local.panelTab}
            onChange={(next) => local.onSetPanelTab(toQuickReachPanelTab(next))}
            options={[
              {
                value: 'shortcuts',
                icon: <span class="i-mdi-lightning-bolt-outline size-3.5" aria-hidden="true" />,
                label: 'Shortcuts',
              },
              {
                value: 'stacks',
                icon: <span class="i-mdi-layers-outline size-3.5" aria-hidden="true" />,
                label: (
                  <>
                    <span>Stacks</span>
                    <Show when={local.runningCount > 0}>
                      <span class="rounded-pill bg-success-bg px-1 text-body text-success tnum">
                        {local.runningCount}
                      </span>
                    </Show>
                  </>
                ),
              },
            ]}
          />

          <Input
            ref={(el) => local.onSearchRef(el)}
            type="search"
            value={local.query}
            onInput={(e) => local.onQueryInput(e.currentTarget.value)}
            placeholder={local.panelTab === 'stacks' ? 'Filter stacks…' : 'Filter quick reach…'}
            aria-label="Filter Quick Reach"
            class="h-7 text-body"
          />

          <SegmentedControl
            size="sm"
            aria-label="Filter by scope"
            value={local.scopeFilter}
            onChange={(next) =>
              local.onSetScopeFilter(next === 'project' || next === 'global' ? next : 'all')
            }
            options={[
              { value: 'all', label: 'All' },
              {
                value: 'project',
                label: <span class="max-w-28 truncate">{local.projectLabel}</span>,
                disabled: local.activeRepoKey === '',
              },
              { value: 'global', label: 'Global' },
            ]}
          />
        </div>
      </Show>
    </>
  );
}
