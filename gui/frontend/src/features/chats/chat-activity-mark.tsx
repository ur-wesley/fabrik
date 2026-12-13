import { Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  AgentWorkIndicator,
  type AgentWorkIndicatorSize,
} from '../../components/ui/agent-work-indicator';
import { useNotificationCenter } from '../../stores/notification-center-store';
import type { ChatActivityState } from './chat-activity';
import { chatActivityFor, chatActivityLabel, type ChatActivityStatus } from './chat-activity';

export type ChatActivityMarkSize = 'sm' | 'md';

export interface ChatActivityMarkProps {
  readonly activity: ChatActivityState;
  readonly sessionId: string;
  readonly errorMessage?: string | null;
  /** `md` (default) matches sidebar row text height; `sm` keeps compact tab bars. */
  readonly size?: ChatActivityMarkSize;
  readonly class?: string;
}

type EffectiveMarkStatus = ChatActivityStatus | 'done';

interface MarkSizeStyle {
  /** Wrapper + tooltip trigger box. */
  readonly box: string;
  /** MDI state glyphs (input / failed / done). */
  readonly glyph: string;
  readonly indicator: AgentWorkIndicatorSize;
}

const sizeStyles: Readonly<Record<ChatActivityMarkSize, MarkSizeStyle>> = {
  // Sidebar rows: 20px box, so the 24-unit work mark reads as tall as
  // `text-body-strong` (13px / 1.45 ≈ 19px). Glyphs sit at 18px to stay balanced.
  md: { box: 'size-5', glyph: 'size-4.5', indicator: 'md' },
  // Compact tab bars: original 14px footprint.
  sm: { box: 'size-3.5', glyph: 'size-3.5', indicator: 'xs' },
};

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
  const sizeStyle = (): MarkSizeStyle => sizeStyles[props.size ?? 'md'];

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
      <FastTip
        label={label()}
        triggerClass={cn('flex shrink-0 items-center justify-center', sizeStyle().box)}
      >
        <span
          aria-label={label()}
          class={cn('flex shrink-0 items-center justify-center', sizeStyle().box, props.class)}
        >
          <Show when={status() === 'working'}>
            <AgentWorkIndicator size={sizeStyle().indicator} />
          </Show>
          <Show when={status() === 'input'}>
            <span
              class={cn('i-mdi-message-question-outline text-warning', sizeStyle().glyph)}
              aria-hidden="true"
            />
          </Show>
          <Show when={status() === 'failed'}>
            <span
              class={cn('i-mdi-alert-circle-outline text-danger', sizeStyle().glyph)}
              aria-hidden="true"
            />
          </Show>
          <Show when={status() === 'done'}>
            <span
              class={cn('i-mdi-check-circle-outline text-success', sizeStyle().glyph)}
              aria-hidden="true"
            />
          </Show>
        </span>
      </FastTip>
    </Show>
  );
}
