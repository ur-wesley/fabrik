import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { Kbd } from '../../components/ui/kbd';
import { Input } from '../../components/ui/input';
import { SegmentedControl } from '../../components/ui/segmented-control';
import type { IdeasViewMode } from './use-ideas-controller';

export interface IdeasToolbarProps {
  readonly query: string;
  readonly onQueryChange: (value: string) => void;
  readonly tags: readonly string[];
  readonly activeTags: readonly string[];
  readonly onToggleTag: (tag: string) => void;
  readonly onClearTags: () => void;
  readonly viewMode: IdeasViewMode;
  readonly onViewModeChange: (mode: IdeasViewMode) => void;
  /** Shows which AI is in use; nothing until its status is known. */
  readonly aiStatus: JSX.Element;
  readonly onWrite: () => void;
  readonly canContinue: boolean;
  readonly onContinue: () => void;
  readonly onRearrange: () => void;
  readonly onUndoRearrange: () => void;
  readonly canUndoRearrange: boolean;
  readonly rearranging: boolean;
  readonly onLookBack: () => void;
  readonly onExport: () => void;
}

/** Top bar of the Ideas screen: write, search, tag filter, view switch, arrange and export. */
export function IdeasToolbar(props: IdeasToolbarProps): JSX.Element {
  return (
    <div
      class="flex shrink-0 flex-col gap-2 border-b border-line bg-surface px-3 py-2"
      data-testid="ideas-toolbar"
    >
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="primary" size="sm" onClick={() => props.onWrite()}>
          <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
          Write
        </Button>
        <Show when={props.canContinue}>
          <Button size="sm" variant="ghost" onClick={() => props.onContinue()}>
            Continue writing
            <Kbd combo="Mod+Enter" />
          </Button>
        </Show>
        <Input
          type="search"
          aria-label="Search ideas"
          placeholder="Search ideas"
          value={props.query}
          class="h-control-md w-56 max-w-full"
          onInput={(event) => props.onQueryChange(event.currentTarget.value)}
        />
        <SegmentedControl
          aria-label="Ideas view"
          size="sm"
          value={props.viewMode}
          onChange={(value) => {
            if (value === 'map' || value === 'list') {
              props.onViewModeChange(value);
            }
          }}
          options={[
            { value: 'map', label: 'Map' },
            { value: 'list', label: 'List' },
          ]}
        />
        <div class="ml-auto flex flex-wrap items-center gap-1">
          {props.aiStatus}
          <Button
            size="sm"
            variant="secondary"
            disabled={props.rearranging}
            onClick={() => props.onRearrange()}
          >
            <span class="i-mdi-auto-fix size-3.5" aria-hidden="true" />
            Rearrange
          </Button>
          <Show when={props.canUndoRearrange}>
            <Button size="sm" variant="ghost" onClick={() => props.onUndoRearrange()}>
              Undo
            </Button>
          </Show>
          <Button size="sm" variant="ghost" onClick={() => props.onLookBack()}>
            Look back
          </Button>
          <DropdownMenuRoot>
            <DropdownMenuTrigger
              as={Button}
              variant="ghost"
              size="icon"
              aria-label="More ideas actions"
            >
              <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem
                iconClass="i-mdi-download-outline"
                onSelect={() => props.onExport()}
              >
                Export Markdown
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenuRoot>
        </div>
      </div>
      <Show when={props.tags.length > 0}>
        <div class="flex flex-wrap items-center gap-1" aria-label="Filter by tag">
          <For each={props.tags}>
            {(tag) => (
              <Button
                size="sm"
                variant={props.activeTags.includes(tag) ? 'default' : 'ghost'}
                aria-pressed={props.activeTags.includes(tag)}
                class="h-control-sm rounded-pill px-2 text-meta"
                onClick={() => props.onToggleTag(tag)}
              >
                {tag}
              </Button>
            )}
          </For>
          <Show when={props.activeTags.length > 0}>
            <Button
              size="sm"
              variant="ghost"
              class="h-control-sm"
              onClick={() => props.onClearTags()}
            >
              Clear filter
            </Button>
          </Show>
        </div>
      </Show>
    </div>
  );
}
