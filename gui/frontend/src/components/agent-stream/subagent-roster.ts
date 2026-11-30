import { acpProviderIcon, acpProviderLabel } from '../../types/canvas';
import { isErrorStatus, isRunningStatus, type StreamWorkStep } from './stream-coalescer';

export type StepListItem =
  | { readonly kind: 'step'; readonly step: StreamWorkStep }
  | { readonly kind: 'roster'; readonly steps: readonly StreamWorkStep[] };

/** Groups every `stepKind === 'subagent'` step into ONE roster item, placed at
 *  the index of the first subagent step. Other steps keep their order. */
export function partitionSubagentSteps(steps: readonly StreamWorkStep[]): StepListItem[] {
  const subagents = steps.filter((step) => step.stepKind === 'subagent');
  const items: StepListItem[] = [];
  let rosterEmitted = false;
  for (const step of steps) {
    if (step.stepKind !== 'subagent') {
      items.push({ kind: 'step', step });
      continue;
    }
    if (!rosterEmitted) {
      items.push({ kind: 'roster', steps: subagents });
      rosterEmitted = true;
    }
  }
  return items;
}

export type RosterStatus = 'running' | 'done' | 'error';

export function rosterStatus(step: StreamWorkStep): RosterStatus {
  if (isErrorStatus(step.status, step.stepKind)) {
    return 'error';
  }
  if (isRunningStatus(step.status)) {
    return 'running';
  }
  return 'done';
}

export interface RosterCounts {
  readonly running: number;
  readonly done: number;
  readonly error: number;
  readonly total: number;
}

export function rosterCounts(steps: readonly StreamWorkStep[]): RosterCounts {
  let running = 0;
  let done = 0;
  let error = 0;
  for (const step of steps) {
    const status = rosterStatus(step);
    if (status === 'running') {
      running += 1;
    } else if (status === 'error') {
      error += 1;
    } else {
      done += 1;
    }
  }
  return { running, done, error, total: steps.length };
}

/** "1 working · 1 done" / "2 done" / "1 working · 1 failed". Omit zero parts. */
export function rosterSubtitle(counts: RosterCounts): string {
  const parts: string[] = [];
  if (counts.running > 0) {
    parts.push(`${counts.running} working`);
  }
  if (counts.done > 0) {
    parts.push(`${counts.done} done`);
  }
  if (counts.error > 0) {
    parts.push(`${counts.error} failed`);
  }
  return parts.join(' · ');
}

/** "1 subagent" / "2 subagents" */
export function rosterTitle(total: number): string {
  return `${total} ${total === 1 ? 'subagent' : 'subagents'}`;
}

function firstLine(text: string | undefined): string {
  if (text === undefined) {
    return '';
  }
  const line = text.split('\n').find((candidate) => candidate.trim() !== '');
  return line === undefined ? '' : line.trim();
}

/** Line 2 of a row.
 *  running → "Running " + label of the LAST child step (fallback: inputSummary,
 *            then "Running…")
 *  done    → first non-empty line of outputBody (fallback: preview, body)
 *  error   → first non-empty line of outputBody/body, fallback "Failed" */
export function rosterRowSummary(step: StreamWorkStep): string {
  const status = rosterStatus(step);
  if (status === 'running') {
    const lastChild = step.children.at(-1);
    const current = (lastChild?.label ?? '').trim() || step.inputSummary.trim();
    return current === '' ? 'Running…' : `Running ${current}`;
  }
  if (status === 'error') {
    return firstLine(step.outputBody) || firstLine(step.body) || 'Failed';
  }
  return firstLine(step.outputBody) || firstLine(step.preview) || firstLine(step.body);
}

/** Agent handle: step.agent ?? step.tool ?? 'subagent' (trimmed). */
export function rosterAgentName(step: StreamWorkStep): string {
  return (step.agent ?? '').trim() || (step.tool ?? '').trim() || 'subagent';
}

/** Avatar icon for a subagent: the ACP provider brand glyph, or the generic robot when unknown. */
export function subagentProviderIcon(provider: string | undefined): string {
  const clean = (provider ?? '').trim();
  return clean === '' ? 'i-mdi-robot-outline' : acpProviderIcon(clean);
}

/** Accessible name for a subagent avatar: the provider label, or "Subagent" when unknown. */
export function subagentProviderLabel(provider: string | undefined): string {
  const clean = (provider ?? '').trim();
  return clean === '' ? 'Subagent' : acpProviderLabel(clean);
}

/** Parse step.timestamp (ISO) → ms epoch, or undefined. */
export function stepStartMs(step: StreamWorkStep): number | undefined {
  if (step.timestamp === undefined || step.timestamp.trim() === '') {
    return undefined;
  }
  const ms = Date.parse(step.timestamp);
  return Number.isNaN(ms) ? undefined : ms;
}

/** `<60s → "42s"`, else `"3m 10s"` (whole seconds). */
export function formatElapsed(ms: number): string {
  const totalSeconds = Math.max(0, Math.floor(ms / 1000));
  if (totalSeconds < 60) {
    return `${totalSeconds}s`;
  }
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${minutes}m ${seconds}s`;
}
