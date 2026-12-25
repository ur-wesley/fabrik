import { describe, expect, test } from 'bun:test';
import type { ChatGateStatusView } from './api';
import { nextFramePhase, resolveT3ChatScreenView } from './screen-state';

function status(overrides: Partial<ChatGateStatusView> = {}): ChatGateStatusView {
  return {
    state: 'ready',
    message: '',
    t3Version: '',
    webVersion: '',
    ...overrides,
  };
}

const base = {
  statusLoading: false,
  status: null,
  statusError: null,
  frameStarted: false,
  framePhase: 'idle' as const,
};

describe('nextFramePhase', () => {
  test('a late ready recovers from timed-out and error', () => {
    expect(nextFramePhase('timed-out', 'ready')).toBe('ready');
    expect(nextFramePhase('error', 'ready')).toBe('ready');
  });

  test('timeout after ready is ignored and retry starts loading again', () => {
    expect(nextFramePhase('ready', 'timeout')).toBe('ready');
    expect(nextFramePhase('loading', 'timeout')).toBe('timed-out');
    expect(nextFramePhase('timed-out', 'retry')).toBe('loading');
    expect(nextFramePhase('loading', 'url-set')).toBe('loading');
    expect(nextFramePhase('timed-out', 'reset')).toBe('idle');
  });
});

describe('resolveT3ChatScreenView', () => {
  test('loading while status is pending', () => {
    expect(resolveT3ChatScreenView({ ...base, statusLoading: true })).toEqual({ kind: 'loading' });
  });

  test('no-web-build, t3-not-installed, t3-stopped and error states', () => {
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: status({ state: 'no-web-build', message: 'Set the folder' }),
      }),
    ).toEqual({ kind: 'no-web-build', message: 'Set the folder' });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: status({ state: 't3-not-installed', message: 'Install it' }),
      }),
    ).toEqual({ kind: 't3-not-installed', message: 'Install it' });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: status({ state: 't3-stopped', message: 'Start it' }),
      }),
    ).toEqual({ kind: 't3-stopped', message: 'Start it' });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: status({ state: 'error', message: 'Boom' }),
      }),
    ).toEqual({ kind: 'error', message: 'Boom' });
  });

  test('ready frame waits for child ready, then shows Retry after timeout, and recovers late', () => {
    const ready = status({ state: 'ready' });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: ready,
        frameStarted: true,
        framePhase: 'loading',
      }),
    ).toMatchObject({ kind: 'frame', notice: null, waitingForReady: true, showRetry: false });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: ready,
        frameStarted: true,
        framePhase: 'timed-out',
      }),
    ).toMatchObject({ kind: 'frame', waitingForReady: false, showRetry: true });
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: ready,
        frameStarted: true,
        framePhase: 'ready',
      }),
    ).toMatchObject({ kind: 'frame', waitingForReady: false, showRetry: false });
  });

  test('version-mismatch shows a notice above a working frame', () => {
    const view = resolveT3ChatScreenView({
      ...base,
      status: status({
        state: 'version-mismatch',
        message: 'Versions differ',
        t3Version: '1.2.0',
        webVersion: '1.1.0',
      }),
      frameStarted: true,
      framePhase: 'ready',
    });
    expect(view.kind).toBe('frame');
    if (view.kind === 'frame') {
      expect(view.notice).toContain('Versions differ');
      expect(view.notice).toContain('1.2.0');
      expect(view.notice).toContain('1.1.0');
      expect(view.showRetry).toBe(false);
    }
  });

  test('t3-stopped switches to the frame while FrameURL is loading after Start', () => {
    expect(
      resolveT3ChatScreenView({
        ...base,
        status: status({ state: 't3-stopped', message: 'Start it' }),
        frameStarted: true,
        framePhase: 'loading',
      }),
    ).toMatchObject({ kind: 'frame', waitingForReady: true, showRetry: false });
  });

  test('status failure without a snapshot is an error with a message', () => {
    expect(resolveT3ChatScreenView({ ...base, statusError: 'offline', status: null })).toEqual({
      kind: 'error',
      message: 'offline',
    });
  });
});
