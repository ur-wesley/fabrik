import type { ListEdit } from './composer-list-editing';

/**
 * Applies a list edit to a textarea through the browser's edit pipeline so the
 * native undo stack (Ctrl+Z) records it. Falls back to a direct range replace
 * plus an `input` event when `execCommand('insertText')` is missing or does not
 * produce the expected value (for example in jsdom/happy-dom).
 *
 * Leaves the selection collapsed at `edit.caret`. The caller owns syncing the
 * draft state; it should read `el.value` afterwards.
 * jsdom/happy-dom have no `execCommand`, so tests exercise the fallback.
 */
export function applyTextareaEdit(el: HTMLTextAreaElement, edit: ListEdit): void {
  el.focus();
  el.setSelectionRange(edit.start, edit.end);

  let inserted = false;
  if (typeof document.execCommand === 'function') {
    try {
      inserted = document.execCommand('insertText', false, edit.text);
    } catch {
      inserted = false;
    }
  }

  if (!inserted) {
    el.setRangeText(edit.text, edit.start, edit.end, 'end');
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }

  el.setSelectionRange(edit.caret, edit.caret);
}
