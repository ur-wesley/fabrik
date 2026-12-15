import type { Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { invalidateIssueQueries } from '../../lib/queries';
import { readPreferredBuildOrchestration } from '../../lib/build-orchestration';
import { readPreferredBuildModel } from '../../lib/use-acp-model-selection';
import type { CreateIssueInput, Issue, UpdateIssueInput } from '../../types/issue';
import { parseAssigneeType } from '../../types/issue';
import type { TransitionOpts } from '../../components/issues/issue-detail-modal';
import type { BoardContext } from './task-model';
import { makeBuildJobInput } from './tasks-mutations';

export interface TasksIssueOpsDeps {
  readonly repo: Accessor<string | null>;
  readonly boardCtx: Accessor<BoardContext | null>;
  readonly issues: Accessor<readonly Issue[]>;
  readonly fetchAll: (force?: boolean) => Promise<void>;
  readonly refreshDetail: (id: string) => Promise<void>;
  readonly navigateToRoot: (boardId: string, thoughtId: string) => void;
}

export function createTasksIssueOps(deps: TasksIssueOpsDeps) {
  const handleCloseIssue = async (
    id: string,
    reason: string,
    by?: string,
    force?: boolean,
  ): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.closeIssue(current, id, reason, { by, force });
    if (res.isOk()) {
      toast.success(id.concat(' closed'));
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
      await deps.refreshDetail(id);
    } else {
      toast.error('Close failed: '.concat(res.error.message));
    }
  };

  const handleTransition = async (
    id: string,
    status: string,
    opts?: TransitionOpts,
  ): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.transitionIssue(current, id, status, opts);
    if (res.isOk()) {
      toast.success(`Moved ${id} to ${status}`);
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
      await deps.refreshDetail(id);
    } else {
      toast.error('Transition failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleUpdateIssue = async (id: string, input: UpdateIssueInput): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.updateIssue(current, id, input);
    if (res.isOk()) {
      toast.success(`Updated ${id}`);
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
      await deps.refreshDetail(id);
    } else {
      toast.error('Update failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleCreateSubtask = async (parentId: string, title: string): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.createIssue(current, {
      title,
      body: '',
      acceptance: '',
      kind: 'task',
      status: 'open',
      priority: 2,
      parent_id: parentId,
    });
    if (res.isOk()) {
      toast.success(`Subtask ${res.value.id} created`);
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
      await deps.refreshDetail(parentId);
    } else {
      toast.error('Subtask failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleQuickCreate = async (lane: 'backlog' | 'ready', title: string): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.createIssue(current, {
      title,
      body: '',
      acceptance: '',
      kind: lane === 'backlog' ? 'feature' : 'task',
      status: lane === 'backlog' ? 'backlog' : 'open',
      priority: 2,
    });
    if (res.isOk()) {
      toast.success(`${res.value.id} created`);
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
    } else {
      toast.error('Quick add failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleAddComment = async (id: string, body: string): Promise<void> => {
    const res = await api.addComment(deps.repo() ?? '', id, body);
    if (res.isOk()) {
      toast.success('Note saved');
      await deps.refreshDetail(id);
    } else {
      toast.error('Note failed: '.concat(res.error.message));
    }
  };

  const handleAddDep = async (blocked: string, blocker: string, kind = 'blocks'): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.addDependency(current, blocked, blocker, kind);
    if (res.isOk()) {
      toast.success('Dep: '.concat(blocker).concat(' → ').concat(blocked));
      if (current !== '') invalidateIssueQueries(current);
      await deps.fetchAll(true);
      await deps.refreshDetail(blocked);
    } else {
      toast.error('Dep failed: '.concat(res.error.message));
    }
  };

  const handleCreate = async (input: CreateIssueInput): Promise<void> => {
    const current = deps.repo() ?? '';
    const res = await api.createIssue(current, input);
    if (res.isErr()) throw new Error(res.error.message);
    toast.success(res.value.id.concat(' created'));
    if (input.assignee_type !== undefined && input.assignee_type !== '' && current !== '') {
      const assigneeType = parseAssigneeType(input.assignee_type);
      const assignRes = await api.assignIssue(current, res.value.id, {
        type: assigneeType === '' ? 'agent' : assigneeType,
        id: input.assignee_id ?? '',
        label: input.assignee_id ?? input.assignee_type,
      });
      if (assignRes.isErr()) {
        toast.error('Assign failed: '.concat(assignRes.error.message));
      }
    }
    if (current !== '') invalidateIssueQueries(current);
    await deps.fetchAll(true);
  };

  const handleEnqueue = async (id: string): Promise<void> => {
    const ctx = deps.boardCtx();
    const current = deps.repo();
    if (ctx === null || current === null || current === '') {
      toast.error('Repo + canvas board required.');
      return;
    }
    const pref = readPreferredBuildModel();
    const orch = readPreferredBuildOrchestration();
    const title = deps.issues().find((item) => item.id === id)?.title ?? '';
    const res = await api.canvasSchedulerEnqueue(
      ctx.boardId,
      makeBuildJobInput(current, id, title, {
        ...pref,
        agent: orch.agent,
        allowedSubagents: orch.allowedSubagents,
        subagentModels: orch.subagentModels,
      }),
    );
    if (res.isOk()) {
      toast.success(id.concat(' enqueued'));
      const stateRes = await api.canvasSchedulerGetBoardState(ctx.boardId);
      if (stateRes.isOk() && !stateRes.value.paused) {
        void api.canvasSchedulerStartBoard(ctx.boardId);
      }
      await deps.fetchAll(true);
    } else {
      toast.error('Enqueue failed: '.concat(res.error.message));
    }
  };

  const handleOpenRoot = async (id: string): Promise<void> => {
    const ctx = deps.boardCtx();
    const current = deps.repo();
    if (ctx === null || current === null || current === '') {
      toast.error('Repo + canvas board required.');
      return;
    }
    const res = await api.canvasSchedulerOpenIssueAsRoot(ctx.boardId, current, id);
    if (res.isOk()) {
      toast.success(id.concat(' opened as root node'));
      deps.navigateToRoot(ctx.boardId, res.value.id);
    } else {
      toast.error('Open as root failed: '.concat(res.error.message));
    }
  };

  return {
    handleCloseIssue,
    handleTransition,
    handleUpdateIssue,
    handleCreateSubtask,
    handleQuickCreate,
    handleAddComment,
    handleAddDep,
    handleCreate,
    handleEnqueue,
    handleOpenRoot,
  };
}
