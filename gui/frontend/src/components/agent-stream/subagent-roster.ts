import {
  acpProviderIcon,
  acpProviderLabel,
  CANVAS_ACP_PROVIDERS,
  isKnownCanvasACPProvider,
  normalizeCanvasACPProvider,
} from '../../types/canvas';
import { isErrorStatus, isRunningStatus, type StreamWorkStep } from './stream-coalescer';
import { trimmed } from './stream-coalescer/types';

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
    const execCmd = (lastChild?.exec?.command ?? '').trim();
    if (execCmd !== '') {
      return `Running $ ${execCmd}`;
    }
    const current = (lastChild?.label ?? '').trim() || step.inputSummary.trim();
    if (current === '') {
      return 'Running…';
    }
    return /^running\b/iu.test(current) ? current : `Running ${current}`;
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

/** Known ACP provider id (canonical, lowercased), or undefined. */
function knownProvider(value: string | undefined): string | undefined {
  const clean = trimmed(value);
  return isKnownCanvasACPProvider(clean) ? normalizeCanvasACPProvider(clean) : undefined;
}

/** `cursor:composer-1`, `opencode:opencode-go/glm-5`, or a bare provider id. */
function providerFromAgent(agent: string | undefined): string | undefined {
  const clean = trimmed(agent);
  const direct = knownProvider(clean);
  if (direct !== undefined) {
    return direct;
  }
  const colon = clean.indexOf(':');
  return colon > 0 ? knownProvider(clean.slice(0, colon)) : undefined;
}

const PROVIDER_LABEL_LEAD = /^(?:sub-?agent|task|agent|spawn agent)\s+/u;

/** `opencode · opencode-go/glm-5`, `subagent opencode:opencode-go/glm-5`. */
function providerFromLabelText(label: string | undefined): string | undefined {
  const clean = trimmed(label).toLowerCase().replace(PROVIDER_LABEL_LEAD, '');
  if (clean === '') {
    return undefined;
  }
  for (const provider of CANVAS_ACP_PROVIDERS) {
    if (!clean.startsWith(provider)) {
      continue;
    }
    const rest = clean.slice(provider.length).trimStart();
    if (rest.startsWith('·') || rest.startsWith(':')) {
      return provider;
    }
  }
  return undefined;
}

/** The startup activity row a subagent run emits, e.g. `opencode · opencode-go/glm-5`. */
function startupActivityProvider(step: StreamWorkStep): string | undefined {
  for (const child of step.children) {
    if (child.stepKind !== 'activity') {
      continue;
    }
    const detected = providerFromLabelText(child.label);
    if (detected !== undefined) {
      return detected;
    }
  }
  return undefined;
}

/**
 * ACP provider a subagent step actually runs on. Cross-provider delegation
 * (`subagent_run` targeting another provider) is signaled in the step's agent
 * (`cursor:composer-1`), its label, or the startup activity child
 * (`opencode · opencode-go/glm-5`); otherwise the parent session's provider
 * applies. Mirrors the router in cli/canvasapi/subagent_run.go.
 */
export function subagentStepProvider(
  step: StreamWorkStep,
  fallbackProvider?: string,
): string | undefined {
  const detected =
    providerFromAgent(step.agent) ??
    providerFromLabelText(step.label) ??
    startupActivityProvider(step);
  if (detected !== undefined) {
    return detected;
  }
  const fallback = trimmed(fallbackProvider).toLowerCase();
  return fallback === '' ? undefined : fallback;
}

/**
 * Compact provider label ("OpenCode", "Cursor", …) for a subagent that runs on
 * a provider other than the chat's; undefined when the provider is undetected,
 * the parent provider is unknown, or both match.
 */
export function subagentCrossProviderBadge(
  step: StreamWorkStep,
  parentProvider?: string,
): string | undefined {
  const detected = subagentStepProvider(step);
  const parent = knownProvider(parentProvider);
  if (detected === undefined || parent === undefined || parent === detected) {
    return undefined;
  }
  return acpProviderLabel(detected);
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
