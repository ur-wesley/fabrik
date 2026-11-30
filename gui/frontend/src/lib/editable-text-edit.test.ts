import { describe, expect, test } from 'bun:test';
import { canUseSelectionApi, editableActionState, applyTextInsertion } from './editable-text-edit';

function makeInput(init: {
  readonly value?: string;
  readonly type?: string;
  readonly readOnly?: boolean;
  readonly disabled?: boolean;
  readonly selectionStart?: number | null;
  readonly selectionEnd?: number | null;
}): HTMLInputElement {
  const el = document.createElement('input');
  el.type = init.type ?? 'text';
  el.value = init.value ?? 'hello world';
  if (init.readOnly === true) {
    el.readOnly = true;
  }
  if (init.disabled === true) {
    el.disabled = true;
  }
  if (init.selectionStart !== undefined && init.selectionEnd !== undefined) {
    el.setSelectionRange(init.selectionStart, init.selectionEnd);
  }
  document.body.appendChild(el);
  return el;
}

describe('editable-text-edit', () => {
  test('canUseSelectionApi allows supported text input types and textarea', () => {
    for (const type of ['text', 'search', 'url', 'tel', 'password']) {
      const el = makeInput({ type });
      try {
        expect(canUseSelectionApi(el)).toBe(true);
      } finally {
        el.remove();
      }
    }
    const area = document.createElement('textarea');
    document.body.appendChild(area);
    try {
      expect(canUseSelectionApi(area)).toBe(true);
    } finally {
      area.remove();
    }
  });

  test('canUseSelectionApi rejects non-text input types even where the engine does not throw', () => {
    for (const type of ['number', 'email', 'date', 'checkbox', 'color', 'range']) {
      const el = makeInput({ type });
      try {
        expect(canUseSelectionApi(el)).toBe(false);
      } finally {
        el.remove();
      }
    }
  });

  test('editableActionState disables editing actions for read-only/disabled fields', () => {
    const writable = makeInput({ selectionStart: 0, selectionEnd: 5 });
    const readOnly = makeInput({ readOnly: true, selectionStart: 0, selectionEnd: 5 });
    const disabled = makeInput({ disabled: true });
    try {
      expect(editableActionState(writable)).toEqual({
        canCut: true,
        canCopy: true,
        canPaste: true,
        canSelectAll: true,
      });
      const ro = editableActionState(readOnly);
      expect(ro.canCopy).toBe(true);
      expect(ro.canCut).toBe(false);
      expect(ro.canPaste).toBe(false);
      expect(ro.canSelectAll).toBe(true);
      const dis = editableActionState(disabled);
      expect(dis).toEqual({
        canCut: false,
        canCopy: false,
        canPaste: false,
        canSelectAll: false,
      });
    } finally {
      writable.remove();
      readOnly.remove();
      disabled.remove();
    }
  });

  test('editableActionState disables cut/copy when nothing is selected', () => {
    const el = makeInput({ selectionStart: 3, selectionEnd: 3 });
    try {
      const state = editableActionState(el);
      expect(state.canCut).toBe(false);
      expect(state.canCopy).toBe(false);
      expect(state.canPaste).toBe(true);
      expect(state.canSelectAll).toBe(true);
    } finally {
      el.remove();
    }
  });

  test('applyTextInsertion replaces the selection, preserves focus, and emits a bubbling input event', () => {
    const el = makeInput({ value: 'hello world', selectionStart: 6, selectionEnd: 11 });
    el.focus();
    let inputEvents = 0;
    const onInput = (): void => {
      inputEvents += 1;
    };
    el.addEventListener('input', onInput);
    try {
      applyTextInsertion(el, 'there');
      expect(el.value).toBe('hello there');
      expect(el.selectionStart).toBe(11);
      expect(el.selectionEnd).toBe(11);
      expect(document.activeElement).toBe(el);
      expect(inputEvents).toBe(1);
    } finally {
      el.removeEventListener('input', onInput);
      el.remove();
    }
  });

  test('applyTextInsertion falls back gracefully where setRangeText is unavailable', () => {
    const el = makeInput({ value: 'abc', selectionStart: 1, selectionEnd: 2 });
    (el as unknown as Record<string, unknown>)['setRangeText'] = undefined;
    let inputEvents = 0;
    el.addEventListener('input', () => {
      inputEvents += 1;
    });
    try {
      applyTextInsertion(el, 'X');
      expect(el.value).toBe('aXc');
      expect(inputEvents).toBe(1);
    } finally {
      el.remove();
    }
  });
});
