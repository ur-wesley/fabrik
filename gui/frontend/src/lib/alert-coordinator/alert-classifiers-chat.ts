import type {
  CanvasChatDoneEnvelope,
  CanvasChatErrorEnvelope,
  CanvasChatPatchEnvelope,
} from '../../types/canvas';
import type { AlertDescriptor } from './alert-types';
import { firstReplyPreview, trimPreview } from './alert-format';

export function resolveChatPatchResolveKey(envelope: CanvasChatPatchEnvelope): string | null {
  const ev = envelope.event;
  const kind = (ev.kind ?? '').trim();
  if (kind !== 'question' && kind !== 'permission') {
    return null;
  }
  const status = (ev.status ?? '').trim().toLowerCase();
  if (status === '' || status === 'pending') {
    return null;
  }
  if (kind === 'question') {
    const key = ev.question?.id || ev.task_id || envelope.session_id;
    return `question:${key}`;
  }
  const key = ev.permission?.id || ev.task_id || envelope.session_id;
  return `permission:${key}`;
}

export function classifyChatPatchAlert(envelope: CanvasChatPatchEnvelope): AlertDescriptor | null {
  const ev = envelope.event;
  const sessionTitle = (envelope.title ?? '').trim();
  const repoPath = (envelope.repo_path ?? '').trim();
  const boardId = (envelope.board_id ?? '').trim();

  if (ev.kind === 'question' && ev.status === 'pending' && ev.question != null) {
    const q = ev.question;
    const key = q.id || ev.task_id || envelope.session_id;
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'chat',
      dedupeKey: `question:${key}`,
      id: `fabrik-question-${key}`,
      title: sessionTitle !== '' ? `Input required · ${sessionTitle}` : 'Input required',
      subtitle: 'Chat question',
      body: trimPreview(q.title || 'Assistant is waiting for your answer.'),
      repoPath,
      boardId,
      threadId: envelope.session_id,
      sessionId: envelope.session_id,
      screen: 'chats',
    };
  }
  if (ev.kind === 'permission' && ev.status === 'pending' && ev.permission != null) {
    const p = ev.permission;
    const key = p.id || ev.task_id || envelope.session_id;
    const detail = p.message || p.action || 'Action requires your permission.';
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'chat',
      dedupeKey: `permission:${key}`,
      id: `fabrik-permission-${key}`,
      title: sessionTitle !== '' ? `Approval required · ${sessionTitle}` : 'Approval required',
      subtitle: 'Permission prompt',
      body: trimPreview(detail),
      repoPath,
      boardId,
      threadId: envelope.session_id,
      sessionId: envelope.session_id,
      screen: 'chats',
    };
  }
  return null;
}

export function classifyChatDoneAlert(envelope: CanvasChatDoneEnvelope): AlertDescriptor {
  const preview = firstReplyPreview(envelope.replies);
  const sessionTitle = (envelope.title ?? '').trim();
  return {
    alertKind: 'chatReady',
    inboxKind: 'taskDone',
    source: 'chat',
    dedupeKey: '',
    id: `fabrik-chat-done-${envelope.session_id}`,
    title: sessionTitle !== '' ? `Reply ready · ${sessionTitle}` : 'Chat reply ready',
    subtitle: 'Chats',
    body: preview !== '' ? preview : 'Assistant response is ready.',
    repoPath: (envelope.repo_path ?? '').trim(),
    boardId: (envelope.board_id ?? '').trim(),
    threadId: envelope.session_id,
    sessionId: envelope.session_id,
    screen: 'chats',
  };
}

export function classifyChatErrorAlert(envelope: CanvasChatErrorEnvelope): AlertDescriptor {
  const detail = trimPreview(envelope.error || 'Chat stream failed.');
  const sessionTitle = (envelope.title ?? '').trim();
  return {
    alertKind: 'errorAlert',
    inboxKind: 'error',
    source: 'chat',
    dedupeKey: '',
    id: `fabrik-chat-error-${envelope.session_id}`,
    title: sessionTitle !== '' ? `Chat error · ${sessionTitle}` : 'Chat stream error',
    subtitle: 'Chats',
    body: detail,
    repoPath: (envelope.repo_path ?? '').trim(),
    boardId: (envelope.board_id ?? '').trim(),
    threadId: envelope.session_id,
    sessionId: envelope.session_id,
    screen: 'chats',
  };
}
