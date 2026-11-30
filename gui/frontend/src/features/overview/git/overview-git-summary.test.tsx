import { describe, expect, it } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { buildMockProjectOverview } from '../../../lib/api/mock/mock-workspace-overview';
import type { ProjectOverview } from '../../../types/workspace';
import type { OverviewController } from '../use-overview-controller';
import { OverviewGitSummary } from './overview-git-summary';

async function waitFor<T>(probe: () => T | null | undefined, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const value = probe();
    if (value !== null && value !== undefined) {
      return value;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for UI');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function fakeCtrl(overview: ProjectOverview | null): OverviewController {
  const [ov] = createSignal(overview);
  // Only the fields the summary reads are provided.
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion
  return { overview: ov, repo: () => 'C:\\Arbeit\\fabrik' } as unknown as OverviewController;
}

describe('OverviewGitSummary', () => {
  it('shows branch, upstream counters, change counts and opens the workbench', async () => {
    const base = buildMockProjectOverview(['C:\\Arbeit\\fabrik'], []);
    const overview: ProjectOverview = {
      ...base,
      git: {
        ...base.git,
        is_git: true,
        branch: 'main',
        recent_commits: [
          {
            sha: 'abc1234def',
            subject: 'feat: summary',
            author: 'A',
            relative_time: '1 hour ago',
            committed_at: '',
          },
        ],
      },
    };
    let opened = 0;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <OverviewGitSummary ctrl={fakeCtrl(overview)} onOpenWorkbench={() => (opened += 1)} />,
      host,
    );

    const counts = await waitFor(() => host.querySelector('[data-testid="git-summary-counts"]'));
    expect(counts.textContent).toContain('1 staged');
    expect(counts.textContent).toContain('1 modified');
    expect(counts.textContent).toContain('1 untracked');
    expect(host.textContent).toContain('↑1');
    expect(host.textContent).toContain('feat: summary');

    Array.from(host.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Open workbench'))
      ?.click();
    expect(opened).toBe(1);

    dispose();
    host.remove();
  });

  it('renders nothing for a non-git folder', () => {
    const base = buildMockProjectOverview(['C:\\Arbeit\\fabrik'], []);
    const host = document.createElement('div');
    const dispose = render(
      () => (
        <OverviewGitSummary
          ctrl={fakeCtrl({ ...base, git: { ...base.git, is_git: false } })}
          onOpenWorkbench={() => undefined}
        />
      ),
      host,
    );
    expect(host.querySelector('[aria-label="Git summary"]')).toBeNull();
    dispose();
  });
});
