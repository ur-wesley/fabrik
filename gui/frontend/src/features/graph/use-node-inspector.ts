import { createEffect, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasOutcome } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { RollupTranscriptEntry } from '../../components/graph/rollup-preview-modal';
import { api } from '../../lib/api';
import { trackSignals } from '../../lib/utils';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import type {
  CanvasACPSession,
  CanvasDecision,
  CanvasEdge,
  CanvasThought,
} from '../../types/canvas';
import { normalizeCardType } from '../../types/canvas';
import {
  createInspectorDecisionMachine,
  createInspectorIssueMachine,
  createInspectorOutcomesMachine,
  createRollupTranscriptMachine,
} from './inspector-data-machine';

export function emitGraphChanged(): void {
  window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
}

export interface UseNodeInspectorOptions {
  readonly thought: () => CanvasThought;
  readonly boardId: () => string;
  readonly repoPath: () => string;
  readonly sessionId: () => string | null | undefined;
  readonly sessions: () => readonly CanvasACPSession[] | undefined;
  readonly targetThoughtId: () => string | null | undefined;
  readonly edges: () => readonly CanvasEdge[] | undefined;
  readonly thoughtsById: () => ReadonlyMap<string, CanvasThought> | undefined;
  readonly splitOpenProp: () => boolean | undefined;
  readonly onSplitOpenChange: () => ((open: boolean) => void) | undefined;
  readonly onUpdateThought: () =>
    | ((id: string, title: string, body: string) => void | Promise<void>)
    | undefined;
  readonly onDelete: () => ((thoughtId: string) => void) | undefined;
}

export function useNodeInspector(opts: UseNodeInspectorOptions) {
  const [outcome, setOutcome] = createSignal('');
  const [nodeOutcomes, setNodeOutcomes] = createSignal<readonly CanvasOutcome[]>([]);
  const [decision, setDecision] = createSignal<CanvasDecision | null>(null);
  const [rollupOpen, setRollupOpen] = createSignal(false);
  const [rollupTranscript, setRollupTranscript] = createSignal<readonly RollupTranscriptEntry[]>(
    [],
  );
  const [saveMemory, setSaveMemory] = createSignal(true);
  const [closeIssuesOnArchive, setCloseIssuesOnArchive] = createSignal(true);
  const [archiveChatsOnArchive, setArchiveChatsOnArchive] = createSignal(true);
  const [rolling, setRolling] = createSignal(false);
  const [issueTitle, setIssueTitle] = createSignal('');
  const [issueStatus, setIssueStatus] = createSignal('');
  const [issueAcceptance, setIssueAcceptance] = createSignal('');
  const [editing, setEditing] = createSignal(false);
  const [internalSplitOpen, setInternalSplitOpen] = createSignal(false);

  const deleteGate = createConfirmGatePreset<'node'>({
    id: 'inspector-delete-node',
    timeoutMs: 3000,
    onConfirm: () => {
      opts.onDelete()?.(opts.thought().id);
    },
  });
  const confirming = (): boolean => deleteGate.isArmed('node');

  const isSplitOpen = (): boolean => opts.splitOpenProp() ?? internalSplitOpen();
  const setSplitOpen = (open: boolean): void => {
    const handler = opts.onSplitOpenChange();
    if (handler !== undefined) {
      handler(open);
      return;
    }
    setInternalSplitOpen(open);
  };

  const kind = (): string => normalizeCardType(opts.thought().kind);
  const linkedSessions = (): readonly CanvasACPSession[] => {
    const id = opts.thought().id;
    return (opts.sessions() ?? []).filter((sess) => sess.scope_json.includes(id));
  };
  const incomingEdges = (): readonly CanvasEdge[] =>
    (opts.edges() ?? []).filter((edge) => edge.to_id === opts.thought().id);
  const outgoingEdges = (): readonly CanvasEdge[] =>
    (opts.edges() ?? []).filter((edge) => edge.from_id === opts.thought().id);

  const edgePeerTitle = (id: string): string => {
    const peer = opts.thoughtsById()?.get(id);
    return peer === undefined || peer.title.trim() === '' ? id : peer.title;
  };

  const startEdit = (): void => {
    setEditing(true);
  };
  const saveEdit = (title: string, body: string): void => {
    void opts.onUpdateThought()?.(opts.thought().id, title, body);
    setEditing(false);
  };
  const requestDelete = (): void => {
    deleteGate.trigger('node');
  };

  const removeDecision = (): void => {
    const current = opts.thought();
    void (async () => {
      const res = await api.canvasDeleteDecision(current.id);
      if (!res.isOk()) {
        toast.error(`Delete decision failed: ${res.error.message}`);
        return;
      }
      setDecision(null);
      emitGraphChanged();
      toast.success('Decision deleted');
    })();
  };

  const removeOutcome = (id: string): void => {
    void (async () => {
      const res = await api.canvasDeleteOutcome(id);
      if (!res.isOk()) {
        toast.error(`Remove outcome failed: ${res.error.message}`);
        return;
      }
      setNodeOutcomes((prev) => prev.filter((item) => item.id !== id));
      emitGraphChanged();
      toast.success('Outcome removed');
    })();
  };

  const transcriptMachine = createRollupTranscriptMachine();
  const issueMachine = createInspectorIssueMachine();
  const outcomesMachine = createInspectorOutcomesMachine();
  const decisionMachine = createInspectorDecisionMachine();

  createEffect(() => {
    trackSignals(opts.thought().id);
    setEditing(false);
    deleteGate.disarm();
    setOutcome('');
  });

  createEffect(() => {
    const session = opts.sessionId() ?? linkedSessions()[0]?.id ?? null;
    if (session === null || session === '' || !rollupOpen()) {
      transcriptMachine.send({ type: 'RESET' });
      return;
    }
    transcriptMachine.send({ type: 'LOAD', input: session });
  });

  createEffect(() => {
    setRollupTranscript(transcriptMachine.context().data ?? []);
  });

  createEffect(() => {
    const current = opts.thought();
    const issueId = current.issue_id ?? null;
    const repoPath = opts.repoPath();
    if (repoPath === '' || issueId === null || issueId === '') {
      issueMachine.send({ type: 'RESET' });
      return;
    }
    issueMachine.send({ type: 'LOAD', input: { repoPath, issueId } });
  });

  createEffect(() => {
    const detail = issueMachine.context().data;
    if (detail === null) {
      setIssueTitle('');
      setIssueStatus('');
      setIssueAcceptance('');
      return;
    }
    setIssueTitle(detail.title);
    setIssueStatus(detail.status);
    setIssueAcceptance(detail.acceptance_criteria ?? detail.acceptance ?? detail.body ?? '');
  });

  createEffect(() => {
    trackSignals(opts.thought().id);
    const boardId = opts.boardId();
    if (boardId === '') {
      outcomesMachine.send({ type: 'RESET' });
      return;
    }
    outcomesMachine.send({ type: 'LOAD', input: boardId });
  });

  createEffect(() => {
    const currentId = opts.thought().id;
    const allOutcomes = outcomesMachine.context().data ?? [];
    const matching = allOutcomes.filter((item) => item.thought_id === currentId);
    const found = matching[0];
    if (found !== undefined) {
      setOutcome(found.summary);
    }
    setNodeOutcomes(matching);
  });

  createEffect(() => {
    const current = opts.thought();
    if (current.id === '') {
      decisionMachine.send({ type: 'RESET' });
      return;
    }
    decisionMachine.send({ type: 'LOAD', input: current.id });
  });

  createEffect(() => {
    if (decisionMachine.status() === 'ready') {
      setDecision(decisionMachine.context().data ?? null);
    } else if (decisionMachine.status() === 'error' || decisionMachine.status() === 'idle') {
      setDecision(null);
    }
  });

  const doRollup = async (): Promise<void> => {
    const current = opts.thought();
    if (outcome().trim() === '') {
      return;
    }
    const explicit = opts.targetThoughtId() ?? null;
    let targetId: string | null =
      explicit !== null && explicit !== '' && explicit !== current.id ? explicit : null;
    const boardId = opts.boardId();
    if (targetId === null && boardId !== '') {
      const [edgesRes, thoughtsRes] = await Promise.all([
        api.canvasListEdges(boardId),
        api.canvasListThoughts(boardId),
      ]);
      const fetchedEdges = edgesRes.isOk() ? edgesRes.value : [];
      const fetchedThoughts = thoughtsRes.isOk() ? thoughtsRes.value : [];
      const viaIncoming = fetchedEdges.find(
        (e) => e.to_id === current.id && e.from_id !== current.id,
      );
      const viaOutgoing = fetchedEdges.find(
        (e) => e.from_id === current.id && e.to_id !== current.id,
      );
      const viaThought = fetchedThoughts.find((t) => t.id !== current.id);
      if (viaIncoming !== undefined) {
        targetId = viaIncoming.from_id;
      } else if (viaOutgoing !== undefined) {
        targetId = viaOutgoing.to_id;
      } else if (viaThought !== undefined) {
        targetId = viaThought.id;
      }
    }
    if (targetId === null) {
      toast.error('Roll-up needs a parent thought as target');
      return;
    }
    setRolling(true);
    const res = await api.canvasSchedulerRollup({
      boardID: boardId,
      discussThoughtID: current.id,
      targetThoughtID: targetId,
      summary: outcome().trim(),
      sessionID: opts.sessionId() ?? linkedSessions()[0]?.id ?? '',
      persistMemory: saveMemory(),
      memoryTitle: current.title,
    });
    setRolling(false);
    if (res.isOk()) {
      setRollupOpen(false);
      emitGraphChanged();
      toast('Outcome rolled up');
    } else {
      toast.error(`Roll-up failed: ${res.error.message}`);
    }
  };

  return {
    outcome,
    setOutcome,
    nodeOutcomes,
    decision,
    setDecision,
    rollupOpen,
    setRollupOpen,
    rollupTranscript,
    saveMemory,
    setSaveMemory,
    closeIssuesOnArchive,
    setCloseIssuesOnArchive,
    archiveChatsOnArchive,
    setArchiveChatsOnArchive,
    rolling,
    issueTitle,
    issueStatus,
    issueAcceptance,
    editing,
    setEditing,
    confirming,
    isSplitOpen,
    setSplitOpen,
    kind,
    linkedSessions,
    incomingEdges,
    outgoingEdges,
    edgePeerTitle,
    startEdit,
    saveEdit,
    requestDelete,
    removeDecision,
    removeOutcome,
    doRollup,
  };
}
