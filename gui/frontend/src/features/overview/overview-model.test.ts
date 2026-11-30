import { describe, expect, it } from 'bun:test';
import type { Issue } from '../../types/issue';
import {
  buildProjectDirectory,
  formatBytes,
  formatRelativeIso,
  isMarkdownFilename,
  languageBarColorClass,
  resolveOverviewFullPath,
  summarizeCanvas,
  summarizeIssues,
} from './overview-model';

describe('overview-model helpers', () => {
  it('formats byte sizes cleanly across units', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(1536)).toBe('1.5 KB');
    expect(formatBytes(2_500_000)).toBe('2.4 MB');
    expect(formatBytes(2_500_000_000)).toBe('2.33 GB');
  });

  it('formats relative ISO timestamps', () => {
    const base = Date.parse('2026-11-25T12:00:00Z');
    expect(formatRelativeIso('', base)).toBe('—');
    expect(formatRelativeIso('2026-11-25T11:59:45Z', base)).toBe('just now');
    expect(formatRelativeIso('2026-11-25T11:45:00Z', base)).toBe('15m ago');
    expect(formatRelativeIso('2026-11-25T09:00:00Z', base)).toBe('3h ago');
    expect(formatRelativeIso('2026-11-20T12:00:00Z', base)).toBe('5d ago');
  });

  it('cycles language bar color classes without empty values', () => {
    expect(languageBarColorClass(0)).toBe('bg-accent');
    expect(languageBarColorClass(8)).toBe('bg-accent');
  });

  it('summarizes issue counts, completion percentage, priorities, and highlights', () => {
    const issues: readonly Issue[] = [
      { id: 'f-1', title: 'Urgent ready', status: 'open', priority: 0, kind: 'bug' },
      { id: 'f-2', title: 'Active task', status: 'in_progress', priority: 1, kind: 'task' },
      { id: 'f-3', title: 'Blocked task', status: 'blocked', priority: 2, kind: 'task' },
      { id: 'f-4', title: 'Shipped', status: 'closed', priority: 2, kind: 'feature' },
    ];
    const summary = summarizeIssues(issues, ['f-1']);
    expect(summary.total).toBe(4);
    expect(summary.open).toBe(3);
    expect(summary.ready).toBe(1);
    expect(summary.inProgress).toBe(1);
    expect(summary.blocked).toBe(1);
    expect(summary.done).toBe(1);
    expect(summary.completionPct).toBe(25);
    expect(summary.highlights[0]?.id).toBe('f-1');
    expect(summary.byPriority.find((p) => p.priority === 0)?.count).toBe(1);
  });

  it('summarizes canvas board, drops, outcomes, and queue counters', () => {
    const summary = summarizeCanvas({
      boards: [{ id: 'b1', project_id: 'p1', title: 'Main', created_at: '', updated_at: '' }],
      thoughts: [
        {
          id: 't1',
          board_id: 'b1',
          branch_id: null,
          kind: 'root',
          title: 'Active card',
          body: '',
          issue_id: null,
          issue_repo: null,
          file_refs_json: '[]',
          meta_json: '{}',
          created_at: '',
          updated_at: '',
        },
        {
          id: 't2',
          board_id: 'b1',
          branch_id: null,
          kind: 'task',
          title: 'Archived card',
          body: '',
          issue_id: null,
          issue_repo: null,
          file_refs_json: '[]',
          meta_json: '{}',
          archived_at: '2026-11-25T10:00:00Z',
          created_at: '',
          updated_at: '',
        },
      ],
      branches: [],
      sessions: [],
      drops: [
        {
          id: 'd1',
          project_id: 'p1',
          board_id: 'b1',
          body: 'Note',
          kind: 'note',
          source: 'manual',
          tags_json: '[]',
          status: 'unsorted',
          target_thought_id: '',
          created_at: '',
          updated_at: '',
        },
      ],
      outcomes: [],
      jobs: [
        {
          id: 'j1',
          board_id: 'b1',
          repo_path: '',
          thought_id: '',
          issue_id: '',
          title: 'Build',
          kind: 'build',
          lane: 'sequential',
          provider: '',
          model: '',
          status: 'running',
          position: 0,
          log_text: '',
          diff_text: '',
          tokens_in: 0,
          tokens_out: 0,
          error_text: '',
          run_id: '',
          depends_on_job_id: '',
          step_index: 0,
          wave: 0,
          started_at: '',
          finished_at: '',
          created_at: '',
          updated_at: '',
        },
      ],
      improveItems: [],
    });

    expect(summary.boardCount).toBe(1);
    expect(summary.thoughtCount).toBe(1);
    expect(summary.unsortedDrops).toBe(1);
    expect(summary.activeJobs).toBe(1);
  });

  it('deduplicates and ranks workspace project directory items', () => {
    const dir = buildProjectDirectory({
      openTabs: ['C:\\Arbeit\\fabrik'],
      recentRepos: [
        { path: 'C:\\Arbeit\\fabrik', name: 'fabrik', parent: 'C:\\Arbeit' },
        { path: 'C:\\Arbeit\\calplan', name: 'calplan', parent: 'C:\\Arbeit' },
      ],
      siblings: [
        {
          path: 'C:\\Arbeit\\bd-neon',
          name: 'bd-neon',
          parent: 'C:\\Arbeit',
          is_fabrik: true,
          is_git: true,
        },
      ],
      currentRepo: 'C:\\Arbeit\\fabrik',
    });

    expect(dir.totalKnownCount).toBe(3);
    expect(dir.openTabCount).toBe(1);
    expect(dir.recentCount).toBe(2);
    expect(dir.siblingCount).toBe(1);
    expect(dir.items[0]?.name).toBe('fabrik');
    expect(dir.items[0]?.isActive).toBe(true);
  });

  it('detects markdown filenames and resolves full overview paths', () => {
    expect(isMarkdownFilename('README.md')).toBe(true);
    expect(isMarkdownFilename('docs/guide.mdx')).toBe(true);
    expect(isMarkdownFilename('notes.MARKDOWN')).toBe(true);
    expect(isMarkdownFilename('gui/app.go')).toBe(false);

    expect(resolveOverviewFullPath('C:\\Arbeit\\fabrik', 'gui/app.go')).toBe(
      'C:\\Arbeit\\fabrik\\gui\\app.go',
    );
    expect(resolveOverviewFullPath('/home/dev/fabrik', 'README.md')).toBe(
      '/home/dev/fabrik/README.md',
    );
    expect(resolveOverviewFullPath('C:\\Arbeit\\fabrik', '')).toBe('C:\\Arbeit\\fabrik');
    expect(resolveOverviewFullPath('', 'README.md')).toBe('');
  });
});
