import { createEffect, createSignal, For, on, onCleanup, onMount, Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Input } from '../../components/ui/input';
import { PopoverAnchor, PopoverContent, PopoverRoot } from '../../components/ui/popover';
import { RowButton } from '../../components/ui/row-button';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
import { WikiHighlightedMarkdown } from './wiki-search-highlight';
import { requestNavigate } from './wiki-ui-store';

export interface WikiHitItem {
  readonly slug: string;
  readonly title: string;
  readonly heading: string;
  readonly anchor: string;
  readonly snippet: string;
  readonly match_kind: string;
}

const SEARCH_DEBOUNCE_MS = 120;
const SEARCH_LIMIT = 12;
let searchBoxCount = 0;

export interface WikiSearchBoxProps {
  readonly repo: string;
}

// Compact wiki search in the header. Hits open in a popover under the input; picking one
// navigates the reader and clears the search. Ctrl/Cmd+K focuses the input while wiki is shown.
export function WikiSearchBox(props: WikiSearchBoxProps): JSX.Element {
  const [state] = useAppContext();
  const [query, setQuery] = createSignal('');
  const [hits, setHits] = createSignal<readonly WikiHitItem[]>([]);
  const [searching, setSearching] = createSignal(false);
  const [popoverOpen, setPopoverOpen] = createSignal(false);
  // Index of the hit the keyboard is on, or -1 for none. Arrow keys move it; Enter opens it.
  const [activeIndex, setActiveIndex] = createSignal(-1);
  searchBoxCount += 1;
  const baseId = `wiki-search-${searchBoxCount}`;
  const listboxId = `${baseId}-listbox`;
  const optionId = (index: number): string => `${baseId}-option-${index}`;
  let inputEl: HTMLInputElement | undefined;
  let listboxEl: HTMLDivElement | undefined;
  let searchTimer = 0;

  const open = (): boolean => popoverOpen() && query().trim() !== '';
  const listShown = (): boolean => open() && hits().length > 0;

  const clearSearch = (): void => {
    window.clearTimeout(searchTimer);
    setQuery('');
    setHits([]);
    setActiveIndex(-1);
    setSearching(false);
    setPopoverOpen(false);
  };

  // Hits belong to one repo, so the search starts over when the repo changes.
  createEffect(
    on(
      () => props.repo,
      () => {
        clearSearch();
      },
    ),
  );

  // Keep the keyboard-selected option scrolled into view inside the popover list.
  createEffect(() => {
    const idx = activeIndex();
    if (idx < 0 || listboxEl === undefined) {
      return;
    }
    const el = listboxEl.querySelector<HTMLElement>(`#${optionId(idx)}`);
    if (el !== null && typeof el.scrollIntoView === 'function') {
      el.scrollIntoView({ block: 'nearest' });
    }
  });

  const runSearch = (value: string): void => {
    setQuery(value);
    window.clearTimeout(searchTimer);
    const trimmed = value.trim();
    if (trimmed === '') {
      clearSearch();
      return;
    }
    setPopoverOpen(true);
    searchTimer = window.setTimeout(() => {
      void (async () => {
        const repo = props.repo;
        setSearching(true);
        try {
          const res = await api.wikiSearch(repo, trimmed, SEARCH_LIMIT);
          // A newer keystroke or a repo switch may have replaced the search while this request was in flight.
          if (res.isOk() && query().trim() === trimmed && props.repo === repo) {
            const mapped = (res.value.hits ?? []).map((h) => ({
              slug: h.slug,
              title: h.title,
              heading: h.heading,
              anchor: h.anchor,
              snippet: h.snippet,
              match_kind: h.match_kind,
            }));
            setHits(mapped);
            setActiveIndex(mapped.length > 0 ? 0 : -1);
          }
        } finally {
          setSearching(false);
        }
      })();
    }, SEARCH_DEBOUNCE_MS);
  };

  const selectHit = (hit: WikiHitItem): void => {
    requestNavigate(hit.slug, hit.anchor);
    clearSearch();
  };

  const onInputKeyDown = (event: KeyboardEvent): void => {
    const list = hits();
    const count = list.length;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (!listShown() || count === 0) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      const step = event.key === 'ArrowDown' ? 1 : -1;
      setActiveIndex((i) => {
        if (i < 0) {
          return event.key === 'ArrowDown' ? 0 : count - 1;
        }
        return (i + step + count) % count;
      });
      return;
    }
    if (event.key === 'Enter') {
      const hit = list[activeIndex()] ?? list[0];
      if (listShown() && hit !== undefined) {
        event.preventDefault();
        event.stopPropagation();
        selectHit(hit);
      }
      return;
    }
    if (event.key === 'Escape' && open()) {
      event.preventDefault();
      event.stopPropagation();
      setPopoverOpen(false);
      setActiveIndex(-1);
      inputEl?.focus();
    }
  };

  const onKeyDown = (event: KeyboardEvent): void => {
    const isChord =
      (event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key === 'k';
    if (
      !isChord ||
      state.screen !== 'overview' ||
      (state.overviewSubroute ?? 'code') !== 'wiki' ||
      inputEl?.closest('.hidden, [inert], [aria-hidden="true"]') !== null
    ) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    inputEl?.focus();
    inputEl?.select();
  };

  onMount(() => {
    window.addEventListener('keydown', onKeyDown, true);
    onCleanup(() => {
      window.removeEventListener('keydown', onKeyDown, true);
      window.clearTimeout(searchTimer);
    });
  });

  return (
    <PopoverRoot
      open={open()}
      onOpenChange={setPopoverOpen}
      placement="bottom-start"
      gutter={6}
      flip
      fitViewport
      overflowPadding={8}
    >
      <PopoverAnchor class="flex items-center">
        <Input
          ref={(el) => {
            inputEl = el;
          }}
          data-search-input
          value={query()}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={listShown()}
          aria-controls={listShown() ? listboxId : undefined}
          aria-activedescendant={
            listShown() && activeIndex() >= 0 ? optionId(activeIndex()) : undefined
          }
          onKeyDown={onInputKeyDown}
          onInput={(e) => runSearch(e.currentTarget.value)}
          onFocus={() => {
            if (query().trim() !== '') {
              setPopoverOpen(true);
            }
          }}
          placeholder="Search wiki  Ctrl K"
          aria-label="Search wiki"
          class="h-7 w-40 min-w-0 text-meta transition-[width] duration-base focus:w-72"
        />
      </PopoverAnchor>
      <PopoverContent
        size="lg"
        class="max-h-80 overflow-y-auto p-1"
        onKeyDown={onInputKeyDown}
        onOpenAutoFocus={(e) => e.preventDefault()}
        onCloseAutoFocus={(e) => e.preventDefault()}
        onInteractOutside={(e) => {
          // Clicking back into the input is not a dismissal; the popover stays open.
          if (e.target instanceof Node && inputEl?.contains(e.target) === true) {
            e.preventDefault();
          }
        }}
      >
        <Show
          when={hits().length > 0}
          fallback={
            <p class="m-0 px-3 py-2 text-meta text-muted">
              {searching() ? 'Searching…' : 'No matches'}
            </p>
          }
        >
          <div
            ref={(el) => {
              listboxEl = el;
            }}
            id={listboxId}
            // guard-allow no-role-widgets: custom combobox listbox keeps input-focus arrow-key nav; Listbox primitive would steal focus
            role="listbox"
            aria-label="Wiki search results"
          >
            <For each={hits()}>
              {(hit, index) => (
                <RowButton
                  id={optionId(index())}
                  role="option"
                  aria-selected={activeIndex() === index()}
                  onMouseEnter={() => setActiveIndex(index())}
                  onPointerDown={(e) => e.preventDefault()}
                  onClick={() => selectHit(hit)}
                  class={cn(
                    'cursor-pointer flex-col items-stretch gap-0.5 rounded-control px-3 py-2 text-left text-body transition-colors hover:bg-fg/6',
                    activeIndex() === index() &&
                      'bg-accent/14 text-fg ring-1 ring-inset ring-accent/35 hover:bg-accent/18',
                  )}
                >
                  <div class="flex w-full items-center justify-between gap-2">
                    <span class="min-w-0 truncate text-body-strong text-fg">
                      <WikiHighlightedMarkdown inline source={hit.title} query={query()} />
                      <Show when={hit.heading !== ''}>
                        {' › '}
                        <WikiHighlightedMarkdown inline source={hit.heading} query={query()} />
                      </Show>
                    </span>
                    <Badge variant="neutral" class="shrink-0 font-mono">
                      {hit.match_kind}
                    </Badge>
                  </div>
                  <p class="m-0 line-clamp-2 text-meta text-muted">
                    <WikiHighlightedMarkdown source={hit.snippet} query={query()} />
                  </p>
                </RowButton>
              )}
            </For>
          </div>
        </Show>
      </PopoverContent>
    </PopoverRoot>
  );
}
