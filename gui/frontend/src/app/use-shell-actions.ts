import type { Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasSaveConfigRequest } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AppActions, AppState } from '../context/app-context';
import { api } from '../lib/api';
import type { createGraphStore } from '../stores/graph-store';
import type { QueueStore } from '../stores/queue-store';
import type { CreateIssueInput } from '../types/issue';
import { parseAssigneeType } from '../types/issue';
import type { Screen } from '../types/workspace';

export interface UseShellActionsOptions {
  readonly state: AppState;
  readonly actions: AppActions;
  readonly activeBoardId: Accessor<string | null>;
  readonly graphStore: ReturnType<typeof createGraphStore>;
  readonly queueStore: QueueStore;
  readonly setActiveProvider: (provider: string) => void;
  readonly refreshProviders: () => Promise<void>;
}

export function useShellActions(opts: UseShellActionsOptions) {
  const {
    state,
    actions,
    activeBoardId,
    graphStore,
    queueStore,
    setActiveProvider,
    refreshProviders,
  } = opts;

  const handleCreateIssue = async (input: CreateIssueInput): Promise<void> => {
    const repo = state.currentRepo;
    if (repo === null || repo === '') {
      toast.error('No repository selected');
      return;
    }
    const res = await api.createIssue(repo, input);
    if (res.isErr()) {
      toast.error(`Create failed: ${res.error.message}`);
      return;
    }
    toast.success(`Created issue ${res.value.id}`);
    if (input.assignee_type !== undefined && input.assignee_type !== '') {
      const assigneeType = parseAssigneeType(input.assignee_type);
      const assignRes = await api.assignIssue(repo, res.value.id, {
        type: assigneeType === '' ? 'agent' : assigneeType,
        id: input.assignee_id ?? '',
        label: input.assignee_id ?? input.assignee_type,
      });
      if (assignRes.isErr()) {
        toast.error(`Assign failed: ${assignRes.error.message}`);
      }
    }
  };

  const handleSelectNode = (id: string): void => {
    const bid = activeBoardId() ?? state.canvas.boardId ?? null;
    actions.navigateCanvas({ sub: 'viewport', boardId: bid, thoughtId: id });
    actions.setScreen('graph');
    graphStore.actions.selectNode(id);
  };

  const handleSelectIssue = (id: string): void => {
    void actions.openEntity({ kind: 'issue', id });
  };

  const handleSpinDiscuss = (query: string): void => {
    const bid = activeBoardId();
    if (bid === null || bid === '') {
      toast.error('No canvas board');
      return;
    }
    const title = query.length > 60 ? `${query.slice(0, 60)}…` : query;
    void (async () => {
      const res = await api.canvasCreateThought(bid, {
        BranchID: '',
        Kind: 'discuss',
        Title: title,
        Body: query,
        FileRefsJSON: '[]',
        MetaJSON: '{}',
      });
      if (res.isErr()) {
        toast.error(res.error.message);
        return;
      }
      actions.navigateCanvas({ sub: 'viewport', boardId: bid, thoughtId: res.value.id });
      actions.setScreen('graph');
      toast.success('Discussion started');
    })();
  };

  const handleToggleQueue = (): void => {
    const bid = activeBoardId() ?? queueStore.state.boardId();
    if (bid === null || bid === '') {
      toast.error('No canvas board');
      return;
    }
    if (queueStore.state.paused()) {
      void queueStore.actions.resumeBoard(bid).then((ok) => {
        if (ok) {
          toast.success('Queue resumed');
          void queueStore.actions.refresh(bid);
        } else {
          toast.error('Resume failed');
        }
      });
      return;
    }
    void queueStore.actions.pauseBoard(bid, false).then((ok) => {
      if (ok) {
        toast.success('Queue paused (active workers finish cleanly)');
        void queueStore.actions.refresh(bid);
      } else {
        toast.error('Pause failed');
      }
    });
  };

  const handleSwitchProvider = (provider: string): void => {
    void (async () => {
      const config = await api.canvasGetConfig();
      if (config.isErr()) {
        toast.error(`Provider switch failed: ${config.error.message}`);
        return;
      }
      const current = config.value;
      const req: CanvasSaveConfigRequest = {
        config: {
          acp: { ...current.acp, default_provider: provider },
          build: current.build,
          decision: current.decision,
          classifier: current.classifier,
          rubric: current.rubric,
          compression: current.compression,
          rtk: current.rtk,
        },
        api_key_updates: {},
        clear_api_keys: {},
      };
      const saved = await api.canvasSaveConfig(req);
      if (saved.isErr()) {
        toast.error(`Provider switch failed: ${saved.error.message}`);
        return;
      }
      const next = saved.value.acp?.default_provider ?? provider;
      setActiveProvider(next);
      await refreshProviders();
      toast.success(`Default provider: ${next}`);
    })();
  };

  const handleNavigate = (screen: Screen): void => {
    actions.setScreen(screen);
  };

  const handleCancelJob = (): void => {
    const job = queueStore.state.activeJob();
    if (job === null) {
      return;
    }
    void queueStore.actions.cancel(job.id).then((ok) => {
      if (ok) {
        toast.success('Job cancelled');
      }
    });
  };

  return {
    handleCreateIssue,
    handleSelectNode,
    handleSelectIssue,
    handleSpinDiscuss,
    handleToggleQueue,
    handleSwitchProvider,
    handleNavigate,
    handleCancelJob,
  };
}
