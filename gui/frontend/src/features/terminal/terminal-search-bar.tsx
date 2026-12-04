import { createEffect, createSignal, onMount, splitProps, type JSX } from 'solid-js';
import type { Terminal } from 'ghostty-web';
import { GlassSurface } from '../../components/ui/glass-surface';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { cn } from '../../lib/utils';

export interface TerminalSearchMatch {
  readonly line: number;
  readonly col: number;
  readonly length: number;
}

export interface TerminalSearchBarProps {
  readonly terminal: Terminal | undefined;
  readonly onClose: () => void;
  readonly class?: string;
}

export function findTerminalMatches(
  terminal: Terminal,
  query: string,
  caseSensitive: boolean,
): readonly TerminalSearchMatch[] {
  const needle = caseSensitive ? query : query.toLowerCase();
  if (needle === '') {
    return [];
  }
  const buf = terminal.buffer.active;
  const total = buf.length;
  const out: TerminalSearchMatch[] = [];
  for (let y = 0; y < total; y++) {
    const line = buf.getLine(y);
    if (line === undefined) {
      continue;
    }
    const text = line.translateToString(true);
    const haystack = caseSensitive ? text : text.toLowerCase();
    let from = 0;
    while (from <= haystack.length - needle.length) {
      const idx = haystack.indexOf(needle, from);
      if (idx < 0) {
        break;
      }
      out.push({ line: y, col: idx, length: query.length });
      from = idx + Math.max(1, needle.length);
      if (out.length >= 1000) {
        return out;
      }
    }
  }
  return out;
}

export function TerminalSearchBar(props: TerminalSearchBarProps): JSX.Element {
  const [local] = splitProps(props, ['terminal', 'onClose', 'class']);
  const [query, setQuery] = createSignal('');
  const [caseSensitive, setCaseSensitive] = createSignal(false);
  const [matches, setMatches] = createSignal<readonly TerminalSearchMatch[]>([]);
  const [activeIndex, setActiveIndex] = createSignal(-1);
  let inputRef: HTMLInputElement | undefined;

  onMount(() => {
    inputRef?.focus();
    inputRef?.select();
  });

  const highlightMatch = (list: readonly TerminalSearchMatch[], index: number): void => {
    const term = local.terminal;
    if (term === undefined) {
      return;
    }
    const target = list[index];
    if (target === undefined) {
      term.clearSelection();
      return;
    }
    const scrollTarget = Math.max(0, target.line - Math.floor(term.rows / 3));
    term.scrollToLine(scrollTarget);
    term.select(target.col, target.line, target.length);
  };

  createEffect(() => {
    const term = local.terminal;
    const q = query();
    const cs = caseSensitive();
    if (term === undefined || q === '') {
      setMatches([]);
      setActiveIndex(-1);
      term?.clearSelection();
      return;
    }
    const found = findTerminalMatches(term, q, cs);
    setMatches(found);
    if (found.length === 0) {
      setActiveIndex(-1);
      term.clearSelection();
      return;
    }
    const lastIdx = found.length - 1;
    setActiveIndex(lastIdx);
    highlightMatch(found, lastIdx);
  });

  const step = (delta: 1 | -1): void => {
    const list = matches();
    if (list.length === 0) {
      return;
    }
    const cur = activeIndex();
    const base = cur < 0 ? 0 : cur;
    const next = (((base + delta) % list.length) + list.length) % list.length;
    setActiveIndex(next);
    highlightMatch(list, next);
  };

  const countLabel = (): string => {
    const total = matches().length;
    if (query() === '') {
      return '';
    }
    if (total === 0) {
      return '0 / 0';
    }
    return `${activeIndex() + 1} / ${total}`;
  };

  return (
    <GlassSurface
      class={cn(
        'absolute right-3 top-2 z-20 flex items-center gap-1 px-2 py-1 text-meta',
        local.class,
      )}
      onMouseDown={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      <span class="i-mdi-magnify size-3.5 shrink-0 text-muted" aria-hidden="true" />
      <Input
        ref={(el) => {
          inputRef = el;
        }}
        value={query()}
        onInput={(e) => setQuery(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            local.terminal?.clearSelection();
            local.onClose();
            return;
          }
          if (e.key === 'Enter') {
            e.preventDefault();
            step(e.shiftKey ? -1 : 1);
          }
        }}
        placeholder="Find in terminal…"
        aria-label="Find in terminal"
        class="h-6 w-44 border-none bg-transparent px-1 text-body shadow-none focus-visible:outline-none"
      />
      <span class="min-w-10 text-center text-code tabular-nums tnum text-muted">
        {countLabel()}
      </span>
      <IconButton
        label="Match case"
        aria-label="Match case"
        active={caseSensitive()}
        onClick={() => setCaseSensitive((v) => !v)}
        class="flex size-6 cursor-pointer items-center justify-center rounded-control text-code transition-colors hover:bg-panel hover:text-fg"
      >
        Aa
      </IconButton>
      <IconButton
        label="Previous match"
        shortcut="Shift+Enter"
        aria-label="Previous match"
        disabled={matches().length === 0}
        onClick={() => step(-1)}
        class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
      >
        <span class="i-mdi-chevron-up size-4" aria-hidden="true" />
      </IconButton>
      <IconButton
        label="Next match"
        shortcut="Enter"
        aria-label="Next match"
        disabled={matches().length === 0}
        onClick={() => step(1)}
        class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
      >
        <span class="i-mdi-chevron-down size-4" aria-hidden="true" />
      </IconButton>
      <IconButton
        label="Close search"
        shortcut="Esc"
        aria-label="Close search"
        onClick={() => {
          local.terminal?.clearSelection();
          local.onClose();
        }}
        class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
      >
        <span class="i-mdi-close size-3.5" aria-hidden="true" />
      </IconButton>
    </GlassSurface>
  );
}
