import { createSignal, onCleanup } from 'solid-js';
import type { IdeaContinuation } from '../../../types/ideas';
import { useIdeaNudges } from '../use-idea-nudges';
import { paragraphIndexAt, paragraphSlices } from './paragraphs';
import type { SheetSession } from './sheet-session';

export interface SheetHelpDeps {
  readonly session: SheetSession;
  readonly textarea: () => HTMLTextAreaElement | null;
  readonly initialQuestion: string;
  readonly onNudged: () => void;
}

/** Puts text at the caret like typing does, so Undo takes it back. */
function insertAtCaret(el: HTMLTextAreaElement, text: string): void {
  el.focus();
  // The only way to change a text field that the browser's own Undo knows about.
  if (
    typeof document.execCommand === 'function' &&
    document.execCommand('insertText', false, text)
  ) {
    return;
  }
  const caret = el.selectionStart + text.length;
  el.setRangeText(text, el.selectionStart, el.selectionEnd);
  el.setSelectionRange(caret, caret);
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

/** Help for the paragraph at the caret: asking, taking a direction over, answering a question. */
export function useSheetHelp(deps: SheetHelpDeps) {
  const nudges = useIdeaNudges(() => deps.onNudged());
  /** Paragraph that help was asked for; null while the panel is closed. */
  const [paragraph, setParagraph] = createSignal<number | null>(null);
  const [hint, setHint] = createSignal('');
  const [question, setQuestion] = createSignal(deps.initialQuestion);
  let disposed = false;
  onCleanup(() => {
    disposed = true;
  });

  const close = (): void => {
    setParagraph(null);
    nudges.clear();
    deps.textarea()?.focus();
  };

  /** The AI reads the stored idea, so the text is saved first. */
  const ask = async (): Promise<void> => {
    const el = deps.textarea();
    if (el === null) {
      return;
    }
    const index = paragraphIndexAt(el.value, el.selectionStart);
    nudges.clear();
    setHint('');
    setParagraph(index);
    const saved = await deps.session.flush();
    if (disposed || paragraph() !== index) {
      return;
    }
    const { ideaIds, paragraphs } = deps.session.state();
    const id = ideaIds[index];
    if (paragraphs.length === 0) {
      setHint('Write down a first thought, then ask again.');
    } else if (paragraphs[index]?.private === true) {
      setHint('This paragraph is private, so it is not sent to the AI.');
    } else if (!saved || id === undefined || ideaIds.length !== paragraphs.length) {
      setHint('The text is not saved yet. Try again in a moment.');
    } else {
      await nudges.open(id, 'now');
    }
  };

  const startParagraphAfter = (index: number, text: string): void => {
    const el = deps.textarea();
    if (el === null) {
      return;
    }
    const end = paragraphSlices(el.value)[index]?.end ?? el.value.length;
    el.setSelectionRange(end, end);
    insertAtCaret(el, `\n\n${text}`);
  };

  const continueWith = (continuation: IdeaContinuation): void => {
    const index = paragraph();
    if (index === null) {
      return;
    }
    setQuestion(continuation.question);
    close();
    startParagraphAfter(index, continuation.text);
  };

  return {
    isOpen: () => paragraph() !== null,
    hint,
    question,
    state: nudges.state,
    ask,
    askAgain: (): void => {
      const id = nudges.state()?.ideaId;
      if (id !== undefined) {
        void nudges.ask(id);
      }
    },
    close,
    continueWith,
    startParagraphAfter,
    hideQuestion: (): void => {
      setQuestion('');
      deps.textarea()?.focus();
    },
  };
}
