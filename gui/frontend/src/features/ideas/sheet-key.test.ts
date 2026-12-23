import { describe, expect, test } from 'bun:test';
import { sheetKeyFor } from './sheet-key';

function key(overrides: Partial<Parameters<typeof sheetKeyFor>[0]> = {}) {
  return {
    key: 'a',
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    isComposing: false,
    repeat: false,
    ...overrides,
  };
}

describe('sheetKeyFor', () => {
  test('returns a printable character with no modifier', () => {
    expect(sheetKeyFor(key(), null)).toBe('a');
    expect(sheetKeyFor(key({ key: 'ü' }), document.body)).toBe('ü');
    expect(sheetKeyFor(key({ key: ' ' }), document.body)).toBe(' ');
  });

  test('ignores modifier combinations, non-printable keys, repeats and composition', () => {
    expect(sheetKeyFor(key({ ctrlKey: true }), null)).toBeNull();
    expect(sheetKeyFor(key({ metaKey: true }), null)).toBeNull();
    expect(sheetKeyFor(key({ altKey: true }), null)).toBeNull();
    expect(sheetKeyFor(key({ key: 'Enter' }), null)).toBeNull();
    expect(sheetKeyFor(key({ key: 'Escape' }), null)).toBeNull();
    expect(sheetKeyFor(key({ repeat: true }), null)).toBeNull();
    expect(sheetKeyFor(key({ isComposing: true }), null)).toBeNull();
  });

  test('keeps keys for editable fields', () => {
    const input = document.createElement('input');
    const textarea = document.createElement('textarea');
    const editable = document.createElement('div');
    editable.setAttribute('contenteditable', 'true');
    expect(sheetKeyFor(key(), input)).toBeNull();
    expect(sheetKeyFor(key(), textarea)).toBeNull();
    expect(sheetKeyFor(key(), editable)).toBeNull();
  });

  test('keeps keys inside menus, dialogs and popovers', () => {
    const menu = document.createElement('div');
    menu.setAttribute('role', 'menu');
    const item = document.createElement('div');
    item.setAttribute('role', 'menuitem');
    menu.appendChild(item);
    expect(sheetKeyFor(key(), item)).toBeNull();

    const dialog = document.createElement('div');
    dialog.setAttribute('role', 'dialog');
    expect(sheetKeyFor(key(), dialog)).toBeNull();
  });

  test('Space on a button activates the button, letters still open a sheet', () => {
    const button = document.createElement('button');
    expect(sheetKeyFor(key({ key: ' ' }), button)).toBeNull();
    expect(sheetKeyFor(key(), button)).toBe('a');
  });
});
