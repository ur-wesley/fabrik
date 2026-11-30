import { describe, expect, it } from 'bun:test';
import { type WikiBuildProgressEvent, matchesWikiBuild } from './wiki';

function ev(partial: Partial<WikiBuildProgressEvent>): WikiBuildProgressEvent {
  return {
    run_id: '',
    repo_path: '',
    stage: 'writing',
    total_pages: 0,
    completed_pages: 0,
    elapsed_ms: 0,
    ...partial,
  };
}

describe('matchesWikiBuild', () => {
  it('matches forward-slash Go paths to backslash GUI paths', () => {
    expect(
      matchesWikiBuild(
        ev({ repo_path: 'C:/Arbeit/fabrik', run_id: 'r1' }),
        'c:\\arbeit\\fabrik',
        '',
      ),
    ).toBe(true);
  });

  it('prefers run id when known', () => {
    expect(
      matchesWikiBuild(ev({ repo_path: 'D:/other', run_id: 'r1' }), 'C:\\Arbeit\\fabrik', 'r1'),
    ).toBe(true);
    expect(
      matchesWikiBuild(
        ev({ repo_path: 'C:/Arbeit/fabrik', run_id: 'r2' }),
        'C:\\Arbeit\\fabrik',
        'r1',
      ),
    ).toBe(false);
  });
});
