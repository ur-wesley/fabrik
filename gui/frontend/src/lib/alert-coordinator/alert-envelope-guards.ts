import type {
  CanvasChatDoneEnvelope,
  CanvasChatErrorEnvelope,
  CanvasChatPatchEnvelope,
} from '../../types/canvas';
import type { WorkflowEventPayload } from '../../types/flow';
import type { TerminalStateEvent } from '../../types/terminal';
import type {
  CanvasQueueUpdatedPayload,
  FlowNotifyAlertPayload,
  FlowUpdatedAlertPayload,
  NotificationClickPayload,
  WindowFocusPayload,
} from './alert-types';

export function isObjectRecord(raw: unknown): raw is Record<string, unknown> {
  return typeof raw === 'object' && raw !== null;
}

export function isPatchEnvelope(raw: unknown): raw is CanvasChatPatchEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw && 'event' in raw;
}

export function isDoneEnvelope(raw: unknown): raw is CanvasChatDoneEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

export function isErrorEnvelope(raw: unknown): raw is CanvasChatErrorEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

export function isQueueUpdatedPayload(raw: unknown): raw is CanvasQueueUpdatedPayload {
  return isObjectRecord(raw) && 'job_id' in raw && 'status' in raw;
}

export function isFlowUpdatedPayload(raw: unknown): raw is FlowUpdatedAlertPayload {
  return isObjectRecord(raw) && typeof raw.id === 'string' && typeof raw.status === 'string';
}

export function isFlowStepPayload(raw: unknown): raw is WorkflowEventPayload {
  return (
    isObjectRecord(raw) &&
    typeof raw.run_id === 'string' &&
    typeof raw.node_id === 'string' &&
    typeof raw.status === 'string'
  );
}

export function isTerminalStatePayload(raw: unknown): raw is TerminalStateEvent {
  return (
    isObjectRecord(raw) &&
    isObjectRecord(raw.session) &&
    typeof raw.session.id === 'string' &&
    typeof raw.session.repo_path === 'string'
  );
}

export function isNotificationClickPayload(raw: unknown): raw is NotificationClickPayload {
  return isObjectRecord(raw);
}

export function isFlowNotifyPayload(raw: unknown): raw is FlowNotifyAlertPayload {
  return (
    isObjectRecord(raw) &&
    typeof raw.run_id === 'string' &&
    typeof raw.node_id === 'string' &&
    typeof raw.title === 'string' &&
    typeof raw.message === 'string'
  );
}

export function isWindowFocusPayload(raw: unknown): raw is WindowFocusPayload {
  return isObjectRecord(raw) && typeof raw.focused === 'boolean';
}
