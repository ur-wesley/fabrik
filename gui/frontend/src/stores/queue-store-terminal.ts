/**
 * Pure terminal-status helpers for the Tracker queue store: classify a queue
 * update as terminal and apply the immediate job patch it carries.
 */

import type { CanvasQueueJob } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { QueueUpdatedPayload } from './queue-live-events';

export type TerminalQueueStatus = 'done' | 'failed' | 'cancelled';

export function terminalStatusOf(data: QueueUpdatedPayload): TerminalQueueStatus | null {
  for (const raw of [data.status, data.event]) {
    const value = (raw ?? '').trim().toLowerCase();
    if (value === 'done' || value === 'failed' || value === 'cancelled') {
      return value;
    }
  }
  return null;
}

export function applyTerminalJobPatch(
  job: CanvasQueueJob,
  status: TerminalQueueStatus,
  data: QueueUpdatedPayload,
): CanvasQueueJob {
  const patch: Partial<CanvasQueueJob> = {};
  if (job.status !== status) {
    patch.status = status;
  }
  if (status !== 'done') {
    const message = (data.message ?? '').trim();
    if (message !== '' && job.error_text.trim() === '') {
      patch.error_text = data.message ?? '';
    }
    const blockedBy = (data.blocked_by_job_id ?? '').trim();
    if (blockedBy !== '' && (job.blocked_by_job_id ?? '').trim() === '') {
      patch.blocked_by_job_id = blockedBy;
    }
  }
  return Object.keys(patch).length === 0 ? job : { ...job, ...patch };
}

export function pruneLiveForRunning<T>(
  prev: Readonly<Record<string, T>>,
  running: ReadonlySet<string>,
): Readonly<Record<string, T>> {
  const next = Object.fromEntries(Object.entries(prev).filter(([jobId]) => running.has(jobId)));
  return Object.keys(next).length === Object.keys(prev).length ? prev : next;
}
