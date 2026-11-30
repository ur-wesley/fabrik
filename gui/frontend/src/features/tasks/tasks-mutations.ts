import { createMutation } from '@tanstack/solid-query';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { fabrikKeys, invalidateIssueQueries } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import { isClosedIssueStatus } from './task-model';
import type { StatusFilter } from './tasks-toolbar';

export function jobRank(status: string): number {
  if (status === 'running') return 3;
  if (status === 'queued') return 2;
  return 1;
}

export function groupJobsByIssue(
  boardJobs: readonly CanvasQueueJob[],
): ReadonlyMap<string, readonly CanvasQueueJob[]> {
  const grouped = new Map<string, CanvasQueueJob[]>();
  for (const job of boardJobs) {
    const iid = (job.issue_id ?? '').trim();
    if (iid === '') continue;
    const list = grouped.get(iid) ?? [];
    list.push(job);
    grouped.set(iid, list);
  }
  for (const list of grouped.values()) {
    list.sort((a, b) => {
      const r = jobRank(b.status) - jobRank(a.status);
      if (r !== 0) return r;
      return (b.updated_at || b.created_at).localeCompare(a.updated_at || a.created_at);
    });
  }
  return grouped;
}

export function pickLatestJobs(
  byIssue: ReadonlyMap<string, readonly CanvasQueueJob[]>,
): ReadonlyMap<string, CanvasQueueJob> {
  const map = new Map<string, CanvasQueueJob>();
  for (const [iid, list] of byIssue) {
    const first = list[0];
    if (first !== undefined) map.set(iid, first);
  }
  return map;
}

export function groupThoughtsByIssue(
  boardThoughts: readonly CanvasThought[],
): ReadonlyMap<string, readonly CanvasThought[]> {
  const map = new Map<string, CanvasThought[]>();
  for (const th of boardThoughts) {
    const iid = (th.issue_id ?? '').trim();
    if (iid === '') continue;
    const list = map.get(iid) ?? [];
    list.push(th);
    map.set(iid, list);
  }
  return map;
}

export function makeBuildJobInput(
  repoPath: string,
  issueId: string,
  title: string,
  pref: {
    readonly provider: string;
    readonly model: string;
    readonly agent?: string;
    readonly allowedSubagents?: readonly string[];
    readonly subagentModels?: Readonly<Record<string, string>>;
  },
) {
  return {
    RepoPath: repoPath,
    ThoughtID: '',
    IssueID: issueId,
    Title: title,
    Kind: 'build',
    Lane: 'sequential',
    Provider: pref.provider,
    Model: pref.model,
    Agent: pref.agent ?? '',
    AllowedSubagents: pref.allowedSubagents ? [...pref.allowedSubagents] : null,
    SubagentModels: pref.subagentModels ? { ...pref.subagentModels } : null,
    Status: 'queued',
    Position: 0,
    RunID: '',
    DependsOnJobID: '',
    StepIndex: 0,
  };
}

export function matchesStatus(issue: Issue, filter: StatusFilter, ready: boolean): boolean {
  if (filter === 'all') return true;
  if (filter === 'ready') return ready;
  const s = issue.status.toLowerCase();
  if (filter === 'backlog') return s === 'backlog' || (s === 'open' && !ready);
  if (filter === 'progress') return s === 'in_progress' || s === 'active' || s === 'wip';
  if (filter === 'review') return s === 'in_review';
  if (filter === 'testing') return s === 'needs_testing';
  if (filter === 'blocked') return s === 'blocked';
  return isClosedIssueStatus(s);
}

export function matchesQuery(issue: Issue, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (q === '') return true;
  return (
    issue.id.toLowerCase().includes(q) ||
    issue.title.toLowerCase().includes(q) ||
    (issue.labels?.some((l) => l.toLowerCase().includes(q)) ?? false)
  );
}

export function extractEventBoardId(payloadData: unknown): string {
  if (typeof payloadData === 'object' && payloadData !== null && 'board_id' in payloadData) {
    const val = (payloadData as { readonly board_id?: unknown }).board_id;
    return typeof val === 'string' ? val : '';
  }
  return '';
}

export function createTaskClaimMutations(
  repo: () => string | null,
  refreshDetail: (id: string) => Promise<void>,
) {
  const claimMutation = createMutation(() => ({
    mutationFn: async (id: string) => {
      const current = repo();
      if (current === null || current === '') throw new Error('No repo selected');
      const res = await api.claimIssue(current, id);
      if (!res.isOk()) throw res.error;
    },
    onMutate: async (id: string) => {
      const current = repo();
      if (current === null || current === '') return undefined;
      const key = fabrikKeys.issues(current);
      await queryClient.cancelQueries({ queryKey: key });
      const previous = queryClient.getQueryData<readonly Issue[]>(key);
      if (previous !== undefined) {
        queryClient.setQueryData<readonly Issue[]>(
          key,
          previous.map((issue) =>
            issue.id === id ? { ...issue, assignee: 'fabrik', status: 'active' } : issue,
          ),
        );
      }
      return { previous, repo: current };
    },
    onError: (err, _id, context) => {
      if (context?.previous !== undefined) {
        queryClient.setQueryData(fabrikKeys.issues(context.repo), context.previous);
      }
      const message = err instanceof Error ? err.message : String(err);
      toast.error('Claim failed: '.concat(message));
    },
    onSuccess: (_data, id) => {
      toast.success(id.concat(' claimed'));
      const current = repo();
      if (current !== null && current !== '') invalidateIssueQueries(current);
      void refreshDetail(id);
    },
  }));

  const unclaimMutation = createMutation(() => ({
    mutationFn: async (id: string) => {
      const current = repo();
      if (current === null || current === '') throw new Error('No repo selected');
      const res = await api.unclaimIssue(current, id);
      if (!res.isOk()) throw res.error;
    },
    onMutate: async (id: string) => {
      const current = repo();
      if (current === null || current === '') return undefined;
      const key = fabrikKeys.issues(current);
      await queryClient.cancelQueries({ queryKey: key });
      const previous = queryClient.getQueryData<readonly Issue[]>(key);
      if (previous !== undefined) {
        queryClient.setQueryData<readonly Issue[]>(
          key,
          previous.map((issue) =>
            issue.id === id ? { ...issue, assignee: undefined, status: 'open' } : issue,
          ),
        );
      }
      return { previous, repo: current };
    },
    onError: (err, _id, context) => {
      if (context?.previous !== undefined) {
        queryClient.setQueryData(fabrikKeys.issues(context.repo), context.previous);
      }
      const message = err instanceof Error ? err.message : String(err);
      toast.error('Unclaim failed: '.concat(message));
    },
    onSuccess: (_data, id) => {
      toast.success(id.concat(' released'));
      const current = repo();
      if (current !== null && current !== '') invalidateIssueQueries(current);
      void refreshDetail(id);
    },
  }));

  return { claimMutation, unclaimMutation };
}
