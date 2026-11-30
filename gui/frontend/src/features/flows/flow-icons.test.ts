import { describe, expect, test } from 'bun:test';
import mdiCollection from '@iconify-json/mdi/icons.json';
import { FLOW_ICON_BY_KIND, resolveFlowIcon } from './flow-icons';

describe('flow-icons registry', () => {
  test('every registered icon class exists in @iconify-json/mdi', () => {
    const icons: Record<string, unknown> = mdiCollection.icons;
    for (const [kind, cls] of Object.entries(FLOW_ICON_BY_KIND)) {
      expect(cls.startsWith('i-mdi-')).toBe(true);
      const name = cls.slice('i-mdi-'.length);
      expect(Object.hasOwn(icons, name)).toBe(true);
      expect(resolveFlowIcon(kind)).toBe(cls);
    }
  });

  test('falls back cleanly for unknown kinds', () => {
    expect(resolveFlowIcon('subagent.custom')).toBe('i-mdi-robot-outline');
    expect(resolveFlowIcon('custom.tool')).toBe('i-mdi-cube-outline');
  });
});
