import { describe, expect, test } from 'bun:test';
import { computeHoverPortalPosition } from './entity-hover-portal';

describe('computeHoverPortalPosition', () => {
  test('clamps right-edge anchors using the measured content width', () => {
    const pos = computeHoverPortalPosition(
      { top: 100, bottom: 120, left: 1050 },
      { width: 280, height: 160 },
      { width: 1280, height: 800 },
    );
    expect(pos.top).toBe(128);
    expect(pos.left).toBe(992);
  });

  test('clamps wider popups so they never overflow the right viewport edge', () => {
    const pos = computeHoverPortalPosition(
      { top: 100, bottom: 120, left: 900 },
      { width: 600, height: 220 },
      { width: 1280, height: 800 },
    );
    expect(pos.top).toBe(128);
    expect(pos.left).toBe(672);
  });

  test('flips above the anchor when there is not enough space below', () => {
    const pos = computeHoverPortalPosition(
      { top: 680, bottom: 700, left: 120 },
      { width: 320, height: 200 },
      { width: 1280, height: 800 },
    );
    expect(pos.top).toBe(472);
    expect(pos.left).toBe(120);
  });
});
