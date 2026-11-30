/**
 * Backend mapping between SQLite/Wails notifications and store items.
 */

import type { CanvasNotification, CanvasNotificationInput } from '../../lib/api';
import type { NotificationItem, RecordNotificationInput } from './notification-types';
import { normalizeKind, normalizeSource, normalizeTargetScreen } from './notification-types';

export function parseTimestampMs(iso: string): number {
  const parsed = Date.parse(iso);
  return Number.isFinite(parsed) ? parsed : Date.now();
}

export function fromCanvasNotification(raw: CanvasNotification): NotificationItem {
  return {
    id: raw.id,
    dedupeKey: raw.dedupe_key,
    kind: normalizeKind(raw.kind),
    source: normalizeSource(raw.source),
    title: raw.title,
    subtitle: raw.subtitle,
    body: raw.body,
    repoPath: raw.repo_path,
    boardId: raw.board_id,
    screen: normalizeTargetScreen(raw.screen),
    sessionId: raw.session_id,
    jobId: raw.job_id,
    runId: raw.run_id,
    flowSlug: raw.flow_slug,
    thoughtId: raw.thought_id,
    issueId: raw.issue_id,
    terminalSessionId: raw.terminal_session_id,
    read: raw.read_at !== '',
    resolved: raw.resolved_at !== '',
    createdAt: raw.created_at,
    createdAtMs: parseTimestampMs(raw.created_at),
  };
}

export function toBackendInput(input: RecordNotificationInput): CanvasNotificationInput {
  return {
    dedupe_key: (input.dedupeKey ?? '').trim(),
    kind: input.kind,
    source: input.source,
    title: input.title.trim(),
    subtitle: (input.subtitle ?? '').trim(),
    body: (input.body ?? '').trim(),
    repo_path: (input.repoPath ?? '').trim(),
    board_id: (input.boardId ?? '').trim(),
    screen: input.screen,
    session_id: (input.sessionId ?? '').trim(),
    job_id: (input.jobId ?? '').trim(),
    run_id: (input.runId ?? '').trim(),
    flow_slug: (input.flowSlug ?? '').trim(),
    thought_id: (input.thoughtId ?? '').trim(),
    issue_id: (input.issueId ?? '').trim(),
    terminal_session_id: (input.terminalSessionId ?? '').trim(),
    mark_read: input.markRead === true,
  };
}
