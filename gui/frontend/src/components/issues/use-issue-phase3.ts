import { createEffect, createMemo, createSignal, onCleanup } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  api,
  EMPTY_ASSIGNEE,
  type AgentWorkload,
  type AssigneeSelection,
  type DeliveryMode,
  type IssueTriggerPreview,
  type QuickAction,
  type TeamSquadActivity,
} from '../../lib/api';
import type { TeamAgent, TeamSkill, TeamSquad } from '../../lib/api/team-api';
import { routeChatOpen } from '../../lib/chat-open-route';
import type { TriggerDeliveryState } from './issue-trigger-preview';
import { useAppContext } from '../../context/app-context';

const PREVIEW_DEBOUNCE_MS = 350;

const DEFAULT_TRIGGER_STATE: TriggerDeliveryState = { skipped: false, mode: 'queued' };

export interface IssuePhase3Options {
  readonly issueId: () => string | null;
  readonly status: () => string;
  readonly assigneeLabel: () => string;
  readonly draft: () => string;
  readonly onDetailRefresh?: () => void;
}

function toPickerAgents(
  agents: readonly TeamAgent[],
): { id: string; slug: string; name: string }[] {
  return agents.map((a) => ({ id: a.id, slug: a.slug, name: a.name }));
}

function toPickerSquads(
  squads: readonly TeamSquad[],
  agents: readonly TeamAgent[],
): { id: string; slug: string; name: string; leaderName: string }[] {
  const byId = new Map(agents.map((a) => [a.id, a.name]));
  return squads.map((s) => ({
    id: s.id,
    slug: s.slug,
    name: s.name,
    leaderName: byId.get(s.leader_id) ?? s.leader_id,
  }));
}

/** Phase 3B data + mutations for one issue: assignees, runs, triggers, quick actions. */
export function useIssuePhase3(opts: IssuePhase3Options) {
  const [state, actions] = useAppContext();
  const repo = (): string => state.currentRepo ?? '';
  const [agents, setAgents] = createSignal<readonly TeamAgent[]>([]);
  const [squads, setSquads] = createSignal<readonly TeamSquad[]>([]);
  const [workloads, setWorkloads] = createSignal<readonly AgentWorkload[]>([]);
  const [skills, setSkills] = createSignal<readonly TeamSkill[]>([]);
  const [quickActions, setQuickActions] = createSignal<readonly QuickAction[]>([]);
  const [quickLoading, setQuickLoading] = createSignal(false);
  const [runs, setRuns] = createSignal<readonly CanvasQueueJob[]>([]);
  const [runsLoading, setRunsLoading] = createSignal(false);
  const [busyJobId, setBusyJobId] = createSignal<string | null>(null);
  const [busyQuickActionId, setBusyQuickActionId] = createSignal<string | null>(null);
  const [assigning, setAssigning] = createSignal(false);
  const [preview, setPreview] = createSignal<IssueTriggerPreview | null>(null);
  const [previewLoading, setPreviewLoading] = createSignal(false);
  const [triggerStates, setTriggerStates] = createSignal<ReadonlyMap<string, TriggerDeliveryState>>(
    new Map(),
  );
  const [squadActivity, setSquadActivity] = createSignal<readonly TeamSquadActivity[]>([]);
  const [assignee, setAssignee] = createSignal<AssigneeSelection>(EMPTY_ASSIGNEE);

  const issueId = (): string | null => opts.issueId();

  const loadDirectory = async (): Promise<void> => {
    const [aRes, sRes, wRes, skRes] = await Promise.all([
      api.listAgents(false),
      api.listSquads(false),
      api.listAgentWorkloads(),
      api.listSkills(),
    ]);
    if (aRes.isOk()) setAgents(aRes.value);
    if (sRes.isOk()) setSquads(sRes.value);
    if (wRes.isOk()) setWorkloads(wRes.value);
    if (skRes.isOk()) setSkills(skRes.value);
  };

  const loadQuickActions = async (): Promise<void> => {
    setQuickLoading(true);
    const res = await api.listQuickActions(false);
    if (res.isOk()) setQuickActions(res.value);
    setQuickLoading(false);
  };

  const loadRuns = async (): Promise<void> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '') return;
    setRunsLoading(true);
    const res = await api.listIssueRuns(repoPath, id);
    if (res.isOk()) setRuns(res.value);
    setRunsLoading(false);
  };

  const loadActivity = async (): Promise<void> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '') return;
    const lists = await Promise.all(
      squads().map((s) => api.listSquadActivity(s.id, repoPath, id, 20)),
    );
    const merged: TeamSquadActivity[] = [];
    for (const res of lists) {
      if (res.isOk()) merged.push(...res.value);
    }
    merged.sort((a, b) => (a.created_at ?? '').localeCompare(b.created_at ?? ''));
    setSquadActivity(merged.slice(-10));
  };

  const refreshAll = async (): Promise<void> => {
    await Promise.all([loadRuns(), loadActivity(), loadQuickActions()]);
  };

  createEffect(() => {
    const id = issueId();
    if (id === null || id === '') return;
    void loadDirectory().then(() => {
      void loadRuns();
      void loadActivity();
    });
    void loadQuickActions();
  });

  // Live refresh: issue + comment + queue events reload runs/activity/detail.
  createEffect(() => {
    const id = issueId();
    if (id === null || id === '') return;
    const offs: (() => void)[] = [];
    try {
      const onIssue = (payload: { data?: { issue_id?: string } }): void => {
        const incoming = payload?.data?.issue_id ?? '';
        if (incoming !== '' && incoming !== id) return;
        void loadRuns();
        void loadActivity();
        opts.onDetailRefresh?.();
      };
      const onQueue = (): void => {
        void loadRuns();
      };
      offs.push(Events.On('issue-updated', onIssue));
      offs.push(Events.On('issue-comment-added', onIssue));
      offs.push(Events.On('canvas-queue-updated', onQueue));
    } catch {
      /* vite dev: no Wails event bus */
    }
    onCleanup(() => {
      for (const off of offs) {
        try {
          off();
        } catch {
          /* ignore */
        }
      }
    });
  });

  // Debounced trigger preview for the composer draft.
  createEffect(() => {
    const id = issueId();
    const repoPath = repo();
    const body = opts.draft();
    if (id === null || id === '' || repoPath === '' || body.trim() === '') {
      setPreview(null);
      setPreviewLoading(false);
      return;
    }
    const isNote = body.trimStart().startsWith('/note');
    setPreviewLoading(true);
    const timer = window.setTimeout(() => {
      void (async () => {
        const res = await api.previewCommentTriggers(repoPath, id, body, isNote);
        setPreviewLoading(false);
        if (res.isErr()) {
          setPreview(null);
          return;
        }
        setPreview(res.value);
        setTriggerStates((prev) => {
          const next = new Map(prev);
          for (const t of res.value.targets ?? []) {
            const key = `${t.kind}:${t.id !== '' ? t.id : t.slug}`;
            if (!next.has(key)) {
              next.set(key, {
                skipped: false,
                mode: t.supports_live_steer && t.active_job_id !== '' ? 'live' : 'queued',
              });
            }
          }
          return next;
        });
      })();
    }, PREVIEW_DEBOUNCE_MS);
    onCleanup(() => window.clearTimeout(timer));
  });

  const toggleSkip = (targetId: string, skipped: boolean): void => {
    setTriggerStates((prev) => {
      const next = new Map(prev);
      const current = next.get(targetId) ?? DEFAULT_TRIGGER_STATE;
      next.set(targetId, { ...current, skipped });
      return next;
    });
  };

  const setDelivery = (targetId: string, mode: DeliveryMode): void => {
    setTriggerStates((prev) => {
      const next = new Map(prev);
      const current = next.get(targetId) ?? DEFAULT_TRIGGER_STATE;
      next.set(targetId, { ...current, mode });
      return next;
    });
  };

  const assign = async (next: AssigneeSelection): Promise<void> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '' || assigning()) return;
    setAssigning(true);
    const res = await api.assignIssue(repoPath, id, next);
    setAssigning(false);
    if (res.isErr()) {
      toast.error(`Assign failed: ${res.error.message}`);
      return;
    }
    setAssignee(next);
    toast.success(next.type === '' ? `${id} unassigned` : `${id} → ${next.label}`);
    opts.onDetailRefresh?.();
  };

  const discussInChat = async (): Promise<void> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '') return;
    const res = await api.openOrCreateIssueChat(repoPath, id, opts.assigneeLabel());
    if (res.isErr()) {
      toast.error(`Chat failed: ${res.error.message}`);
      return;
    }
    routeChatOpen({
      threadId: res.value.session_id,
      navigate: () => {
        actions.navigateCanvas({ sessionId: res.value.session_id, boardId: res.value.board_id });
        actions.setScreen('chats');
      },
    });
  };

  const stopRun = async (jobId: string): Promise<void> => {
    setBusyJobId(jobId);
    const res = await api.canvasSchedulerCancelJob(jobId);
    setBusyJobId(null);
    if (res.isErr()) {
      toast.error(`Stop failed: ${res.error.message}`);
      return;
    }
    toast.success('Run stopped');
    await loadRuns();
  };

  const retryRun = async (jobId: string, fresh: boolean): Promise<void> => {
    setBusyJobId(jobId);
    const res = await api.retryIssueRun(jobId, fresh);
    setBusyJobId(null);
    if (res.isErr()) {
      toast.error(`Retry failed: ${res.error.message}`);
      return;
    }
    toast.success(fresh ? 'Retried with a fresh session' : 'Retrying with the same agent');
    await loadRuns();
  };

  const runQuickAction = async (actionId: string): Promise<void> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '') return;
    setBusyQuickActionId(actionId);
    const res = await api.runQuickAction(actionId, repoPath, id);
    setBusyQuickActionId(null);
    if (res.isErr()) {
      toast.error(`Quick action failed: ${res.error.message}`);
      return;
    }
    toast.success('Quick action started');
    await loadRuns();
  };

  /**
   * Post a comment honoring the trigger preview: "live" steers the active
   * run, "restart" stops it first, all-skipped posts as a silent note.
   */
  const postRichComment = async (body: string): Promise<boolean> => {
    const id = issueId();
    const repoPath = repo();
    if (id === null || id === '' || repoPath === '' || body.trim() === '') return false;
    const targets = preview()?.targets ?? [];
    const states = triggerStates();
    const liveTargets = targets.filter((t) => {
      const key = `${t.kind}:${t.id !== '' ? t.id : t.slug}`;
      const st = states.get(key);
      return (
        st !== undefined &&
        !st.skipped &&
        st.mode === 'live' &&
        (t.active_job_id ?? '') !== '' &&
        t.supports_live_steer
      );
    });
    const restartTargets = targets.filter((t) => {
      const key = `${t.kind}:${t.id !== '' ? t.id : t.slug}`;
      const st = states.get(key);
      return (
        st !== undefined && !st.skipped && st.mode === 'restart' && (t.active_job_id ?? '') !== ''
      );
    });
    const anyIncluded = targets.some((t) => {
      const key = `${t.kind}:${t.id !== '' ? t.id : t.slug}`;
      return !states.get(key)?.skipped;
    });
    const asNote = body.trimStart().startsWith('/note') || (targets.length > 0 && !anyIncluded);
    const cleanBody = body.replace(/^\/note\s+/, '');
    for (const t of restartTargets) {
      await api.canvasSchedulerCancelJob(t.active_job_id ?? '');
    }
    const res = await api.postIssueComment(repoPath, id, cleanBody, { isNote: asNote });
    if (res.isErr()) {
      toast.error(`Comment failed: ${res.error.message}`);
      return false;
    }
    for (const t of liveTargets) {
      const steer = await api.steerIssueRun(t.active_job_id ?? '', cleanBody);
      if (steer.isErr()) {
        toast.error(`Steer failed: ${steer.error.message}`);
      }
    }
    if (!asNote && liveTargets.length === 0) {
      toast.success('Comment posted');
    } else if (liveTargets.length > 0) {
      toast.success('Steered into the live run');
    } else {
      toast.success('Note saved');
    }
    await refreshAll();
    opts.onDetailRefresh?.();
    return true;
  };

  const pickerAgents = createMemo(() => toPickerAgents(agents()));
  const pickerSquads = createMemo(() => toPickerSquads(squads(), agents()));
  const skillOptions = createMemo(() => skills().map((s) => ({ slug: s.slug, name: s.name })));

  return {
    agents,
    squads,
    workloads,
    skills,
    quickActions,
    quickLoading,
    runs,
    runsLoading,
    busyJobId,
    busyQuickActionId,
    assigning,
    preview,
    previewLoading,
    triggerStates,
    toggleSkip,
    setDelivery,
    squadActivity,
    assignee,
    setAssignee,
    pickerAgents,
    pickerSquads,
    skillOptions,
    assign,
    discussInChat,
    stopRun,
    retryRun,
    runQuickAction,
    postRichComment,
    refreshAll,
  };
}
