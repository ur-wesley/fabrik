import { describe, expect, it } from 'bun:test';
import { emptyCanvasLink } from '../types/canvas';
import {
  canNavBack,
  canNavForward,
  emptyNavTarget,
  formatNavLabel,
  initialNavHistory,
  navBack,
  navForward,
  pushNavSnapshot,
  replaceTopNavSnapshot,
} from './nav-history';

describe('nav-history', () => {
  it('dedupes consecutive identical snapshots', () => {
    let state = initialNavHistory('/repo', 'chats');
    const next = {
      repo: '/repo',
      screen: 'chats' as const,
      canvas: emptyCanvasLink(),
      target: emptyNavTarget(),
      label: 'chats',
    };
    state = pushNavSnapshot(state, next);
    expect(state.entries).toHaveLength(1);
    state = pushNavSnapshot(state, { ...next, label: 'Tasks', screen: 'tasks' });
    expect(state.entries).toHaveLength(2);
  });

  it('back and forward', () => {
    let state = initialNavHistory(null, 'graph');
    state = pushNavSnapshot(state, {
      repo: null,
      screen: 'tasks',
      canvas: {
        sub: 'projects',
        projectId: null,
        boardId: null,
        branchId: null,
        thoughtId: null,
        sessionId: null,
      },
      target: {
        issueId: 'f-abcdef01',
        observationId: null,
        thoughtId: null,
        branchId: null,
        sessionId: null,
        jobId: null,
        outcomeId: null,
        symbolId: null,
      },
      label: 'Task f-abcdef01',
    });
    expect(canNavBack(state)).toBe(true);
    const back = navBack(state);
    expect(back?.index).toBe(0);
    expect(canNavForward(back ?? state)).toBe(true);
    const fwd = navForward(back ?? state);
    expect(fwd?.index).toBe(1);
  });

  it('tracks settingsSection differences and formats labels', () => {
    let state = initialNavHistory('/repo', 'settings', {
      settingsSection: 'workspace',
      label: formatNavLabel('settings', { settingsSection: 'workspace' }),
    });
    expect(state.entries[0]?.label).toBe('Settings · Workspace');
    state = pushNavSnapshot(state, {
      repo: '/repo',
      screen: 'settings',
      settingsSection: 'cli',
      canvas: emptyCanvasLink(),
      target: emptyNavTarget(),
      label: formatNavLabel('settings', { settingsSection: 'cli' }),
    });
    expect(state.entries).toHaveLength(2);
    expect(state.entries[1]?.label).toBe('Settings · CLI & MCP');
    expect(formatNavLabel('graph', { canvas: { ...emptyCanvasLink(), sub: 'gantt' } })).toBe(
      'Canvas · Timeline',
    );
    expect(formatNavLabel('overview', { overviewSubroute: 'code' })).toBe('Overview');
    expect(formatNavLabel('overview', { overviewSubroute: 'wiki' })).toBe('Overview · Wiki');
    expect(formatNavLabel('ideas')).toBe('Ideas');

    let ovState = initialNavHistory('/repo', 'overview', {
      overviewSubroute: 'code',
      label: formatNavLabel('overview', { overviewSubroute: 'code' }),
    });
    ovState = pushNavSnapshot(ovState, {
      repo: '/repo',
      screen: 'overview',
      overviewSubroute: 'wiki',
      canvas: emptyCanvasLink(),
      target: emptyNavTarget(),
      label: formatNavLabel('overview', { overviewSubroute: 'wiki' }),
    });
    expect(ovState.entries).toHaveLength(2);
    expect(ovState.entries[1]?.label).toBe('Overview · Wiki');
  });

  it('coalesces same-turn top replacement and collapses when reverting to previous entry', () => {
    let state = initialNavHistory('/repo', 'overview', { label: 'Overview' });
    state = pushNavSnapshot(state, {
      repo: '/repo',
      screen: 'overview',
      canvas: { ...emptyCanvasLink(), boardId: 'b1', thoughtId: 't1' },
      target: emptyNavTarget(),
      label: 'Overview',
    });
    state = replaceTopNavSnapshot(state, {
      repo: '/repo',
      screen: 'graph',
      canvas: { ...emptyCanvasLink(), boardId: 'b1', thoughtId: 't1' },
      target: emptyNavTarget(),
      label: 'Canvas',
    });
    expect(state.entries).toHaveLength(2);
    expect(state.index).toBe(1);
    expect(state.entries[1]?.screen).toBe('graph');

    state = replaceTopNavSnapshot(state, {
      repo: '/repo',
      screen: 'overview',
      canvas: emptyCanvasLink(),
      target: emptyNavTarget(),
      label: 'Overview',
    });
    expect(state.entries).toHaveLength(1);
    expect(state.index).toBe(0);
  });
});

describe('nav-history overview git subroute', () => {
  it('labels the git subroute', () => {
    expect(formatNavLabel('overview', { overviewSubroute: 'git' })).toBe('Overview · Git');
  });
});
