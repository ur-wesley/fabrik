import { describe, expect, it } from 'bun:test';
import { createTurnGuard } from './chat-turn-guard';

// Turn ids are start times in RFC3339Nano, as the backend emits them.
const T0 = '2026-12-02T10:00:00Z';
const T1 = '2026-12-02T10:01:00.5Z';
const T2 = '2026-12-02T10:02:00.25Z';

describe('turn guard', () => {
  it('drops a stale index-0 patch of the snapshot turn, and accepts only what follows the snapshot', () => {
    const g = createTurnGuard();
    g.adoptSnapshot({ turnId: T2, active: true, lastIndex: 1 });
    expect(g.accept(T2, 0)).toBe(false);
    expect(g.accept(T2, 1)).toBe(false);
    expect(g.accept(T2, 2)).toBe(true);
    expect(g.accept(T2, 2)).toBe(false);
  });

  it('shows a new turn once when it starts before the previous turn done arrives', () => {
    const g = createTurnGuard();
    g.adoptSnapshot({ turnId: T0, active: false, lastIndex: -1 });
    expect(g.accept(T1, 0)).toBe(true);
    expect(g.accept(T1, 1)).toBe(true);
    expect(g.accept(T2, 0)).toBe(true);
    expect(g.accept(T2, 1)).toBe(true);
    expect(g.accept(T2, 2)).toBe(true);
    expect(g.accept(T2, 3)).toBe(true);
    // Done for turn 1 arrives late: it must not reset turn 2.
    g.end(T1);
    expect(g.accept(T2, 3)).toBe(false);
    expect(g.accept(T2, 4)).toBe(true);
  });

  it('a late done of an old turn does not reset the new turn', () => {
    const g = createTurnGuard();
    expect(g.accept(T1, 0)).toBe(true);
    expect(g.accept(T1, 1)).toBe(true);
    expect(g.accept(T2, 0)).toBe(true);
    g.end(T1);
    expect(g.accept(T2, 0)).toBe(false);
    expect(g.accept(T2, 1)).toBe(true);
  });

  it('ignores patches of a turn that already finished', () => {
    const g = createTurnGuard();
    expect(g.accept(T1, 0)).toBe(true);
    g.end(T1);
    expect(g.accept(T1, 5)).toBe(false);
    expect(g.accept(T1, 0)).toBe(false);
  });

  it('ignores patches of a turn older than the newest turn known', () => {
    const g = createTurnGuard();
    expect(g.accept(T2, 0)).toBe(true);
    expect(g.accept(T1, 3)).toBe(false);
  });

  it('a snapshot that reports an ended turn marks it finished, so its late patches are dropped', () => {
    const g = createTurnGuard();
    g.adoptSnapshot({ turnId: T1, active: false, lastIndex: -1 });
    expect(g.accept(T1, 0)).toBe(false);
    expect(g.accept(T2, 0)).toBe(true);
  });

  it('a patch without a turn id is ordered by index within the current turn', () => {
    const g = createTurnGuard();
    expect(g.accept('', 0)).toBe(true);
    expect(g.accept('', 1)).toBe(true);
    expect(g.accept('', 1)).toBe(false);
  });

  it('reset forgets every turn', () => {
    const g = createTurnGuard();
    expect(g.accept(T1, 0)).toBe(true);
    g.end(T1);
    g.reset();
    expect(g.accept(T1, 0)).toBe(true);
  });
});

describe('turn guard: ids that name no turn', () => {
  it('an end without a turn id never ends the live turn', () => {
    const g = createTurnGuard();
    expect(g.accept(T1, 0)).toBe(true);
    expect(g.accept(T1, 1)).toBe(true);
    g.end('');
    expect(g.accept(T1, 2)).toBe(true);
  });
});
