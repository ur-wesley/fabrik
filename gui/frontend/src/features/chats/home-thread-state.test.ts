import { describe, expect, it } from 'bun:test';
import { createHomeThreadState } from './home-thread-state';

const HOME = { boardId: 'b-scratch', isHome: true };
const PROJECT = { boardId: 'b-main', isHome: false };

function build(input: {
  thread: Pick<typeof HOME, 'boardId' | 'isHome'> | null;
  selectedBoardId: string | null;
  selectedSessionId: string | null;
  effectiveBoardId: string | null;
  threads?: readonly Pick<typeof HOME, 'boardId' | 'isHome'>[];
  homeBoardIds?: readonly string[];
}) {
  const state = createHomeThreadState({
    explicitBoardId: () => null,
    threads: () => input.threads ?? [],
    selectedThread: () => input.thread,
    selectedBoardId: () => input.selectedBoardId,
    selectedSessionId: () => input.selectedSessionId,
    effectiveBoardId: () => input.effectiveBoardId,
  });
  state.setHomeBoardIds(input.homeBoardIds ?? ['b-scratch']);
  return state;
}

describe('createHomeThreadState', () => {
  it('a Home thread selected makes Home selected and centers its board', () => {
    const state = build({
      thread: HOME,
      selectedBoardId: 'b-scratch',
      selectedSessionId: 's-home',
      effectiveBoardId: 'b-repo',
    });
    expect(state.isHomeSelected()).toBe(true);
    expect(state.centerBoardId()).toBe('b-scratch');
  });

  it('a board-only Scratch selection centers Scratch even when the repo board is effective', () => {
    const state = build({
      thread: null,
      selectedBoardId: 'b-scratch',
      selectedSessionId: null,
      effectiveBoardId: 'b-repo',
    });
    expect(state.isHomeSelected()).toBe(true);
    expect(state.centerBoardId()).toBe('b-scratch');
  });

  it('a project thread selected is not Home and centers its own board', () => {
    const state = build({
      thread: PROJECT,
      selectedBoardId: 'b-main',
      selectedSessionId: 's-project',
      effectiveBoardId: 'b-repo',
    });
    expect(state.isHomeSelected()).toBe(false);
    expect(state.centerBoardId()).toBe('b-main');
  });

  it('a board becomes Home once addHomeBoardId adds it, even before the refresh lands', () => {
    const state = build({
      thread: null,
      selectedBoardId: 'b-scratch',
      selectedSessionId: null,
      effectiveBoardId: 'b-repo',
      homeBoardIds: [],
    });
    expect(state.isHomeSelected()).toBe(false);
    expect(state.centerBoardId()).toBe('b-repo');
    state.addHomeBoardId('b-scratch');
    state.addHomeBoardId('b-scratch');
    expect(state.homeBoardIds()).toEqual(['b-scratch']);
    expect(state.isHomeSelected()).toBe(true);
    expect(state.centerBoardId()).toBe('b-scratch');
  });

  it('a New thread never picks the Home board when a project thread exists', () => {
    const state = build({
      thread: null,
      selectedBoardId: 'b-scratch',
      selectedSessionId: null,
      effectiveBoardId: 'b-repo',
      threads: [HOME, PROJECT],
    });
    expect(state.newThreadBoardId()).toBe('b-main');
  });
});
