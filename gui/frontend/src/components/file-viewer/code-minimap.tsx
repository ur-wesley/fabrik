import {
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
import { GlassSurface } from '../ui/glass-surface';
import { createResolvedDark } from '../diff-inspector/diff-worker-pool';

export interface CodeMinimapProps {
  readonly contents: string;
  readonly focusLine?: number;
  readonly scrollTop: number;
  readonly scrollHeight: number;
  readonly clientHeight: number;
  readonly onScrollToRatio: (ratio: number) => void;
  readonly class?: string;
}

const MAX_LINE_PITCH_PX = 3;
const MIN_THUMB_HEIGHT_PX = 18;
const MINIMAP_LEFT_PAD = 6;
const MINIMAP_RIGHT_PAD = 6;

interface LineSpanRun {
  readonly startCol: number;
  readonly len: number;
}

function extractLineRuns(line: string, maxCols: number): readonly LineSpanRun[] {
  const runs: LineSpanRun[] = [];
  let i = 0;
  const limit = Math.min(line.length, maxCols);
  while (i < limit) {
    while (i < limit && (line[i] === ' ' || line[i] === '\t')) {
      i += 1;
    }
    if (i >= limit) {
      break;
    }
    const start = i;
    while (i < limit && line[i] !== ' ' && line[i] !== '\t') {
      i += 1;
    }
    runs.push({ startCol: start, len: i - start });
  }
  return runs;
}

export function CodeMinimap(props: CodeMinimapProps): JSX.Element {
  const [local] = splitProps(props, [
    'contents',
    'focusLine',
    'scrollTop',
    'scrollHeight',
    'clientHeight',
    'onScrollToRatio',
    'class',
  ]);

  let trackRef: HTMLDivElement | undefined;
  let canvasRef: HTMLCanvasElement | undefined;
  const prefersDark = createResolvedDark();
  const [trackHeight, setTrackHeight] = createSignal(240);
  const [trackWidth, setTrackWidth] = createSignal(84);
  const [dragging, setDragging] = createSignal(false);
  const [hoverLine, setHoverLine] = createSignal<number | null>(null);
  const [hoverY, setHoverY] = createSignal(0);

  const lines = createMemo(() => {
    if (local.contents === '') {
      return [];
    }
    return local.contents.split('\n');
  });

  const lineCount = (): number => Math.max(1, lines().length);

  const contentMapHeight = createMemo(() => {
    const h = Math.max(1, trackHeight());
    const natural = lineCount() * MAX_LINE_PITCH_PX;
    return Math.min(h, Math.max(12, natural));
  });

  const thumbMetrics = createMemo(() => {
    const h = Math.max(1, trackHeight());
    const sh = Math.max(1, local.scrollHeight);
    const ch = Math.max(1, local.clientHeight);
    if (sh <= ch) {
      return { visible: false, top: 0, height: h };
    }
    const mapH = contentMapHeight();
    const rawHeight = (ch / sh) * mapH;
    const height = Math.min(mapH, Math.max(MIN_THUMB_HEIGHT_PX, rawHeight));
    const maxScroll = Math.max(1, sh - ch);
    const ratio = Math.min(1, Math.max(0, local.scrollTop / maxScroll));
    const maxTop = Math.max(0, mapH - height);
    return {
      visible: true,
      top: ratio * maxTop,
      height,
    };
  });

  const focusMarkerTop = createMemo((): number | null => {
    const focus = local.focusLine ?? 0;
    if (focus <= 0) {
      return null;
    }
    const ratio = Math.min(1, Math.max(0, (focus - 1) / Math.max(1, lineCount() - 1)));
    return ratio * Math.max(0, contentMapHeight() - 2);
  });

  onMount(() => {
    if (trackRef === undefined) {
      return;
    }
    const updateSize = (): void => {
      if (trackRef === undefined) {
        return;
      }
      setTrackWidth(Math.max(48, Math.round(trackRef.clientWidth)));
      setTrackHeight(Math.max(64, Math.round(trackRef.clientHeight)));
    };
    updateSize();
    const ro = new ResizeObserver(updateSize);
    ro.observe(trackRef);
    onCleanup(() => ro.disconnect());
  });

  createEffect(() => {
    const canvas = canvasRef;
    if (canvas === undefined) {
      return;
    }
    const width = trackWidth();
    const height = trackHeight();
    const dpr = typeof window !== 'undefined' ? Math.max(1, window.devicePixelRatio || 1) : 1;
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);

    const ctx = canvas.getContext('2d');
    if (ctx === null) {
      return;
    }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, width, height);

    const allLines = lines();
    const total = allLines.length;
    if (total === 0) {
      return;
    }

    const dark = prefersDark();
    const mapH = contentMapHeight();
    const drawableW = Math.max(16, width - MINIMAP_LEFT_PAD - MINIMAP_RIGHT_PAD);
    const maxCols = 96;
    const colScale = drawableW / maxCols;
    const pitch = mapH / total;
    const barHeight = Math.max(1, Math.min(2, pitch * 0.72));

    // Sample lines cleanly when files have thousands of lines so canvas stays fast.
    const step = total > mapH ? total / mapH : 1;
    const baseInk = dark ? 'rgba(225, 228, 236, 0.36)' : 'rgba(38, 42, 54, 0.32)';
    const commentInk = dark ? 'rgba(148, 163, 184, 0.24)' : 'rgba(100, 116, 139, 0.24)';

    for (let pxIdx = 0; pxIdx < (step > 1 ? Math.floor(mapH) : total); pxIdx += 1) {
      const lineIdx = step > 1 ? Math.min(total - 1, Math.floor(pxIdx * step)) : pxIdx;
      const line = allLines[lineIdx] ?? '';
      const trimmed = line.trimStart();
      if (trimmed === '') {
        continue;
      }
      const y = step > 1 ? pxIdx : lineIdx * pitch;
      const isComment =
        trimmed.startsWith('//') || trimmed.startsWith('#') || trimmed.startsWith('/*');
      ctx.fillStyle = isComment ? commentInk : baseInk;
      const runs = extractLineRuns(line, maxCols);
      for (const run of runs) {
        const x = MINIMAP_LEFT_PAD + run.startCol * colScale;
        const w = Math.max(1.5, run.len * colScale);
        ctx.fillRect(x, y, Math.min(w, MINIMAP_LEFT_PAD + drawableW - x), barHeight);
      }
    }
  });

  const ratioFromClientY = (clientY: number): number => {
    if (trackRef === undefined) {
      return 0;
    }
    const rect = trackRef.getBoundingClientRect();
    const mapH = Math.max(1, contentMapHeight());
    const localY = Math.min(mapH, Math.max(0, clientY - rect.top));
    return localY / mapH;
  };

  const updateHoverLine = (clientY: number): void => {
    if (trackRef === undefined) {
      return;
    }
    const rect = trackRef.getBoundingClientRect();
    const mapH = Math.max(1, contentMapHeight());
    const localY = clientY - rect.top;
    if (localY < 0 || localY > mapH) {
      setHoverLine(null);
      return;
    }
    const ratio = localY / mapH;
    const lineNo = Math.min(lineCount(), Math.max(1, Math.round(ratio * (lineCount() - 1)) + 1));
    setHoverLine(lineNo);
    setHoverY(Math.max(4, Math.min(rect.height - 22, localY - 9)));
  };

  return (
    <div
      ref={(el) => {
        trackRef = el;
      }}
      data-testid="code-minimap"
      aria-label="Code minimap"
      onPointerDown={(e) => {
        if (e.button !== 0) {
          return;
        }
        e.preventDefault();
        setDragging(true);
        e.currentTarget.setPointerCapture?.(e.pointerId);
        local.onScrollToRatio(ratioFromClientY(e.clientY));
        updateHoverLine(e.clientY);
      }}
      onPointerMove={(e) => {
        updateHoverLine(e.clientY);
        if (dragging()) {
          local.onScrollToRatio(ratioFromClientY(e.clientY));
        }
      }}
      onPointerUp={(e) => {
        if (dragging()) {
          setDragging(false);
          e.currentTarget.releasePointerCapture?.(e.pointerId);
        }
      }}
      onPointerCancel={() => setDragging(false)}
      onPointerLeave={() => {
        if (!dragging()) {
          setHoverLine(null);
        }
      }}
      class={cn(
        'relative hidden w-20 shrink-0 cursor-pointer select-none overflow-hidden border-l border-line bg-panel/30 sm:block',
        local.class,
      )}
    >
      <canvas
        ref={(el) => {
          canvasRef = el;
        }}
        class="pointer-events-none block size-full"
      />

      <Show when={thumbMetrics().visible}>
        <div
          data-testid="code-minimap-thumb"
          style={{
            top: `${thumbMetrics().top}px`,
            height: `${thumbMetrics().height}px`,
          }}
          class={cn(
            'pointer-events-none absolute inset-x-0 border-y border-accent/40 transition-colors',
            dragging() ? 'bg-accent/25' : 'bg-accent/12',
          )}
        />
      </Show>

      <Show when={focusMarkerTop() !== null}>
        <div
          aria-hidden="true"
          style={{ top: `${focusMarkerTop() ?? 0}px` }}
          class="pointer-events-none absolute inset-x-0 h-0.5 bg-accent"
        />
      </Show>

      <Show when={hoverLine() !== null}>
        <GlassSurface
          radius="control"
          style={{ top: `${hoverY()}px` }}
          class="pointer-events-none absolute right-1 px-1 py-px text-code leading-none text-pop-fg"
        >
          L{hoverLine()}
        </GlassSurface>
      </Show>
    </div>
  );
}
