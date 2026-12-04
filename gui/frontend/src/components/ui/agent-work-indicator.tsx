import { Match, Switch, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { ConveyorMark, GearsMark, PressMark } from './agent-work-marks';

export type AgentWorkIndicatorSize = 'xs' | 'sm' | 'md' | 'lg';

export type AgentWorkVariant = 'conveyor' | 'gears' | 'press';

export const AGENT_WORK_VARIANTS: readonly AgentWorkVariant[] = ['conveyor', 'gears', 'press'];

/**
 * Uniform pick over AGENT_WORK_VARIANTS. `random` returns [0, 1); a value of
 * exactly 1 is clamped to the last variant instead of indexing out of range.
 */
export function pickAgentWorkVariant(random: () => number = Math.random): AgentWorkVariant {
  const last = AGENT_WORK_VARIANTS.length - 1;
  const index = Math.min(Math.floor(random() * AGENT_WORK_VARIANTS.length), last);
  return AGENT_WORK_VARIANTS[index] ?? 'press';
}

export interface AgentWorkIndicatorProps {
  readonly size?: AgentWorkIndicatorSize;
  /** Accessible name; defaults to "Agent working". */
  readonly label?: string;
  /** Pin one mark; omitted = random per mount. */
  readonly variant?: AgentWorkVariant;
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
 * "Agent is working" mark. Picks one of three factory marks per mount (a
 * conveyor belt moving parts, meshing gears, or a press stamping a part) unless
 * `variant` pins one. Each mark is a 24-unit SVG scaled by the `size-*` class
 * and colored with theme tokens (accent, purple, warning amber). Animations
 * live in index.css; under prefers-reduced-motion they stop on static frames.
 */
export function AgentWorkIndicator(props: AgentWorkIndicatorProps): JSX.Element {
  const randomVariant = pickAgentWorkVariant();
  const variant = (): AgentWorkVariant => props.variant ?? randomVariant;

  return (
    <span
      role="status"
      aria-label={props.label ?? 'Agent working'}
      data-variant={variant()}
      class={cn('agent-work-indicator', sizeClass[props.size ?? 'sm'], props.class)}
    >
      <Switch>
        <Match when={variant() === 'conveyor'}>
          <ConveyorMark />
        </Match>
        <Match when={variant() === 'gears'}>
          <GearsMark />
        </Match>
        <Match when={variant() === 'press'}>
          <PressMark />
        </Match>
      </Switch>
    </span>
  );
}
