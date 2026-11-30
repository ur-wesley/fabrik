import { Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../../components/ui/action-tooltip';
import { AgentWorkIndicator } from '../../components/ui/agent-work-indicator';
import { useNotificationCenter } from '../../stores/notification-center-store';
import type { ChatActivityState } from './chat-activity';
import { chatActivityFor, chatActivityLabel, type ChatActivityStatus } from './chat-activity';

export interface ChatActivityMarkProps {
  readonly activity: ChatActivityState;
  readonly sessionId: string;
  readonly errorMessage?: string | null;
  readonly class?: string;
}

type EffectiveMarkStatus = ChatActivityStatus | 'done';

function failedTooltip(
  status: EffectiveMarkStatus,
  errorMessage: string | null | undefined,
): string {
  if (status === 'done') {
    return 'Reply ready';
  }
  if (status !== 'failed') {
    return chatActivityLabel(status);
  }
  const msg = (errorMessage ?? '').trim();
  return msg !== '' ? msg : 'Failed';
}

export function ChatActivityMark(props: ChatActivityMarkProps): JSX.Element {
  const notificationCenter = useNotificationCenter();
  const liveStatus = (): ChatActivityStatus => chatActivityFor(props.activity, props.sessionId);
  const unreadAttention = () => notificationCenter.sessionAttention(props.sessionId);

  const status = (): EffectiveMarkStatus => {
    const live = liveStatus();
    if (live !== 'idle') {
      return live;
    }
    const attn = unreadAttention();
    if (attn === 'inputRequired') {
      return 'input';
    }
    if (attn === 'error') {
      return 'failed';
    }
    if (attn === 'taskDone') {
      return 'done';
    }
    return 'idle';
  };

  const label = (): string =>
    failedTooltip(status(), props.errorMessage ?? props.activity.sessions[props.sessionId]?.error);

  return (
    <Show when={status() !== 'idle'}>
      <FastTip label={label()} triggerClass="flex size-3.5 shrink-0 items-center justify-center">
        <span
          aria-label={label()}
          class={cn('flex size-3.5 shrink-0 items-center justify-center', props.class)}
        >
          <Show when={status() === 'working'}>
            <AgentWorkIndicator size="xs" />
          </Show>
          <Show when={status() === 'input'}>
            <span class="i-mdi-message-question-outline size-3.5 text-warning" aria-hidden="true" />
          </Show>
          <Show when={status() === 'failed'}>
            <span class="i-mdi-alert-circle-outline size-3.5 text-danger" aria-hidden="true" />
          </Show>
          <Show when={status() === 'done'}>
            <span class="i-mdi-check-circle-outline size-3.5 text-success" aria-hidden="true" />
          </Show>
        </span>
      </FastTip>
    </Show>
  );
}
