import { Show, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import type { JSX } from 'solid-js';
import { Textarea } from '../../../components/ui/textarea';
import type { IdeaSheet as IdeaSheetData, SaveIdeaSheetInput } from '../../../types/ideas';
import { SheetMargin } from './sheet-margin';
import { createSheetSession, type IdeaSaveOutcome, type SheetSessionState } from './sheet-session';

export type { IdeaSaveOutcome } from './sheet-session';

/** Closing waits this long for a pending flush, then closes anyway; unmount keeps saving. */
export const CLOSE_FLUSH_TIMEOUT_MS = 1000;
export const SAVE_FAILED_TEXT = 'Not saved yet. Trying again.';
const TEXTAREA_LABEL = 'Ideas sheet';

export interface IdeaSheetProps {
  readonly sheet: IdeaSheetData | null;
  /** First typed character on a new sheet. */
  readonly initialText?: string;
  /** Caret at the end of this paragraph. */
  readonly focusIdeaId?: string | null;
  readonly save: (input: SaveIdeaSheetInput) => Promise<IdeaSaveOutcome>;
  readonly reload: (sheetId: string) => Promise<IdeaSheetData | null>;
  /** After the flush settles or after one second. */
  readonly onClose: (ideaIds: readonly string[]) => void;
}

/** Collapsing the textarea to measure it would clamp the scroller, so its position is put back. */
function fitHeight(el: HTMLTextAreaElement, scroller: HTMLElement | null): void {
  const scrollTop = scroller?.scrollTop ?? 0;
  el.style.height = 'auto';
  el.style.height = `${el.scrollHeight}px`;
  if (scroller !== null) {
    scroller.scrollTop = scrollTop;
  }
}

function initialCaret(
  sheet: IdeaSheetData | null,
  focusIdeaId: string | null | undefined,
  text: string,
): number {
  if (sheet === null || focusIdeaId === null || focusIdeaId === undefined) {
    return text.length;
  }
  let offset = 0;
  for (const idea of sheet.ideas) {
    const end = offset + idea.body.length;
    if (idea.id === focusIdeaId) {
      return end;
    }
    offset = end + 2;
  }
  return text.length;
}

function isTogglePrivateKey(event: KeyboardEvent): boolean {
  const mod = event.ctrlKey || event.metaKey;
  return mod && event.shiftKey && !event.altKey && event.key.toLowerCase() === 'l';
}

export function IdeaSheet(props: IdeaSheetProps): JSX.Element {
  // Props are read once: a sheet stays mounted for one writing session, and outside
  // updates must never overwrite text the user is typing.
  const session = createSheetSession({
    sheet: untrack(() => props.sheet),
    initialText: untrack(() => props.initialText),
    save: (input) => props.save(input),
    reload: (sheetId) => props.reload(sheetId),
  });
  const initialValue = session.state().text;
  const [view, setView] = createSignal<SheetSessionState>(session.state());
  const [announcement, setAnnouncement] = createSignal('');
  const [composing, setComposing] = createSignal(false);
  let textarea: HTMLTextAreaElement | null = null;
  let scroller: HTMLDivElement | null = null;
  let disposed = false;
  let closing = false;
  let closeTimer: ReturnType<typeof setTimeout> | null = null;
  const unsubscribe = session.subscribe((next) => setView(next));

  const attemptClose = async (): Promise<void> => {
    if (closing) {
      return;
    }
    closing = true;
    const flushed = session.flush();
    const timedOut = new Promise<boolean>((resolve) => {
      closeTimer = setTimeout(() => {
        closeTimer = null;
        resolve(true);
      }, CLOSE_FLUSH_TIMEOUT_MS);
    });
    const saved = await Promise.race([flushed, timedOut]);
    if (closeTimer !== null) {
      clearTimeout(closeTimer);
      closeTimer = null;
    }
    if (!saved) {
      closing = false;
      return;
    }
    if (disposed) {
      return;
    }
    props.onClose([...session.state().ideaIds]);
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.isComposing || composing()) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      void attemptClose();
      return;
    }
    if (!isTogglePrivateKey(event) || event.repeat) {
      return;
    }
    const el = textarea;
    if (el === null) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const outcome = session.togglePrivate(el.selectionStart ?? el.value.length);
    if (outcome === null) {
      return;
    }
    setAnnouncement(
      outcome.isPrivate
        ? `Paragraph ${outcome.index + 1} marked private.`
        : `Paragraph ${outcome.index + 1} is no longer private.`,
    );
  };

  const handleVisibilityChange = (): void => {
    if (document.visibilityState === 'hidden') {
      void session.flush();
    }
  };

  const handlePageHide = (): void => {
    void session.flush();
  };

  const handleResize = (): void => {
    if (textarea !== null) {
      fitHeight(textarea, scroller);
    }
  };

  onMount(() => {
    window.addEventListener('keydown', handleKeyDown, true);
    document.addEventListener('visibilitychange', handleVisibilityChange);
    window.addEventListener('pagehide', handlePageHide);
    window.addEventListener('resize', handleResize);
    const el = textarea;
    if (el === null) {
      return;
    }
    fitHeight(el, scroller);
    const caret = initialCaret(props.sheet, props.focusIdeaId, el.value);
    // Focus after placing the caret: the browser then scrolls the caret into view.
    el.setSelectionRange(caret, caret);
    el.focus();
  });

  onCleanup(() => {
    disposed = true;
    unsubscribe();
    if (closeTimer !== null) {
      clearTimeout(closeTimer);
      closeTimer = null;
    }
    window.removeEventListener('keydown', handleKeyDown, true);
    document.removeEventListener('visibilitychange', handleVisibilityChange);
    window.removeEventListener('pagehide', handlePageHide);
    window.removeEventListener('resize', handleResize);
    void session.flush();
    session.dispose();
  });

  return (
    <div class="relative flex h-full min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <div
        ref={(el) => {
          scroller = el;
        }}
        class="min-h-0 flex-1 overflow-y-auto"
      >
        <div class="mx-auto w-full max-w-[calc(65ch_+_4.5rem)] px-6 pt-16 pb-24">
          <SheetMargin text={view().text} paragraphs={view().paragraphs}>
            <Textarea
              ref={(el) => {
                textarea = el;
              }}
              value={initialValue}
              rows={1}
              aria-label={TEXTAREA_LABEL}
              variant="bare"
              class="min-h-[12rem] overflow-hidden text-composer text-fg"
              onInput={(event) => {
                session.setText(event.currentTarget.value);
                fitHeight(event.currentTarget, scroller);
              }}
              onBlur={() => {
                void session.flush();
              }}
              onCompositionStart={() => setComposing(true)}
              onCompositionEnd={() => setComposing(false)}
            />
          </SheetMargin>
        </div>
      </div>
      <Show when={view().kind === 'failed'}>
        <p
          role="status"
          aria-live="polite"
          class="pointer-events-none absolute inset-x-0 bottom-6 px-6 text-center text-meta"
        >
          {SAVE_FAILED_TEXT}
        </p>
      </Show>
      <span class="sr-only" aria-live="polite">
        {announcement()}
      </span>
    </div>
  );
}
