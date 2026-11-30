import { type JSX } from 'solid-js';
import {
  diffStatusTone,
  issueStatusTone,
  kindTone,
  priorityTone,
  runStatusTone,
  toneBadgeVariant,
  type Tone,
} from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { Badge } from './badge';

export type StatusBadgeKind = 'issue' | 'run' | 'priority' | 'kind' | 'diff';

export interface StatusBadgeProps {
  readonly kind: StatusBadgeKind;
  readonly value: string | number;
  /** Overrides the default text (value with underscores spaced, `P<n>` for priority). */
  readonly label?: string;
  readonly dot?: boolean;
  readonly class?: string;
}

function toneFor(kind: StatusBadgeKind, value: string | number): Tone {
  switch (kind) {
    case 'issue':
      return issueStatusTone(String(value));
    case 'run':
      return runStatusTone(String(value));
    case 'priority':
      return priorityTone(Number(value));
    case 'kind':
      return kindTone(String(value));
    default:
      return diffStatusTone(String(value));
  }
}

function defaultLabel(kind: StatusBadgeKind, value: string | number): string {
  if (kind === 'priority') {
    return `P${value}`;
  }
  if (kind === 'diff') {
    return String(value);
  }
  return String(value).replace(/_/g, ' ');
}

export function StatusBadge(props: StatusBadgeProps): JSX.Element {
  return (
    <Badge
      variant={toneBadgeVariant(toneFor(props.kind, props.value))}
      dot={props.dot}
      class={cn(props.kind === 'kind' && 'capitalize', props.class)}
    >
      {props.label ?? defaultLabel(props.kind, props.value)}
    </Badge>
  );
}
