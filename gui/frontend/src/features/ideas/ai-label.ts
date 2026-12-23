import { acpProviderLabel } from '../../types/canvas';
import type { IdeaAIStatusView } from '../../types/ideas';

/** "OpenCode · deepseek-v4", without the vendor prefix of the model id. */
export function aiSourceLabel(provider: string, model: string): string {
  const shortModel = model.slice(model.indexOf('/') + 1);
  return [provider === '' ? '' : acpProviderLabel(provider), shortModel]
    .filter((part) => part !== '')
    .join(' · ');
}

/** One short line for bars: who works right now, or why nobody does. */
export function aiStatusLabel(status: IdeaAIStatusView): string {
  if (!status.settings.ai_enabled) {
    return 'AI off';
  }
  if (!status.settings.notice_seen) {
    return 'AI waits for your OK';
  }
  if (status.unavailable_reason !== '') {
    return 'AI paused';
  }
  return aiSourceLabel(status.resolved_provider, status.resolved_model);
}

/** The full sentence behind `aiStatusLabel`. */
export function aiStatusSentence(status: IdeaAIStatusView): string {
  if (!status.settings.ai_enabled) {
    return 'Turned off. Nothing is sent.';
  }
  if (!status.settings.notice_seen) {
    return 'Nothing is sent before you agree.';
  }
  if (status.unavailable_reason !== '') {
    return status.unavailable_reason;
  }
  return 'Ready. Tags and connects ideas after you stop typing.';
}
