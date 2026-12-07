import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';

/** One scheduler job with an optional live phase overlay from queue-stream events. */
export interface BuildRunJob extends CanvasQueueJob {
  readonly phase?: string;
}

export function isDoneStatus(status: string): boolean {
  const clean = status.trim().toLowerCase();
  return clean === 'done' || clean === 'passed' || clean === 'succeeded';
}

export function isFailedStatus(status: string): boolean {
  const clean = status.trim().toLowerCase();
  return clean === 'failed' || clean === 'error';
}

export function isActiveStatus(status: string): boolean {
  const clean = status.trim().toLowerCase();
  return (
    clean === 'running' || clean === 'queued' || clean === 'pending' || clean === 'waiting_human'
  );
}

export function formatTokens(count: number): string {
  if (!Number.isFinite(count) || count <= 0) {
    return '0';
  }
  if (count < 1000) {
    return `${Math.round(count)}`;
  }
  return `${(count / 1000).toFixed(1)}k`;
}

export function formatDurationMs(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) {
    return '—';
  }
  const totalSeconds = Math.floor(ms / 1000);
  if (totalSeconds < 60) {
    return `${totalSeconds}s`;
  }
  const minutes = Math.floor(totalSeconds / 60);
  if (minutes < 60) {
    return `${minutes}m ${totalSeconds % 60}s`;
  }
  return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

export function jobDurationMs(job: CanvasQueueJob, now: number): number | null {
  const start = job.started_at == null ? '' : job.started_at.trim();
  if (start === '') {
    return null;
  }
  const startMs = Date.parse(start);
  if (Number.isNaN(startMs)) {
    return null;
  }
  const finish = job.finished_at == null ? '' : job.finished_at.trim();
  if (finish !== '') {
    const finishMs = Date.parse(finish);
    if (!Number.isNaN(finishMs)) {
      return Math.max(0, finishMs - startMs);
    }
  }
  return Math.max(0, now - startMs);
}

export function firstErrorLine(job: CanvasQueueJob): string {
  const line = (job.error_text ?? '').split('\n')[0] ?? '';
  return line.trim();
}

export function jobTokens(job: CanvasQueueJob): number {
  return (job.tokens_in ?? 0) + (job.tokens_out ?? 0);
}
