import { createEffect, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { trackSignals } from '../../lib/utils';
import type { IssueDetail, UpdateIssueInput } from '../../types/issue';
import { formatIssueStatusLabel } from './issue-form-model';
import { canPostComment, canSubmitDep, type DepKind } from './detail-helpers';
import { createIssueDetailMachines, type IssueOpKind } from './detail-machines';
import type { IssueDetailModalProps } from './issue-detail-modal';

export function useIssueDetailController(props: IssueDetailModalProps) {
  const [appState] = useAppContext();
  const [commentText, setCommentText] = createSignal('');
  const [opsBy, setOpsBy] = createSignal('');
  const [closeReason, setCloseReason] = createSignal('');
  const [force, setForce] = createSignal(false);
  const [depTarget, setDepTarget] = createSignal('');
  const [depKind, setDepKind] = createSignal<DepKind>('blocks');
  const [copied, setCopied] = createSignal(false);
  const [editing, setEditing] = createSignal(false);
  const [draftTitle, setDraftTitle] = createSignal('');
  const [draftBody, setDraftBody] = createSignal('');
  const [draftAcceptance, setDraftAcceptance] = createSignal('');
  const [draftParent, setDraftParent] = createSignal('');
  const [subtaskTitle, setSubtaskTitle] = createSignal('');

  const { navMachine, opMachine } = createIssueDetailMachines();

  const localDetail = (): IssueDetail | null => navMachine.context().data;
  const navBusy = (): boolean =>
    navMachine.status() === 'loading' || navMachine.status() === 'revalidating';
  const navError = (): string | null => navMachine.context().error;
  const writeBusy = (): boolean => opMachine.status() === 'write';
  const writeError = (): string | null => opMachine.context().writeError;
  const postingComment = (): boolean => opMachine.status() === 'comment';
  const commentError = (): string | null => opMachine.context().commentError;
  const depBusy = (): boolean => opMachine.status() === 'dep';
  const depError = (): string | null => opMachine.context().depError;

  const displayed = (): IssueDetail | null => localDetail() ?? props.issue;

  createEffect(() => {
    trackSignals(props.issue?.id);
    setEditing(false);
    setSubtaskTitle('');
    navMachine.send({ type: 'RESET' });
    opMachine.send({ type: 'RESET_ERRORS' });
  });

  const refreshIssueById = async (id: string): Promise<void> => {
    const repo = appState.currentRepo;
    if (repo === null || repo === '') return;
    navMachine.send({ type: 'LOAD', input: { repo, id }, force: true });
    await navMachine.tryWaitFor((s) => s.status !== 'loading' && s.status !== 'revalidating');
  };

  const refreshLocal = async (): Promise<void> => {
    const current = localDetail();
    if (current === null) return;
    await refreshIssueById(current.id);
  };

  const navigateTo = async (id: string): Promise<void> => {
    const current = displayed();
    if (current !== null && current.id === id) return;
    if (props.onNavigate !== undefined) {
      await props.onNavigate(id);
      return;
    }
    const repo = appState.currentRepo;
    if (repo === null || repo === '') return;
    navMachine.send({ type: 'LOAD', input: { repo, id } });
    await navMachine.tryWaitFor((s) => s.status !== 'loading' && s.status !== 'revalidating');
  };

  const handleOpenChange = (open: boolean): void => {
    if (!open) {
      setEditing(false);
      navMachine.send({ type: 'RESET' });
      opMachine.send({ type: 'RESET_ERRORS' });
    }
    props.onOpenChange(open);
  };

  const handleCopyId = async (id: string): Promise<void> => {
    try {
      await navigator.clipboard.writeText(id);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  };

  const runOp = async (kind: IssueOpKind, run: () => Promise<void>): Promise<void> => {
    opMachine.send({ type: 'RUN', kind, task: run });
    await opMachine.tryWaitFor((s) => s.status === 'idle');
  };

  const handleClaim = async (): Promise<void> => {
    const detail = displayed();
    if (detail === null || writeBusy()) return;
    const by = opsBy() === '' ? undefined : opsBy();
    const isForced = force();
    const fn = props.onClaim;
    await runOp('write', async () => {
      await fn(detail.id, by, isForced);
      await refreshLocal();
    });
  };

  const handleUnclaim = async (): Promise<void> => {
    const detail = displayed();
    if (detail === null || writeBusy()) return;
    const by = opsBy() === '' ? undefined : opsBy();
    const isForced = force();
    const fn = props.onUnclaim;
    await runOp('write', async () => {
      await fn(detail.id, by, isForced);
      await refreshLocal();
    });
  };

  const handleClose = async (): Promise<void> => {
    const detail = displayed();
    if (detail === null || writeBusy()) return;
    const reason = closeReason().trim();
    if (reason === '') {
      opMachine.send({ type: 'SET_WRITE_ERROR', error: 'Close reason is required (--reason …).' });
      return;
    }
    const by = opsBy() === '' ? undefined : opsBy();
    const isForced = force();
    const fn = props.onCloseIssue;
    await runOp('write', async () => {
      await fn(detail.id, reason, by, isForced);
      await refreshLocal();
    });
  };

  const handleTransition = async (status: string): Promise<void> => {
    const detail = displayed();
    if (detail === null || writeBusy() || status === detail.status) return;
    const by = opsBy() === '' ? undefined : opsBy();
    const isForced = force();
    const repo = appState.currentRepo ?? '';
    const fn = props.onTransition;
    await runOp('write', async () => {
      if (fn !== undefined) {
        await fn(detail.id, status, { by, force: isForced });
      } else {
        const res = await api.transitionIssue(repo, detail.id, status, { by, force: isForced });
        if (res.isErr()) throw new Error(res.error.message);
        toast.success(`Moved ${detail.id} to ${formatIssueStatusLabel(status)}`);
      }
      await refreshIssueById(detail.id);
    });
  };

  const handleUpdate = async (input: UpdateIssueInput): Promise<void> => {
    const detail = displayed();
    if (detail === null || writeBusy()) return;
    const repo = appState.currentRepo ?? '';
    const fn = props.onUpdateIssue;
    await runOp('write', async () => {
      if (fn !== undefined) {
        await fn(detail.id, input);
      } else {
        const res = await api.updateIssue(repo, detail.id, input);
        if (res.isErr()) throw new Error(res.error.message);
        toast.success(`Updated ${detail.id}`);
      }
      await refreshIssueById(detail.id);
    });
  };

  const beginEdit = (detail: IssueDetail): void => {
    setDraftTitle(detail.title);
    setDraftBody(detail.description ?? detail.body ?? '');
    setDraftAcceptance(detail.acceptance_criteria ?? detail.acceptance ?? '');
    setDraftParent(detail.parent_id ?? detail.parent ?? '');
    setEditing(true);
  };

  const saveEdit = async (detail: IssueDetail): Promise<void> => {
    const trimmedTitle = draftTitle().trim();
    if (trimmedTitle === '') {
      opMachine.send({ type: 'SET_WRITE_ERROR', error: 'Title cannot be empty.' });
      return;
    }
    const nextParent = draftParent().trim();
    const prevParent = (detail.parent_id ?? detail.parent ?? '').trim();
    let parentPatch: Partial<UpdateIssueInput> = {};
    if (nextParent === '' && prevParent !== '') {
      parentPatch = { clear_parent: true };
    } else if (nextParent !== prevParent) {
      parentPatch = { parent_id: nextParent };
    }
    await handleUpdate({
      title: trimmedTitle,
      body: draftBody(),
      acceptance: draftAcceptance(),
      ...parentPatch,
    });
    if (writeError() === null) {
      setEditing(false);
    }
  };

  const handleAddSubtask = async (detail: IssueDetail): Promise<void> => {
    const title = subtaskTitle().trim();
    if (title === '' || writeBusy()) return;
    const repo = appState.currentRepo ?? '';
    const fn = props.onCreateSubtask;
    await runOp('write', async () => {
      if (fn !== undefined) {
        await fn(detail.id, title);
      } else {
        const res = await api.createIssue(repo, {
          title,
          body: '',
          acceptance: '',
          kind: 'task',
          priority: detail.priority,
          status: 'open',
          parent_id: detail.id,
        });
        if (res.isErr()) throw new Error(res.error.message);
        toast.success(`Subtask ${res.value.id} created`);
      }
      setSubtaskTitle('');
      await refreshIssueById(detail.id);
    });
  };

  const handlePostComment = async (): Promise<void> => {
    const detail = displayed();
    if (detail === null) return;
    const draft = commentText();
    if (!canPostComment(draft, postingComment())) return;
    const trimmed = draft.trim();
    const fn = props.onAddComment;
    await runOp('comment', async () => {
      await fn(detail.id, trimmed);
      setCommentText('');
      await refreshLocal();
    });
  };

  const handleAddDep = async (): Promise<void> => {
    const detail = displayed();
    if (detail === null) return;
    const target = depTarget();
    if (!canSubmitDep(target, depBusy())) return;
    const trimmedTarget = target.trim();
    const kind = depKind();
    const fn = props.onAddDep;
    await runOp('dep', async () => {
      await fn(detail.id, trimmedTarget, kind);
      setDepTarget('');
      await refreshLocal();
    });
  };

  return {
    displayed,
    navBusy,
    navError,
    writeBusy,
    writeError,
    postingComment,
    commentError,
    depBusy,
    depError,
    commentText,
    setCommentText,
    opsBy,
    setOpsBy,
    closeReason,
    setCloseReason,
    force,
    setForce,
    depTarget,
    setDepTarget,
    depKind,
    setDepKind,
    copied,
    editing,
    setEditing,
    draftTitle,
    setDraftTitle,
    draftBody,
    setDraftBody,
    draftAcceptance,
    setDraftAcceptance,
    draftParent,
    setDraftParent,
    subtaskTitle,
    setSubtaskTitle,
    navigateTo,
    refresh: refreshLocal,
    handleOpenChange,
    handleCopyId,
    handleClaim,
    handleUnclaim,
    handleClose,
    handleTransition,
    handleUpdate,
    beginEdit,
    saveEdit,
    handleAddSubtask,
    handlePostComment,
    handleAddDep,
  };
}
