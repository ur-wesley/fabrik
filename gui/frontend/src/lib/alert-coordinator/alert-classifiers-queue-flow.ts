import type { WorkflowEventPayload } from '../../types/flow';
import type {
  AlertDescriptor,
  CanvasQueueUpdatedPayload,
  FlowNotifyAlertPayload,
  FlowUpdatedAlertPayload,
} from './alert-types';
import { trimPreview } from './alert-format';

export function classifyQueueUpdateAlert(ev: CanvasQueueUpdatedPayload): AlertDescriptor | null {
  const status = ev.status.trim().toLowerCase();
  const eventName = ev.event.trim().toLowerCase();
  const jobTitle = (ev.title ?? '').trim();
  const repoPath = (ev.repo_path ?? '').trim();

  if (status === 'done' || eventName === 'done') {
    const key = `queue:${ev.job_id}:done`;
    return {
      alertKind: 'jobReady',
      inboxKind: 'taskDone',
      source: 'queue',
      dedupeKey: key,
      id: `fabrik-job-done-${ev.job_id}`,
      title: jobTitle !== '' ? `Done · ${jobTitle}` : 'Queue job finished',
      subtitle: 'Tracker',
      body: trimPreview(ev.message || `Job ${ev.job_id} completed.`),
      repoPath,
      boardId: ev.board_id,
      threadId: ev.board_id,
      jobId: ev.job_id,
      screen: 'tracker',
    };
  }
  if (status === 'failed' || eventName === 'failed') {
    const key = `queue:${ev.job_id}:failed`;
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'queue',
      dedupeKey: key,
      id: `fabrik-job-failed-${ev.job_id}`,
      title: jobTitle !== '' ? `Failed · ${jobTitle}` : 'Queue job failed',
      subtitle: 'Tracker',
      body: trimPreview(ev.message || `Job ${ev.job_id} failed.`),
      repoPath,
      boardId: ev.board_id,
      threadId: ev.board_id,
      jobId: ev.job_id,
      screen: 'tracker',
    };
  }
  return null;
}

export function classifyFlowUpdatedAlert(raw: FlowUpdatedAlertPayload): AlertDescriptor | null {
  const status = raw.status.trim().toLowerCase();
  const runId = raw.id.trim();
  if (runId === '') {
    return null;
  }
  const flowTitle = (raw.title ?? raw.slug ?? '').trim();
  const repoPath = (raw.repo_path ?? '').trim();
  const boardId = (raw.board_id ?? '').trim();
  const flowSlug = (raw.slug ?? '').trim();

  if (status === 'waiting_human') {
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'flow',
      dedupeKey: `flow:${runId}:waiting_human`,
      id: `fabrik-flow-wait-${runId}`,
      title: flowTitle !== '' ? `Flow needs input · ${flowTitle}` : 'Flow awaiting input',
      subtitle: 'Flows',
      body: raw.node_id ? `Paused at step ${raw.node_id}` : 'Workflow run paused for approval.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  if (status === 'passed') {
    return {
      alertKind: 'jobReady',
      inboxKind: 'taskDone',
      source: 'flow',
      dedupeKey: `flow:${runId}:passed`,
      id: `fabrik-flow-passed-${runId}`,
      title: flowTitle !== '' ? `Flow finished · ${flowTitle}` : 'Flow run completed',
      subtitle: 'Flows',
      body: 'Workflow run passed.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  if (status === 'failed') {
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'flow',
      dedupeKey: `flow:${runId}:failed`,
      id: `fabrik-flow-failed-${runId}`,
      title: flowTitle !== '' ? `Flow failed · ${flowTitle}` : 'Flow run failed',
      subtitle: 'Flows',
      body: 'Workflow run failed.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  return null;
}

export function classifyFlowStepAlert(
  ev: WorkflowEventPayload,
  fallbackRepoPath = '',
): AlertDescriptor | null {
  if (ev.status !== 'waiting_human' || ev.run_id.trim() === '') {
    return null;
  }
  const stepTitle = (ev.title ?? '').trim();
  const repoPath = (ev.repo_path ?? '').trim() || fallbackRepoPath.trim();
  return {
    alertKind: 'inputRequired',
    inboxKind: 'inputRequired',
    source: 'flow',
    dedupeKey: `flow:${ev.run_id}:waiting_human`,
    id: `fabrik-flow-wait-${ev.run_id}`,
    title: stepTitle !== '' ? `Flow needs input · ${stepTitle}` : 'Flow awaiting input',
    subtitle: 'Flows',
    body: trimPreview(ev.message || `Step ${ev.node_id} paused for approval.`),
    repoPath,
    boardId: '',
    threadId: ev.run_id,
    runId: ev.run_id,
    screen: 'flows',
  };
}

export function classifyFlowNotifyAlert(
  ev: FlowNotifyAlertPayload,
  fallbackRepoPath = '',
): AlertDescriptor | null {
  const runId = ev.run_id.trim();
  const nodeId = ev.node_id.trim();
  if (runId === '' && ev.title.trim() === '' && ev.message.trim() === '') {
    return null;
  }
  const isError = (ev.level ?? '').trim().toLowerCase() === 'error';
  const title = ev.title.trim() || (isError ? 'Flow alert' : 'Flow notification');
  const body = trimPreview(ev.message || 'Workflow step sent a notification.');
  const repoPath = (ev.repo_path ?? '').trim() || fallbackRepoPath.trim();
  const dedupeKey = runId !== '' ? `flow-notify:${runId}:${nodeId}` : '';

  return {
    alertKind: isError ? 'errorAlert' : 'jobReady',
    inboxKind: isError ? 'error' : 'taskDone',
    source: 'flow',
    dedupeKey,
    id: runId !== '' ? `fabrik-flow-notify-${runId}-${nodeId}` : `fabrik-flow-notify-${Date.now()}`,
    title,
    subtitle: 'Flows',
    body,
    repoPath,
    boardId: '',
    threadId: runId,
    runId,
    screen: 'flows',
  };
}
