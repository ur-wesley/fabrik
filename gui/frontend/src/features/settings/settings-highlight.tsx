import {
  For,
  Show,
  createContext,
  createMemo,
  createSignal,
  splitProps,
  useContext,
  type Accessor,
  type JSX,
} from 'solid-js';
import { cn } from '../../lib/utils';
import { findHighlightRanges, type SettingsSearchEntry } from './settings-search';

export interface SettingsSearchContextValue {
  readonly selected: Accessor<SettingsSearchEntry | undefined>;
  readonly select: (entry: SettingsSearchEntry | undefined) => void;
  readonly query: Accessor<string>;
  readonly setQuery: (next: string) => void;
  readonly clearQuery: () => void;
}

const FALLBACK_SEARCH_CONTEXT: SettingsSearchContextValue = {
  selected: () => undefined,
  select: () => undefined,
  query: () => '',
  setQuery: () => undefined,
  clearQuery: () => undefined,
};

const SettingsSearchContext = createContext<SettingsSearchContextValue>(FALLBACK_SEARCH_CONTEXT);

export function SettingsSearchProvider(props: { readonly children: JSX.Element }): JSX.Element {
  const [local] = splitProps(props, ['children']);
  const [query, setQuery] = createSignal('');
  const [selected, select] = createSignal<SettingsSearchEntry>();
  const value: SettingsSearchContextValue = {
    query,
    selected,
    select,
    setQuery: (next) => {
      select(undefined);
      setQuery(next);
    },
    clearQuery: () => {
      select(undefined);
      setQuery('');
    },
  };
  return (
    <SettingsSearchContext.Provider value={value}>{local.children}</SettingsSearchContext.Provider>
  );
}

export function useSettingsSearch(): SettingsSearchContextValue {
  return useContext(SettingsSearchContext);
}

export function searchRowClass(activeQuery: string, matched: boolean): string | undefined {
  if (activeQuery.trim() === '') {
    return undefined;
  }
  return matched ? 'border-l-2 border-l-accent bg-accent/8' : 'opacity-45 transition-opacity';
}

export function HighlightText(props: {
  readonly text: string;
  readonly query?: string;
  readonly class?: string;
}): JSX.Element {
  const [local] = splitProps(props, ['text', 'query', 'class']);
  const search = useSettingsSearch();
  const activeQuery = (): string => local.query ?? search.query();
  const ranges = createMemo(() => findHighlightRanges(local.text, activeQuery()));

  return (
    <span class={local.class}>
      <Show when={activeQuery().trim() !== ''} fallback={local.text}>
        <For each={ranges()}>
          {(seg) => (
            <Show when={seg.match} fallback={local.text.slice(seg.start, seg.end)}>
              <mark
                class={cn(
                  'rounded-control bg-accent/20 px-0.5 font-medium text-accent-text ring-1 ring-inset ring-accent/35',
                )}
              >
                {local.text.slice(seg.start, seg.end)}
              </mark>
            </Show>
          )}
        </For>
      </Show>
    </span>
  );
}
