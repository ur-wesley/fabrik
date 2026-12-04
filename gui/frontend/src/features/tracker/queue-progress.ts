/**
 * Pure Build Queue progress, elapsed formatting, and log-to-stream helpers.
 */

import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';

export interface QueueProgressSummary {
  readonly total: number;
  readonly done: number;
  readonly failed: number;
  readonly cancelled: number;
  readonly running: number;
  readonly queued: number;
  readonly completed: number;
  readonly activeIndex: number;
  readonly pct: number;
}

export { formatTokenCount, shortModelLabel } from '../../lib/token-format';

export function resolveQueueJobTitle(
  job: Pick<CanvasQueueJob, 'id' | 'kind' | 'title' | 'issue_id' | 'thought_id' | 'repo_path'>,
  lookups?: {
    readonly issueTitle?: string;
    readonly thoughtTitle?: string;
  },
): string {
  const stored = (job.title ?? '').trim();
  if (stored !== '') {
    return stored;
  }
  const issTitle = (lookups?.issueTitle ?? '').trim();
  if (issTitle !== '') {
    return issTitle;
  }
  const thTitle = (lookups?.thoughtTitle ?? '').trim();
  if (thTitle !== '') {
    return thTitle;
  }
  const issueId = (job.issue_id ?? '').trim();
  if (issueId !== '') {
    return `${job.kind === 'verify' ? 'Verify' : 'Build'} · ${issueId}`;
  }
  const thoughtId = (job.thought_id ?? '').trim();
  if (thoughtId !== '') {
    return `${job.kind === 'verify' ? 'Verify' : 'Build'} · ${thoughtId}`;
  }
  const repoParts = job.repo_path.replace(/\\/gu, '/').split('/').filter(Boolean);
  const repoName = repoParts[repoParts.length - 1] ?? '';
  if (job.kind === 'verify') {
    return repoName !== '' ? `Verify gates · ${repoName}` : 'Verify test & build gates';
  }
  return repoName !== '' ? `Build ready work · ${repoName}` : 'Build ready work';
}

export function computeQueueProgress(jobs: readonly CanvasQueueJob[]): QueueProgressSummary {
  let done = 0;
  let failed = 0;
  let cancelled = 0;
  let running = 0;
  let queued = 0;
  let activeIndex = 0;

  jobs.forEach((job, idx) => {
    switch (job.status) {
      case 'done':
        done += 1;
        break;
      case 'failed':
        failed += 1;
        break;
      case 'cancelled':
        cancelled += 1;
        break;
      case 'running':
        running += 1;
        if (activeIndex === 0) {
          activeIndex = idx + 1;
        }
        break;
      default:
        queued += 1;
        break;
    }
  });

  const total = jobs.length;
  const completed = done + failed + cancelled;
  const pct = total === 0 ? 0 : Math.round((completed / total) * 100);

  return {
    total,
    done,
    failed,
    cancelled,
    running,
    queued,
    completed,
    activeIndex,
    pct,
  };
}

export function formatElapsedFromStart(
  startedAt: string | null | undefined,
  nowMs = Date.now(),
): string {
  if (startedAt === null || startedAt === undefined || startedAt.trim() === '') {
    return '';
  }
  const parsed = Date.parse(startedAt);
  if (Number.isNaN(parsed)) {
    return '';
  }
  const totalSec = Math.max(0, Math.floor((nowMs - parsed) / 1000));
  if (totalSec < 60) {
    return `${totalSec}s`;
  }
  const mins = Math.floor(totalSec / 60);
  const secs = totalSec % 60;
  return `${mins}m ${String(secs).padStart(2, '0')}s`;
}

const FAILURE_REASON_LINE = /^\s*(?:error|cancelled)\s*:\s*(.+)$/iu;

/**
 * Best-effort failure reason for a job: explicit `error_text` wins, otherwise
 * the most recent `error:` / `cancelled:` log line supplies the detail.
 */
export function resolveJobFailureReason(
  job: Pick<CanvasQueueJob, 'status' | 'error_text' | 'log_text'>,
): string {
  const direct = job.error_text.trim();
  if (direct !== '') {
    return direct;
  }
  const lines = job.log_text.split('\n');
  for (let index = lines.length - 1; index >= 0; index -= 1) {
    const match = FAILURE_REASON_LINE.exec(lines[index] ?? '');
    if (match !== null) {
      const detail = (match[1] ?? '').trim();
      if (detail !== '') {
        return detail;
      }
    }
  }
  return '';
}

export function logToStreamEvents(job: CanvasQueueJob): readonly AgentStreamEvent[] {
  const events: AgentStreamEvent[] = [];
  const lines = job.log_text.split('\n');
  lines.forEach((raw, index) => {
    const line = raw.trimEnd();
    if (line.trim() === '') {
      return;
    }
    const bracketTool = /^\[(tool_start|tool_end)\]\s+([^:]+?)(?::\s*(.*))?$/iu.exec(line);
    if (bracketTool !== null) {
      const kind = bracketTool[1]?.toLowerCase() === 'tool_end' ? 'tool_end' : 'tool_start';
      const label = (bracketTool[2] ?? 'tool').trim();
      const body = (bracketTool[3] ?? '').trim();
      events.push({
        id: `${job.id}-${kind}-${index}`,
        kind,
        label,
        tool: label,
        body,
        status: kind === 'tool_end' ? 'done' : 'running',
      });
      return;
    }
    const thinkMatch = /^\s*(?:thinking|reasoning)\s*:\s*(.*)$/iu.exec(line);
    if (thinkMatch !== null) {
      events.push({
        id: `${job.id}-think-${index}`,
        kind: 'thinking',
        label: 'reasoning',
        body: (thinkMatch[1] ?? line).trim(),
      });
      return;
    }
    const errMatch = /^\s*error\s*:\s*(.*)$/iu.exec(line);
    if (errMatch !== null) {
      events.push({
        id: `${job.id}-err-${index}`,
        kind: 'error',
        label: 'Error',
        body: (errMatch[1] ?? line).trim(),
      });
      return;
    }
    const legacyTool = /(read_file|edit_file|write_file|run_tests|run_command|search|grep)/iu.exec(
      line,
    );
    if (legacyTool !== null) {
      const tool = (legacyTool[1] ?? 'tool').toLowerCase();
      events.push({
        id: `${job.id}-tool-${index}`,
        kind: 'tool_start',
        label: tool,
        tool,
        body: line,
      });
      return;
    }
    events.push({ id: `${job.id}-text-${index}`, kind: 'text', body: line });
  });
  const errorText = job.error_text.trim();
  if (errorText !== '') {
    const lastError = events.findLast((event) => event.kind === 'error');
    if (lastError === undefined || lastError.body.trim() !== errorText) {
      events.push({ id: `${job.id}-error`, kind: 'error', label: 'Error', body: job.error_text });
    }
  }
  return events;
}
