import { describe, expect, test } from 'bun:test';
import { mapCanvasPatchKind } from './client';

describe('canvas chat stream chunk mapping', () => {
  test('maps thinking and tool events', () => {
    expect(mapCanvasPatchKind('thinking')).toBe('thinking');
    expect(mapCanvasPatchKind('tool_start')).toBe('tool_start');
    expect(mapCanvasPatchKind('TOOL_END')).toBe('tool_end');
    expect(mapCanvasPatchKind('message')).toBe('text');
    expect(mapCanvasPatchKind('patch')).toBe('patch');
  });
});
