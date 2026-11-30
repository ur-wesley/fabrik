import type {
  CanvasDropItem,
  CanvasOutcome,
  CanvasQueueJob,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import {
  createAsyncDecisionPreset,
  createOptimisticCheckpoint,
  rollbackOptimisticData,
} from '../../lib/decision-machine';
import { fetchIssueDetail } from '../../lib/queries';
import type { IssueDetail } from '../../types/issue';
import type { BoardContext } from './triage-model';

export function createNextIssueDetailMachine() {
  return createAsyncDecisionPreset<
    { readonly repo: string; readonly issueId: string },
    IssueDetail | null
  >({
    id: 'next-issue-detail',
    initialData: null,
    run: ({ repo, issueId }) => fetchIssueDetail(repo, issueId),
  });
}

function replaceRestoredById<T extends { readonly id: string }>(
  list: readonly T[],
  oldId: string,
  created: T,
): readonly T[] {
  let replaced = false;
  const next = list.map((item) => {
    if (!replaced && item.id === oldId) {
      replaced = true;
      return created;
    }
    return item;
  });
  return replaced ? next : [...next, created];
}

export async function restoreOutcomeWithRollback(params: {
  readonly ctx: BoardContext;
  readonly snapshot: CanvasOutcome;
  readonly getList: () => readonly CanvasOutcome[];
  readonly setList: (next: readonly CanvasOutcome[]) => void;
  readonly onError: (message: string) => void;
}): Promise<boolean> {
  const baseline = params.getList();
  const optimistic = [...baseline, params.snapshot];
  const checkpoint = createOptimisticCheckpoint(baseline, optimistic, Date.now());
  params.setList(optimistic);

  const res = await api.canvasCreateOutcome(params.ctx.boardId, {
    ThoughtID: params.snapshot.thought_id ?? '',
    SessionID: params.snapshot.session_id ?? '',
    Summary: params.snapshot.summary,
    Status: 'pending',
    TargetThoughtID: params.snapshot.target_thought_id ?? '',
    MemObsID: params.snapshot.mem_obs_id ?? '',
  });
  if (res.isErr()) {
    params.setList(rollbackOptimisticData(checkpoint, baseline));
    params.onError(res.error.message);
    return false;
  }
  params.setList(replaceRestoredById(params.getList(), params.snapshot.id, res.value));
  return true;
}

export async function restoreDropWithRollback(params: {
  readonly snapshot: CanvasDropItem;
  readonly getList: () => readonly CanvasDropItem[];
  readonly setList: (next: readonly CanvasDropItem[]) => void;
  readonly onError: (message: string) => void;
}): Promise<boolean> {
  const baseline = params.getList();
  const optimistic = [...baseline, params.snapshot];
  const checkpoint = createOptimisticCheckpoint(baseline, optimistic, Date.now());
  params.setList(optimistic);

  const scoped = (params.snapshot.project_id ?? '').trim();
  const res = await api.canvasCreateDropItem(scoped, {
    ProjectID: scoped,
    ClearProject: scoped === '',
    BoardID: params.snapshot.board_id ?? '',
    Body: params.snapshot.body,
    Kind: params.snapshot.kind,
    Source: params.snapshot.source,
    TagsJSON: params.snapshot.tags_json,
    Status: 'unsorted',
    TargetThoughtID: params.snapshot.target_thought_id ?? '',
  });
  if (res.isErr()) {
    params.setList(rollbackOptimisticData(checkpoint, baseline));
    params.onError(res.error.message);
    return false;
  }
  params.setList(replaceRestoredById(params.getList(), params.snapshot.id, res.value));
  return true;
}

export async function restoreQueueJobWithRollback(params: {
  readonly ctx: BoardContext;
  readonly snapshot: CanvasQueueJob;
  readonly getList: () => readonly CanvasQueueJob[];
  readonly setList: (next: readonly CanvasQueueJob[]) => void;
  readonly onError: (message: string) => void;
}): Promise<boolean> {
  const baseline = params.getList();
  const optimistic = [...baseline, params.snapshot];
  const checkpoint = createOptimisticCheckpoint(baseline, optimistic, Date.now());
  params.setList(optimistic);

  const res = await api.canvasCreateQueueJob(params.ctx.boardId, {
    RepoPath: params.snapshot.repo_path,
    ThoughtID: params.snapshot.thought_id ?? '',
    IssueID: params.snapshot.issue_id ?? '',
    Title: params.snapshot.title ?? '',
    Kind: params.snapshot.kind,
    Lane: params.snapshot.lane,
    Provider: params.snapshot.provider,
    Model: params.snapshot.model,
    Status: 'queued',
    Position: params.snapshot.position,
    RunID: params.snapshot.run_id ?? '',
    DependsOnJobID: params.snapshot.depends_on_job_id ?? '',
    StepIndex: params.snapshot.step_index,
  });
  if (res.isErr()) {
    params.setList(rollbackOptimisticData(checkpoint, baseline));
    params.onError(res.error.message);
    return false;
  }
  params.setList(replaceRestoredById(params.getList(), params.snapshot.id, res.value));
  return true;
}
