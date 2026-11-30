import { type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export type AgentWorkIndicatorSize = 'xs' | 'sm' | 'md' | 'lg';

export interface AgentWorkIndicatorProps {
  readonly size?: AgentWorkIndicatorSize;
  /** Accessible name; defaults to "Agent working". */
  readonly label?: string;
  /** Passthrough; may override color (e.g. `text-purple`) or size. */
  readonly class?: string;
}

const sizeClass: Readonly<Record<AgentWorkIndicatorSize, string>> = {
  xs: 'size-3',
  sm: 'size-4',
  md: 'size-5',
  lg: 'size-6',
};

/**
 * Animated "agent is working" mark: a pulsing accent core, an expanding ring,
 * and two satellites orbiting in purple + accent (the thinking/subagent tones).
 * The `agent-work-*` keyframes live in index.css and are disabled globally
 * under prefers-reduced-motion, where the core stays as a static dot.
 */
export function AgentWorkIndicator(props: AgentWorkIndicatorProps): JSX.Element {
  return (
    <span
      role="status"
      aria-label={props.label ?? 'Agent working'}
      class={cn('agent-work-indicator', sizeClass[props.size ?? 'sm'], props.class)}
    >
      <span aria-hidden="true" class="agent-work-ring" />
      <span aria-hidden="true" class="agent-work-orbit">
        <span class="agent-work-sat agent-work-sat-a" />
        <span class="agent-work-sat agent-work-sat-b" />
      </span>
      <span aria-hidden="true" class="agent-work-core" />
    </span>
  );
}
