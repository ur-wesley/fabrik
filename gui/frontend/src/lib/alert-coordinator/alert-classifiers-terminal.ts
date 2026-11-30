import type { TerminalSessionInfo } from '../../types/terminal';
import type { AlertDescriptor } from './alert-types';
import { formatDurationCompact } from './alert-format';

export function classifyTerminalTransitionAlert(
  prev: TerminalSessionInfo | undefined,
  next: TerminalSessionInfo,
  nowMs = Date.now(),
): AlertDescriptor | null {
  if (prev === undefined) {
    return null;
  }
  const finishedTask = prev.running_task && !next.running_task;
  const exitedSession = prev.status === 'running' && next.status === 'exited';
  if (!finishedTask && !exitedSession) {
    return null;
  }
  const cmdLabel =
    prev.active_command?.trim() || next.title.trim() || next.shell_label.trim() || 'Terminal';
  const duration = formatDurationCompact(prev.task_started_at, nowMs);
  const exitCode = next.exit_code;
  const failed = exitCode !== undefined && exitCode !== null && exitCode !== 0;

  if (failed) {
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'terminal',
      dedupeKey: '',
      id: `fabrik-term-err-${next.id}`,
      title: cmdLabel,
      subtitle: 'Terminal',
      body:
        duration !== ''
          ? `Exited with code ${exitCode} (${duration})`
          : `Exited with code ${exitCode}`,
      repoPath: next.repo_path,
      boardId: '',
      threadId: next.id,
      terminalSessionId: next.id,
      screen: 'tasks',
    };
  }

  return {
    alertKind: 'jobReady',
    inboxKind: 'taskDone',
    source: 'terminal',
    dedupeKey: '',
    id: `fabrik-term-done-${next.id}`,
    title: cmdLabel,
    subtitle: 'Terminal',
    body: duration !== '' ? `Command finished in ${duration}` : 'Command finished',
    repoPath: next.repo_path,
    boardId: '',
    threadId: next.id,
    terminalSessionId: next.id,
    screen: 'tasks',
  };
}
