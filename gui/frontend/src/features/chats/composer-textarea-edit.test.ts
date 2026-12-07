import { describe, expect, it } from 'bun:test';
import { computeListEdit } from './composer-list-editing';
import { applyTextareaEdit } from './composer-textarea-edit';

function textareaWith(value: string, caret: number): HTMLTextAreaElement {
  const el = document.createElement('textarea');
  document.body.appendChild(el);
  el.value = value;
  el.setSelectionRange(caret, caret);
  return el;
}

describe('applyTextareaEdit', () => {
  it('replaces the edit range and collapses the caret at edit.caret', () => {
    const el = textareaWith('- a\n- b', 3);
    try {
      const edit = computeListEdit(el.value, 3, 3, 'newline');
      expect(edit).not.toBeNull();
      if (edit === null) {
        return;
      }
      applyTextareaEdit(el, edit);
      expect(el.value).toBe('- a\n- \n- b');
      expect(el.selectionStart).toBe(edit.caret);
      expect(el.selectionEnd).toBe(edit.caret);
    } finally {
      el.remove();
    }
  });

  it('dispatches an input event on the fallback path so listeners see the new value', () => {
    const el = textareaWith('- a', 3);
    let inputs = 0;
    el.addEventListener('input', () => {
      inputs += 1;
    });
    try {
      const edit = computeListEdit(el.value, 3, 3, 'indent');
      if (edit === null) {
        throw new Error('expected an indent edit');
      }
      applyTextareaEdit(el, edit);
      expect(el.value).toBe('  - a');
      expect(inputs).toBeGreaterThanOrEqual(1);
    } finally {
      el.remove();
    }
  });
});
