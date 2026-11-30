import { Show, type JSX } from 'solid-js';
import { createTabHotkeys, isDeepestTabScope, slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import type { DiffLayoutMode, DiffLineGranularity, DiffScope } from '../../stores/diff-prefs';
import { ActionBar, ActionBarButton, ActionBarGroup, ActionBarSpacer } from '../ui/action-bar';
import { Badge } from '../ui/badge';
import { IconButton } from '../ui/icon-button';
import { Input } from '../ui/input';
import { SegmentedControl } from '../ui/segmented-control';
import { Spinner } from '../ui/spinner';
import type { DiffSearchMatch } from './diff-model';

export interface DiffToolbarProps {
  readonly scope: DiffScope;
  readonly hasRepo: boolean;
  readonly hasJob: boolean;
  readonly onScopeChange: (scope: DiffScope) => void;
  readonly onRefresh?: () => void;
  readonly loading?: boolean;
  readonly mode: DiffLayoutMode;
  readonly onToggleMode: () => void;
  readonly wrap: boolean;
  readonly onToggleWrap: () => void;
  readonly ignoreWhitespace: boolean;
  readonly onToggleWhitespace: () => void;
  readonly lineDiffType: DiffLineGranularity;
  readonly onCycleLineDiff: () => void;
  readonly showFileTree: boolean;
  readonly onToggleFileTree: () => void;
  readonly allCollapsed: boolean;
  readonly onToggleAllCollapsed: () => void;
  readonly fileCount: number;
  readonly totalAdds: number;
  readonly totalDels: number;
  readonly hunkIndex: number;
  readonly totalHunks: number;
  readonly onStepHunk: (delta: -1 | 1) => void;
  readonly searchOpen: boolean;
  readonly onToggleSearch: () => void;
  readonly searchQuery: string;
  readonly onSearchQueryChange: (q: string) => void;
  readonly searchMatches: readonly DiffSearchMatch[];
  readonly searchMatchIndex: number;
  readonly onStepSearchMatch: (delta: -1 | 1) => void;
  readonly isFullscreen?: boolean;
  readonly onToggleFullscreen?: () => void;
  readonly onCopyPatch: () => void;
}

const SCOPE_OPTIONS: readonly { readonly id: DiffScope; readonly label: string }[] = [
  { id: 'job', label: 'Job' },
  { id: 'working', label: 'Working' },
  { id: 'staged', label: 'Staged' },
  { id: 'branch', label: 'Branch' },
];

function granularityLabel(g: DiffLineGranularity): string {
  if (g === 'char') {
    return 'Char';
  }
  if (g === 'none') {
    return 'Off';
  }
  return 'Word';
}

export function DiffToolbar(props: DiffToolbarProps): JSX.Element {
  const visibleScopes = (): readonly { readonly id: DiffScope; readonly label: string }[] =>
    SCOPE_OPTIONS.filter((s) => {
      if (s.id === 'job') {
        return props.hasJob || !props.hasRepo;
      }
      return props.hasRepo;
    });

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) =>
      visibleScopes().length > 1 &&
      isDeepestTabScope('diff-toolbar', e?.target, { allowInDialog: true }),
    onStepTab: (delta) => {
      const list = visibleScopes();
      const idx = list.findIndex((s) => s.id === props.scope);
      const nextIdx = stepIndex(idx, list.length, delta);
      const target = nextIdx >= 0 ? list[nextIdx] : undefined;
      if (target !== undefined) {
        props.onScopeChange(target.id);
      }
    },
    onSelectSlot: (slot) => {
      const list = visibleScopes();
      const idx = slotToIndex(slot, list.length);
      const target = idx >= 0 ? list[idx] : undefined;
      if (target !== undefined) {
        props.onScopeChange(target.id);
      }
    },
  });

  return (
    <div class="flex shrink-0 flex-col border-b border-line bg-panel/20">
      <ActionBar
        variant="plain"
        density="sm"
        compactBelow={520}
        aria-label="Diff toolbar"
        class="px-2 py-1.5"
      >
        <Show when={visibleScopes().length > 1}>
          <SegmentedControl
            size="sm"
            data-tab-scope="diff-toolbar"
            aria-label="Diff source scope"
            options={visibleScopes().map((entry) => ({ value: entry.id, label: entry.label }))}
            value={props.scope}
            onChange={(next) => {
              const target = visibleScopes().find((entry) => entry.id === next);
              if (target !== undefined) {
                props.onScopeChange(target.id);
              }
            }}
          />
        </Show>

        <Show when={props.scope !== 'job' && props.onRefresh !== undefined}>
          <IconButton
            size="sm"
            label="Refresh git diff"
            aria-label="Refresh git diff"
            disabled={props.loading}
            onClick={() => props.onRefresh?.()}
          >
            <Show
              when={props.loading}
              fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
            >
              <Spinner size="xs" />
            </Show>
          </IconButton>
        </Show>

        <Show when={props.fileCount > 0}>
          <div class="flex items-center gap-1 px-1 text-meta">
            <span class="tnum tabular-nums text-muted">
              {props.fileCount} {props.fileCount === 1 ? 'file' : 'files'}
            </span>
            <Badge variant="success" class="tnum">
              +{props.totalAdds}
            </Badge>
            <Badge variant="danger" class="tnum">
              -{props.totalDels}
            </Badge>
          </div>
        </Show>

        <ActionBarSpacer />

        <Show when={props.totalHunks > 0}>
          <ActionBarGroup variant="attached" label="Change navigation">
            <IconButton
              size="sm"
              icon="i-mdi-chevron-up"
              label="Previous change"
              aria-label="Previous hunk"
              onClick={() => props.onStepHunk(-1)}
            />
            <span class="tnum px-1.5 text-code tabular-nums text-muted">
              {props.hunkIndex + 1}/{props.totalHunks}
            </span>
            <IconButton
              size="sm"
              icon="i-mdi-chevron-down"
              label="Next change"
              aria-label="Next hunk"
              onClick={() => props.onStepHunk(1)}
            />
          </ActionBarGroup>
        </Show>

        <ActionBarGroup variant="attached" label="Diff display options">
          <ActionBarButton
            label="File tree"
            tooltip="Toggle changed files tree"
            aria-label="Toggle file tree"
            icon="i-mdi-file-tree-outline"
            variant="ghost"
            active={props.showFileTree}
            collapseLabel="always"
            onClick={() => props.onToggleFileTree()}
          />
          <ActionBarButton
            label={props.mode === 'split' ? 'Split' : 'Unified'}
            tooltip={
              props.mode === 'split'
                ? 'Split view (click for Unified)'
                : 'Unified view (click for Split)'
            }
            aria-label={props.mode === 'split' ? 'Switch to unified diff' : 'Switch to split diff'}
            icon="i-mdi-compare-horizontal"
            variant="ghost"
            active={props.mode === 'split'}
            collapseLabel="auto"
            onClick={() => props.onToggleMode()}
          />
          <ActionBarButton
            label="Word wrap"
            tooltip={props.wrap ? 'Word wrap on' : 'Word wrap off'}
            aria-label="Toggle word wrap"
            icon="i-mdi-wrap"
            variant="ghost"
            active={props.wrap}
            collapseLabel="always"
            onClick={() => props.onToggleWrap()}
          />
          <Show when={props.scope !== 'job'}>
            <ActionBarButton
              label="Ignore whitespace"
              tooltip={
                props.ignoreWhitespace ? 'Ignoring whitespace' : 'Include whitespace changes'
              }
              aria-label="Toggle ignore whitespace"
              icon="i-mdi-format-clear"
              variant="ghost"
              active={props.ignoreWhitespace}
              collapseLabel="always"
              onClick={() => props.onToggleWhitespace()}
            />
          </Show>
          <ActionBarButton
            label={granularityLabel(props.lineDiffType)}
            tooltip={`Intraline diff: ${granularityLabel(props.lineDiffType)} (click to cycle)`}
            aria-label="Cycle intraline diff granularity"
            icon="i-mdi-marker"
            variant="ghost"
            collapseLabel="never"
            class="text-code text-muted"
            onClick={() => props.onCycleLineDiff()}
          />
          <Show when={props.fileCount > 1}>
            <ActionBarButton
              label={props.allCollapsed ? 'Expand all files' : 'Collapse all files'}
              tooltip={props.allCollapsed ? 'Expand all files' : 'Collapse all files'}
              aria-label={props.allCollapsed ? 'Expand all files' : 'Collapse all files'}
              icon={
                props.allCollapsed ? 'i-mdi-unfold-more-horizontal' : 'i-mdi-unfold-less-horizontal'
              }
              variant="ghost"
              collapseLabel="always"
              onClick={() => props.onToggleAllCollapsed()}
            />
          </Show>
        </ActionBarGroup>

        <ActionBarGroup variant="attached" label="Diff utilities">
          <ActionBarButton
            label="Search in diff"
            tooltip="Search in diff"
            aria-label="Search in diff"
            icon="i-mdi-magnify"
            variant="ghost"
            active={props.searchOpen}
            collapseLabel="always"
            onClick={() => props.onToggleSearch()}
          />
          <ActionBarButton
            label="Copy patch"
            tooltip="Copy full patch"
            aria-label="Copy patch"
            icon="i-mdi-content-copy"
            variant="ghost"
            collapseLabel="always"
            onClick={() => props.onCopyPatch()}
          />
          <Show when={props.onToggleFullscreen !== undefined}>
            <ActionBarButton
              label={props.isFullscreen ? 'Exit fullscreen' : 'Fullscreen diff review'}
              tooltip={props.isFullscreen ? 'Exit fullscreen' : 'Fullscreen diff review'}
              aria-label={props.isFullscreen ? 'Close fullscreen diff' : 'Expand diff review'}
              icon={props.isFullscreen ? 'i-mdi-fullscreen-exit' : 'i-mdi-fullscreen'}
              variant="ghost"
              collapseLabel="always"
              onClick={() => props.onToggleFullscreen?.()}
            />
          </Show>
        </ActionBarGroup>
      </ActionBar>

      <Show when={props.searchOpen}>
        <div class="flex items-center gap-1.5 border-t border-line bg-base/80 px-2 py-1.5">
          <div class="relative flex-1">
            <span
              class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <Input
              value={props.searchQuery}
              onInput={(e) => props.onSearchQueryChange(e.currentTarget.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  props.onStepSearchMatch(e.shiftKey ? -1 : 1);
                } else if (e.key === 'Escape') {
                  e.preventDefault();
                  props.onToggleSearch();
                }
              }}
              placeholder="Search changed lines across diff…"
              aria-label="Search in diff"
              class="h-7 pr-2 pl-7 text-body"
            />
          </div>
          <Show
            when={props.searchMatches.length > 0}
            fallback={
              <Show when={props.searchQuery.trim() !== ''}>
                <span class="text-meta">0 matches</span>
              </Show>
            }
          >
            <span class="tnum text-code tabular-nums text-muted">
              {props.searchMatchIndex + 1}/{props.searchMatches.length}
            </span>
            <ActionBarGroup variant="attached" label="Search match navigation">
              <IconButton
                size="sm"
                icon="i-mdi-chevron-up"
                label="Previous match"
                aria-label="Previous match"
                onClick={() => props.onStepSearchMatch(-1)}
              />
              <IconButton
                size="sm"
                icon="i-mdi-chevron-down"
                label="Next match"
                aria-label="Next match"
                onClick={() => props.onStepSearchMatch(1)}
              />
            </ActionBarGroup>
          </Show>
        </div>
      </Show>
    </div>
  );
}
