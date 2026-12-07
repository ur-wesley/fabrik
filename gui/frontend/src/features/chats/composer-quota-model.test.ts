import { describe, expect, test } from 'bun:test';
import type { CanvasQuotaProvider, CanvasQuotaWindow } from '../../types/canvas';
import { isTimedQuotaWindow, selectComposerQuota } from './composer-quota-model';

function timed(label: string, percentLeft: number, windowSeconds = 18_000): CanvasQuotaWindow {
  return {
    label,
    percent_left: percentLeft,
    window_seconds: windowSeconds,
    value_label: '',
  } as CanvasQuotaWindow;
}

function provider(
  id: string,
  windows: CanvasQuotaWindow[],
  extra: Partial<CanvasQuotaProvider> = {},
): CanvasQuotaProvider {
  return {
    id,
    name: id.toUpperCase(),
    supported: true,
    windows,
    ...extra,
  } as CanvasQuotaProvider;
}

describe('isTimedQuotaWindow', () => {
  test('requires a reset cycle and no value label', () => {
    expect(isTimedQuotaWindow(timed('5h', 50))).toBe(true);
    expect(isTimedQuotaWindow(timed('5h', 50, 0))).toBe(false);
    expect(
      isTimedQuotaWindow({ ...timed('Credits', 50), value_label: '120 left' } as CanvasQuotaWindow),
    ).toBe(false);
  });
});

function levelOf(left: number): string | undefined {
  return selectComposerQuota([provider('anthropic', [timed('5h', left)])], ['anthropic'])?.level;
}

describe('selectComposerQuota', () => {
  test('returns null when no quota provider matches the composer route', () => {
    expect(selectComposerQuota([provider('openai', [timed('5h', 10)])], ['anthropic'])).toBeNull();
    expect(selectComposerQuota([provider('anthropic', [timed('5h', 10)])], [])).toBeNull();
  });

  test('returns null when the matching provider has no timed windows', () => {
    const untimed = provider('anthropic', [timed('Plan', 40, 0)]);
    expect(selectComposerQuota([untimed], ['anthropic'])).toBeNull();
  });

  test('picks the tightest timed window across the matched providers', () => {
    const model = selectComposerQuota(
      [
        provider('anthropic', [timed('5h', 66), timed('7d', 12, 604_800)]),
        provider('openai', [timed('5h', 3)]),
      ],
      ['anthropic', 'openai'],
    );
    expect(model?.windowLabel).toBe('5h');
    expect(model?.percentLeft).toBe(3);
    expect(model?.providers.map((p) => p.id)).toEqual(['anthropic', 'openai']);
  });

  test('ignores unsupported providers and untimed windows', () => {
    const model = selectComposerQuota(
      [
        provider('anthropic', [timed('5h', 1)], { supported: false }),
        provider('anthropic', [{ ...timed('Credits', 2), value_label: 'x' } as CanvasQuotaWindow]),
        provider('anthropic', [timed('7d', 80, 604_800)]),
      ],
      ['anthropic'],
    );
    expect(model?.windowLabel).toBe('7d');
    expect(model?.percentLeft).toBe(80);
  });

  test('maps percent left to ok, warn, and over tones', () => {
    expect(levelOf(60)).toBe('ok');
    expect(levelOf(30)).toBe('warn');
    expect(levelOf(10)).toBe('over');
    expect(levelOf(0)).toBe('over');
  });

  test('reports an expired session as expired even when the window is healthy', () => {
    const model = selectComposerQuota(
      [provider('anthropic', [timed('5h', 90)], { auth_expired: true })],
      ['anthropic'],
    );
    expect(model?.level).toBe('expired');
    expect(model?.authExpired).toBe(true);
    expect(model?.percentLeft).toBe(90);
  });

  test('keeps the over tone when the session is also expired', () => {
    const model = selectComposerQuota(
      [provider('anthropic', [timed('5h', 4)], { auth_expired: true })],
      ['anthropic'],
    );
    expect(model?.level).toBe('over');
  });

  test('shows expired without a percentage when no timed window exists', () => {
    const model = selectComposerQuota(
      [provider('anthropic', [], { auth_expired: true })],
      ['anthropic'],
    );
    expect(model).not.toBeNull();
    expect(model?.window).toBeNull();
    expect(model?.percentLeft).toBeNull();
    expect(model?.level).toBe('expired');
  });

  test('clamps out-of-range percentages', () => {
    const model = selectComposerQuota([provider('cursor', [timed('5h', 140)])], ['cursor']);
    expect(model?.percentLeft).toBe(100);
    expect(model?.level).toBe('ok');
  });
});
