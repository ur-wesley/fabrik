import { describe, expect, test } from 'bun:test';
import { LISTBOX_ITEM_CLASS, menuItemClass } from './menu-classes';

describe('shared option and menu item text tokens', () => {
  test('listbox options and menu items use the semantic text-body token', () => {
    expect(LISTBOX_ITEM_CLASS.split(/\s+/)).toContain('text-body');
    expect(LISTBOX_ITEM_CLASS.split(/\s+/)).not.toContain('text-xs');
    expect(menuItemClass(undefined).split(/\s+/)).toContain('text-body');
    expect(menuItemClass(undefined).split(/\s+/)).not.toContain('text-sm');
  });
});
