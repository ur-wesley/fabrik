import { For, Index, Show, createEffect, createMemo, createSignal } from 'solid-js';
import type { JSX } from 'solid-js';
import type { IdeaParagraph } from '../../../types/ideas';
import { paragraphSlices } from './paragraphs';

interface LockMarker {
  readonly index: number;
  readonly top: number;
}

interface MirrorBlock {
  /** Blank lines before the paragraph, exactly as typed. */
  readonly gap: string;
  readonly body: string;
}

function mirrorBlocks(text: string): readonly MirrorBlock[] {
  let previousEnd = 0;
  return paragraphSlices(text).map((slice, index) => {
    const between = text.slice(previousEnd, slice.start);
    previousEnd = slice.end;
    // The first newline only ends the previous paragraph's line.
    const gap = index === 0 ? between : between.slice(1);
    return { gap, body: text.slice(slice.start, slice.end) };
  });
}

export interface SheetMarginProps {
  readonly text: string;
  readonly paragraphs: readonly IdeaParagraph[];
  readonly children: JSX.Element;
}

/**
 * Left margin of the sheet with a lock mark beside every private paragraph.
 * The hidden mirror has the textarea's font and width, so each mark sits on the
 * first line of its paragraph. The margin is always reserved, so toggling a lock
 * never moves the text.
 */
export function SheetMargin(props: SheetMarginProps): JSX.Element {
  const [markers, setMarkers] = createSignal<readonly LockMarker[]>([]);
  const [mirror, setMirror] = createSignal<HTMLDivElement | null>(null);

  const hasPrivate = createMemo(() => props.paragraphs.some((paragraph) => paragraph.private));
  const blocks = createMemo(() => (hasPrivate() ? mirrorBlocks(props.text) : []));

  createEffect(() => {
    blocks();
    const root = mirror();
    const paragraphs = props.paragraphs;
    if (root === null) {
      return;
    }
    const next: LockMarker[] = [];
    paragraphs.forEach((paragraph, index) => {
      if (!paragraph.private) {
        return;
      }
      const node = root.querySelector<HTMLElement>(`[data-paragraph="${index}"]`);
      if (node === null) {
        return;
      }
      next.push({ index, top: node.offsetTop });
    });
    setMarkers(next);
  });

  return (
    <div class="relative flex flex-1">
      <div class="relative w-6 shrink-0" aria-hidden="true">
        <For each={markers()}>
          {(marker) => (
            <span
              class="absolute right-1.5 flex h-6 items-center text-muted"
              style={{ top: `${marker.top}px` }}
              data-lock-index={marker.index}
            >
              <span class="i-mdi-lock-outline size-4" aria-hidden="true" />
            </span>
          )}
        </For>
      </div>
      <div class="relative min-w-0 flex-1">
        {props.children}
        <div
          ref={(el) => setMirror(el)}
          class="pointer-events-none invisible absolute inset-x-0 top-0 whitespace-pre-wrap break-words text-composer"
          aria-hidden="true"
        >
          <Index each={blocks()}>
            {(block, index) => (
              <>
                <Show when={block().gap !== ''}>
                  <div>{block().gap}</div>
                </Show>
                <div data-paragraph={index}>{block().body}</div>
              </>
            )}
          </Index>
        </div>
      </div>
    </div>
  );
}
