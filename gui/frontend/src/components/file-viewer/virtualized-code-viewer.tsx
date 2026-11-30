import { Button } from '../ui/button';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  splitProps,
  type JSX,
} from 'solid-js';
import { cn } from '../../lib/utils';
import { buildPrefixOffsets, computeVirtualWindow } from '../../lib/virtual-list';
import {
  highlightCodeLinesChunked,
  resolveShikiLanguage,
  type HighlightedToken,
} from '../markdown/markdown-shiki';
import { CodeMinimap } from './code-minimap';

const LINE_HEIGHT_PX = 19;
const VIEWPORT_PADDING_Y_PX = 8;
const OVERSCAN_PX = 400;

function splitCodeLines(contents: string): readonly string[] {
  if (contents === '') {
    return [];
  }
  const normalized = contents.replace(/\r\n/gu, '\n').replace(/\r/gu, '\n');
  const raw = normalized.split('\n');
  if (raw.length > 1 && raw[raw.length - 1] === '') {
    raw.pop();
  }
  return raw;
}

export interface VirtualizedCodeViewerProps {
  readonly path: string;
  readonly contents: string;
  readonly focusLine?: number;
  readonly cachePrefix?: string;
  readonly showMinimap?: boolean;
  readonly onSelectLine?: (line: number) => void;
  readonly onOpenAtLine?: (path: string, line: number) => void;
  readonly class?: string;
}

export function VirtualizedCodeViewer(props: VirtualizedCodeViewerProps): JSX.Element {
  const [local] = splitProps(props, [
    'path',
    'contents',
    'focusLine',
    'cachePrefix',
    'showMinimap',
    'onSelectLine',
    'onOpenAtLine',
    'class',
  ]);

  let scrollRef: HTMLDivElement | undefined;
  let pendingFocusLine = 0;
  let lastAppliedFocusKey = '';

  const [scrollTop, setScrollTop] = createSignal(0);
  const [scrollHeight, setScrollHeight] = createSignal(1);
  const [clientHeight, setClientHeight] = createSignal(1);
  const [selectedLine, setSelectedLine] = createSignal(0);
  const [highlightedLines, setHighlightedLines] = createSignal<
    readonly (readonly HighlightedToken[])[] | null
  >(null);

  const lines = createMemo(() => splitCodeLines(local.contents));

  const gutterWidthCh = createMemo(
    () => Math.max(3, String(Math.max(1, lines().length)).length) + 2,
  );

  const offsets = createMemo(() => buildPrefixOffsets(lines().map(() => LINE_HEIGHT_PX)));

  const virtualWindow = createMemo(() =>
    computeVirtualWindow(offsets(), scrollTop(), clientHeight(), OVERSCAN_PX),
  );

  const visibleRows = createMemo(() => {
    const win = virtualWindow();
    const all = lines();
    if (win.endIndex < win.startIndex || all.length === 0) {
      return [];
    }
    const rows: { readonly lineNo: number; readonly index: number; readonly text: string }[] = [];
    for (let i = win.startIndex; i <= win.endIndex && i < all.length; i += 1) {
      rows.push({ lineNo: i + 1, index: i, text: all[i] ?? '' });
    }
    return rows;
  });

  const syncScrollMetrics = (): void => {
    if (scrollRef === undefined) {
      return;
    }
    setScrollTop(scrollRef.scrollTop);
    setScrollHeight(Math.max(1, scrollRef.scrollHeight));
    setClientHeight(Math.max(1, scrollRef.clientHeight));
  };

  const applyFocusScroll = (focus: number): void => {
    if (scrollRef === undefined) {
      pendingFocusLine = focus;
      return;
    }
    if (scrollRef.clientHeight <= 0) {
      pendingFocusLine = focus;
      return;
    }
    pendingFocusLine = 0;
    if (focus > 0) {
      const clamped = Math.min(Math.max(1, focus), Math.max(1, lines().length));
      const lineTop = (clamped - 1) * LINE_HEIGHT_PX + VIEWPORT_PADDING_Y_PX;
      scrollRef.scrollTop = Math.max(0, lineTop - scrollRef.clientHeight * 0.35);
    } else {
      scrollRef.scrollTop = 0;
    }
    syncScrollMetrics();
  };

  onMount(() => {
    if (scrollRef === undefined) {
      return;
    }
    syncScrollMetrics();
    const ro = new ResizeObserver(() => {
      if (pendingFocusLine > 0 && scrollRef !== undefined && scrollRef.clientHeight > 0) {
        applyFocusScroll(pendingFocusLine);
      } else {
        syncScrollMetrics();
      }
    });
    ro.observe(scrollRef);
    onCleanup(() => ro.disconnect());
  });

  createEffect(() => {
    const path = local.path;
    const raw = local.contents;
    setHighlightedLines(null);
    if (raw === '') {
      return;
    }
    const normalized = raw.replace(/\r\n/gu, '\n').replace(/\r/gu, '\n');
    if (resolveShikiLanguage(path) === 'text') {
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void highlightCodeLinesChunked(normalized, path, {
      shouldCancel: () => cancelled,
      onProgress: (partial) => {
        if (!cancelled) {
          setHighlightedLines(partial);
        }
      },
    }).then((tokens) => {
      if (!cancelled && tokens !== null) {
        setHighlightedLines(tokens);
      }
    });
  });

  createEffect(() => {
    const lineCount = lines().length;
    const focus = local.focusLine ?? 0;
    const key = `${local.path}:${lineCount}:${local.contents.length}:${focus}`;
    if (key === lastAppliedFocusKey) {
      return;
    }
    lastAppliedFocusKey = key;
    setSelectedLine(focus > 0 ? focus : 0);
    applyFocusScroll(focus);
    queueMicrotask(syncScrollMetrics);
  });

  const handleLineNumberClick = (lineNo: number): void => {
    setSelectedLine(lineNo);
    local.onSelectLine?.(lineNo);
    local.onOpenAtLine?.(local.path, lineNo);
  };

  const handleMinimapScroll = (ratio: number): void => {
    if (scrollRef === undefined) {
      return;
    }
    const maxScroll = Math.max(0, scrollRef.scrollHeight - scrollRef.clientHeight);
    scrollRef.scrollTop = Math.min(maxScroll, Math.max(0, ratio * maxScroll));
    syncScrollMetrics();
  };

  const activeLine = (): number => selectedLine();

  return (
    <div class={cn('flex min-h-0 flex-1 overflow-hidden bg-base', local.class)}>
      <div
        ref={(el) => {
          scrollRef = el;
        }}
        data-testid="code-viewer-scroll"
        onScroll={syncScrollMetrics}
        class="min-h-0 min-w-0 flex-1 overflow-auto bg-base select-text"
      >
        <div data-testid="code-viewer-lines" class="min-w-full w-max py-2 text-code leading-[19px]">
          <div style={{ height: `${virtualWindow().topSpacerPx}px` }} aria-hidden="true" />
          <For each={visibleRows()}>
            {(row) => {
              const tokens = () => highlightedLines()?.[row.index];
              const isFocused = () => activeLine() === row.lineNo;
              return (
                <div
                  data-line={row.lineNo}
                  data-selected-line={isFocused() ? '' : undefined}
                  class={cn(
                    'flex h-[19px] items-baseline',
                    isFocused() ? 'code-viewer-line-focus' : 'hover:bg-panel/40',
                  )}
                >
                  <Button
                    variant="ghost"
                    size="sm"
                    type="button"
                    data-line-number={row.lineNo}
                    onClick={() => handleLineNumberClick(row.lineNo)}
                    style={{ width: `${gutterWidthCh()}ch` }}
                    class={cn(
                      'tnum sticky left-0 z-10 shrink-0 cursor-pointer border-r border-line/60 bg-base px-2 text-right select-none transition-colors hover:text-fg',
                      isFocused() ? 'font-medium text-accent-text' : 'text-muted',
                    )}
                  >
                    {row.lineNo}
                  </Button>
                  <span class="code-viewer-shiki whitespace-pre px-3 text-fg">
                    <Show when={tokens()} fallback={row.text === '' ? ' ' : row.text}>
                      {(lineTokens) => (
                        <For each={lineTokens()}>
                          {(tok) => <span style={tok.htmlStyle}>{tok.content}</span>}
                        </For>
                      )}
                    </Show>
                  </span>
                </div>
              );
            }}
          </For>
          <div style={{ height: `${virtualWindow().bottomSpacerPx}px` }} aria-hidden="true" />
        </div>
      </div>
      <Show when={local.showMinimap === true}>
        <CodeMinimap
          contents={local.contents}
          focusLine={local.focusLine}
          scrollTop={scrollTop()}
          scrollHeight={scrollHeight()}
          clientHeight={clientHeight()}
          onScrollToRatio={handleMinimapScroll}
        />
      </Show>
    </div>
  );
}
