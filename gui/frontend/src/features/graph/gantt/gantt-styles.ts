import { cn } from '../../../lib/utils';
import type { FeatureGanttBar } from '../../../types/canvas';
import type { LaneStatusTone } from './gantt-model';

export function laneKindDot(kind: string): string {
  switch (kind) {
    case 'root':
    case 'feature':
    case 'spec':
      return 'bg-success';
    case 'running':
      return 'bg-accent animate-pulse';
    case 'failed':
      return 'bg-danger';
    case 'queued':
      return 'bg-warning';
    case 'milestone':
      return 'bg-purple';
    default:
      return 'bg-muted';
  }
}

export function laneToneDot(tone: LaneStatusTone, kind: string): string {
  switch (tone) {
    case 'done':
      return 'bg-success';
    case 'running':
      return 'bg-accent animate-pulse';
    case 'failed':
      return 'bg-danger';
    case 'queued':
      return 'bg-warning';
    case 'milestone':
      return 'bg-purple';
    case 'planned':
      return 'bg-muted';
    default:
      return laneKindDot(kind);
  }
}

export function laneToneTextClass(tone: LaneStatusTone): string {
  switch (tone) {
    case 'done':
      return 'text-success';
    case 'running':
      return 'text-accent-text';
    case 'failed':
      return 'text-danger';
    case 'queued':
      return 'text-warning';
    case 'milestone':
      return 'text-purple';
    default:
      return 'text-muted';
  }
}

export function barStatusIcon(status: string): string | null {
  switch (status) {
    case 'done':
      return 'i-mdi-check';
    case 'failed':
    case 'cancelled':
    case 'blocked_instant':
      return 'i-mdi-close';
    case 'queued':
      return 'i-mdi-clock-outline';
    case 'planned':
      return 'i-mdi-calendar-clock-outline';
    default:
      return null;
  }
}

export function barClasses(bar: FeatureGanttBar, selected: boolean): string {
  const base =
    'tnum absolute top-2 flex h-8 cursor-pointer items-center gap-1.5 overflow-hidden rounded-control border px-2 text-left text-body transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent';
  const selRing = selected ? 'ring-2 ring-accent border-accent' : '';
  if (bar.status === 'done') {
    return cn(base, 'border-success/50 bg-success-bg text-fg hover:border-success', selRing);
  }
  if (bar.status === 'failed') {
    return cn(base, 'border-danger/50 bg-danger-bg text-danger hover:border-danger', selRing);
  }
  if (bar.status === 'running') {
    return cn(base, 'border-accent bg-accent-bg text-fg shadow-xs hover:border-accent', selRing);
  }
  if (bar.status === 'queued') {
    return cn(
      base,
      'border-dashed border-warning/60 bg-warning-bg text-fg hover:border-warning',
      selRing,
    );
  }
  if (bar.status === 'planned') {
    return cn(
      base,
      'border-dashed border-line bg-panel text-muted hover:border-accent hover:text-fg',
      selRing,
    );
  }
  return cn(base, 'border-line bg-panel text-muted hover:border-accent', selRing);
}

export function milestoneClasses(kind: string, selected: boolean): string {
  let colorClass = 'border-line bg-card text-muted hover:text-fg';
  if (kind === 'issue_closed') {
    colorClass = 'border-success/60 bg-success-bg text-success';
  } else if (kind === 'outcome' || kind === 'decision') {
    colorClass = 'border-purple/60 bg-purple-bg text-purple';
  } else if (kind === 'chat_session') {
    colorClass = 'border-accent/60 bg-accent-bg text-accent-text';
  }
  return cn(
    'absolute top-3 flex size-6 -translate-x-1/2 cursor-pointer items-center justify-center rounded-pill border transition-transform hover:scale-110 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
    colorClass,
    selected && 'ring-2 ring-accent',
  );
}

export function milestoneIcon(kind: string): string {
  switch (kind) {
    case 'chat_session':
      return 'i-mdi-forum-outline';
    case 'decision':
      return 'i-mdi-scale-balance';
    case 'outcome':
      return 'i-mdi-call-merge';
    case 'issue_created':
    case 'issue_claimed':
    case 'issue_closed':
      return 'i-mdi-checkbox-marked-outline';
    default:
      return 'i-mdi-source-commit-start';
  }
}
