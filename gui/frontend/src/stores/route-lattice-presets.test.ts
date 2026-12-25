import { describe, expect, test } from 'bun:test';
import {
  ROUTE_LATTICE_PRESETS,
  ROUTE_SCREEN_LIST,
  buildRoutePreset,
} from './route-lattice-presets';

describe('route lattice presets', () => {
  test('lists Chat in slot #1', () => {
    expect(ROUTE_SCREEN_LIST.length).toBeGreaterThan(0);
    expect(ROUTE_SCREEN_LIST[0]?.id).toBe('chats');
    expect(ROUTE_SCREEN_LIST[0]?.label).toBe('Chat');
  });

  test('registers the Ideas screen with the lightbulb icon', () => {
    const ideas = ROUTE_SCREEN_LIST.find((item) => item.id === 'ideas');
    expect(ideas?.label).toBe('Ideas');
    expect(ideas?.icon).toBe('i-mdi-lightbulb-outline');
  });

  test('registers the Chat Cockpit preset after the Execution Cockpit', () => {
    const ids = ROUTE_LATTICE_PRESETS.map((preset) => preset.id);
    expect(ids).toContain('cockpit-chat');
    expect(ids.indexOf('cockpit-chat')).toBeGreaterThan(ids.indexOf('cockpit'));
    const preset = ROUTE_LATTICE_PRESETS.find((item) => item.id === 'cockpit-chat');
    expect(preset?.label).toBe('Chat Cockpit');
    expect(preset?.description).toContain('Chat primary');
  });

  test('builds Chat Cockpit as a 64/36 split with Chat left and Canvas + Tasks right', () => {
    const state = buildRoutePreset('cockpit-chat', 'chats');
    expect(state.focusedNodeId).toBe('tabs-cockpit-chat-primary');
    const root = state.root;
    expect(root.kind).toBe('split');
    if (root.kind !== 'split') {
      return;
    }
    expect(root.direction).toBe('row');
    expect([...root.sizes]).toEqual([64, 36]);
    const [left, right] = root.children;
    expect(left?.kind).toBe('tabs');
    if (left?.kind === 'tabs') {
      expect([...left.tabs]).toEqual(['chats']);
    }
    expect(right?.kind).toBe('split');
    if (right?.kind !== 'split') {
      return;
    }
    expect(right.direction).toBe('col');
    const [canvas, tasks] = right.children;
    if (canvas?.kind === 'tabs') {
      expect([...canvas.tabs]).toEqual(['graph']);
    } else {
      throw new Error('expected Canvas tabs node on top right');
    }
    if (tasks?.kind === 'tabs') {
      expect([...tasks.tabs]).toEqual(['tasks']);
    } else {
      throw new Error('expected Tasks tabs node on bottom right');
    }
  });

  test('falls back to the first preset for unknown ids', () => {
    const state = buildRoutePreset('nope' as never, 'chats');
    expect(state.root.kind).toBe('tabs');
  });
});
