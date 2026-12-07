/* oxlint-disable eslint(max-lines) -- work-summary owns turn/step summaries, durations, and fold labels in one cohesive module. */
import type { StreamWorkStep } from './stream-coalescer';
import { cleanPreviewLine } from './stream-live-status';

export type ToolGroupAction =
  | 'read'
  | 'edit'
  | 'command'
  | 'browser'
  | 'search'
  | 'code-search'
  | 'mcp'
  | 'other';

export interface MCPToolIdentity {
  readonly server: string;
  readonly tool: string;
}

export function parseMCPToolIdentity(tool?: string, label?: string): MCPToolIdentity | null {
  for (const raw of [trimmed(tool), trimmed(label)]) {
    if (raw === '') {
      continue;
    }
    const dbl = raw.match(/^mcp__([^_]+(?:-[^_]+)*)__(.+)$/iu);
    if (dbl?.[1] && dbl[2]) {
      return { server: dbl[1], tool: dbl[2] };
    }
    const colon = raw.match(/^mcp:([^:\s]+)[:/](.+)$/iu);
    if (colon?.[1] && colon[2]) {
      return { server: colon[1], tool: colon[2] };
    }
    if (/^mcp_(discover|list_tools|call_tool)$/iu.test(raw)) {
      return { server: 'fabrik', tool: raw };
    }
  }
  return null;
}

export type ToolGroupSummaryKind = ToolGroupAction | 'mixed' | 'reasoning';

function trimmed(value: string | undefined): string {
  return value === undefined ? '' : value.trim();
}

function haystack(step: Pick<StreamWorkStep, 'tool' | 'label'>): string {
  return `${trimmed(step.tool)} ${trimmed(step.label)}`.toLowerCase();
}

export function classifyWorkStep(
  step: Pick<StreamWorkStep, 'stepKind' | 'tool' | 'label'>,
): ToolGroupAction | 'reasoning' | 'skip' {
  if (step.stepKind === 'thinking') {
    return 'reasoning';
  }
  if (step.stepKind === 'subagent') {
    return 'other';
  }
  if (step.stepKind === 'error' || step.stepKind === 'activity') {
    return 'skip';
  }
  if (parseMCPToolIdentity(step.tool, step.label) !== null) {
    return 'mcp';
  }
  const source = haystack(step);
  if (/\b(read|file_read|file-read)\b/u.test(source) || source.startsWith('read')) {
    return 'read';
  }
  if (
    /\b(grep|glob|rg|file_search|code.?search|find)\b/u.test(source) ||
    source.includes('magnify')
  ) {
    return 'code-search';
  }
  if (/\b(web_search|webfetch|web.?search)\b/u.test(source)) {
    return 'search';
  }
  if (/\b(shell|bash|command|terminal)\b/u.test(source) || source === 'execute') {
    return 'command';
  }
  if (/\b(edit|write|strreplace|patch|apply_patch)\b/u.test(source)) {
    return 'edit';
  }
  return 'other';
}

function actionPriority(action: ToolGroupAction): number {
  switch (action) {
    case 'command':
    case 'edit':
      return 0;
    case 'read':
    case 'code-search':
    case 'search':
    case 'mcp':
      return 1;
    case 'browser':
    case 'other':
      return 2;
    default:
      return 2;
  }
}

function toolGroupActionCount(action: ToolGroupAction, steps: readonly StreamWorkStep[]): number {
  if (action !== 'edit') {
    return steps.length;
  }
  const files = new Set<string>();
  let noFile = 0;
  for (const step of steps) {
    const path = step.inputSummary.trim() || step.label.trim();
    if (path === '' || path.toLowerCase() === 'edit') {
      noFile += 1;
    } else {
      files.add(path);
    }
  }
  return files.size + noFile;
}

function toolGroupActionLabel(action: ToolGroupAction, count: number): string {
  switch (action) {
    case 'read':
      return `Read ${count} ${count === 1 ? 'file' : 'files'}`;
    case 'edit':
      return `Changed ${count} ${count === 1 ? 'file' : 'files'}`;
    case 'command':
      return `Ran ${count} ${count === 1 ? 'command' : 'commands'}`;
    case 'search':
      return `Searched the web ${count} ${count === 1 ? 'time' : 'times'}`;
    case 'code-search':
      return `Searched code ${count} ${count === 1 ? 'time' : 'times'}`;
    case 'mcp':
      return `Used MCP ${count} ${count === 1 ? 'time' : 'times'}`;
    case 'other':
      return `Performed ${count} other ${count === 1 ? 'action' : 'actions'}`;
    case 'browser':
      return `Used browser ${count} ${count === 1 ? 'time' : 'times'}`;
    default:
      return `Performed ${count} other ${count === 1 ? 'action' : 'actions'}`;
  }
}

function joinSentence(labels: string[]): string {
  if (labels.length === 0) {
    return '';
  }
  const sentence = labels.map((label, index) =>
    index === 0 ? label : `${label.charAt(0).toLowerCase()}${label.slice(1)}`,
  );
  if (sentence.length < 3) {
    return sentence.join(' and ');
  }
  return `${sentence.slice(0, -1).join(', ')}, and ${sentence.at(-1) ?? ''}`;
}

export function summarizeWorkSteps(steps: readonly StreamWorkStep[]): string {
  const toolish = steps.filter(
    (s) => classifyWorkStep(s) !== 'reasoning' && classifyWorkStep(s) !== 'skip',
  );
  if (toolish.length === 1) {
    const only = toolish[0];
    return only === undefined ? 'Thinking' : workStepDisplayLabel(only);
  }
  if (toolish.length === 0) {
    const thinking = steps.find((s) => s.stepKind === 'thinking');
    if (thinking !== undefined) {
      return workStepDisplayLabel(thinking);
    }
    const single = steps.length === 1 ? steps[0] : undefined;
    if (single !== undefined) {
      return workStepDisplayLabel(single);
    }
    return 'Thinking';
  }

  const groups = new Map<ToolGroupAction, StreamWorkStep[]>();
  for (const step of toolish) {
    const action = classifyWorkStep(step);
    if (action === 'reasoning' || action === 'skip') {
      continue;
    }
    const list = groups.get(action) ?? [];
    list.push(step);
    groups.set(action, list);
  }

  const summaries = [...groups.entries()].map(([action, entries], index) => ({
    index,
    action,
    count: toolGroupActionCount(action, entries),
    priority: actionPriority(action),
    label: toolGroupActionLabel(action, toolGroupActionCount(action, entries)),
  }));

  const selected = summaries
    .toSorted((a, b) => a.priority - b.priority || a.index - b.index)
    .slice(0, 2)
    .toSorted((a, b) => a.index - b.index);

  const labels = selected.map((s) => s.label);
  const selectedCount = selected.reduce((n, s) => n + s.count, 0);
  const remaining = toolish.length - selectedCount;
  if (remaining === 1) {
    const loneOther = toolish.filter((s) => classifyWorkStep(s) === 'other');
    const fallback = toolish.at(-1);
    const labelStep = loneOther.length === 1 ? loneOther[0] : fallback;
    labels.push(
      labelStep === undefined ? 'Performed 1 other action' : workStepDisplayLabel(labelStep),
    );
  } else if (remaining > 1) {
    labels.push(`Performed ${remaining} other actions`);
  }
  return joinSentence(labels);
}

export function workStepDisplayLabel(step: StreamWorkStep): string {
  const action = classifyWorkStep(step);
  if (action === 'reasoning' || step.stepKind === 'thinking') {
    const preview =
      step.preview.trim() !== '' ? step.preview.trim() : cleanPreviewLine(step.body, 78);
    return preview !== '' ? `Thinking · ${preview}` : 'Thinking';
  }
  if (step.stepKind === 'activity') {
    const label = step.label.trim();
    return label !== '' ? label : 'Update';
  }
  if (action === 'read') {
    const path = step.inputSummary.trim() || step.label.trim();
    return path !== '' ? `Read ${path}` : 'Read file';
  }
  if (action === 'code-search') {
    const pattern = step.inputSummary.trim() || step.label.trim();
    return pattern !== '' ? `Searched ${pattern}` : 'Searched code';
  }
  if (action === 'search') {
    const q = step.inputSummary.trim() || step.label.trim();
    return q !== '' ? `Searched the web for ${q}` : 'Web search';
  }
  if (action === 'command') {
    const cmd = step.inputSummary.trim();
    if (cmd !== '') {
      return cmd;
    }
    const label = step.label.trim();
    return label !== '' ? label : 'Execute';
  }
  if (action === 'edit') {
    const path = step.inputSummary.trim() || step.label.trim();
    return path !== '' ? `Edited ${path}` : 'Edited file';
  }
  if (action === 'mcp') {
    const id = parseMCPToolIdentity(step.tool, step.label);
    if (id !== null) {
      const input = step.inputSummary.trim();
      return input !== '' ? `${id.server} · ${id.tool} · ${input}` : `${id.server} · ${id.tool}`;
    }
  }
  const label = step.label.trim();
  const toolLower = trimmed(step.tool).toLowerCase();
  if (label !== '' && label.toLowerCase() !== toolLower) {
    return label.charAt(0).toUpperCase() + label.slice(1);
  }
  const toolName = trimmed(step.tool) || label;
  if (toolName !== '') {
    const titled = toolName.charAt(0).toUpperCase() + toolName.slice(1);
    if (step.inputSummary.trim() !== '') {
      return `${titled} · ${step.inputSummary.trim()}`;
    }
    return titled;
  }
  return step.label.trim() || 'Execute';
}

export function workStepIconClass(step: StreamWorkStep): string {
  const action = classifyWorkStep(step);
  switch (action) {
    case 'read':
      return 'i-mdi-eye-outline text-muted';
    case 'edit':
      return 'i-mdi-square-edit-outline text-muted';
    case 'command':
      return 'i-mdi-console-line text-muted';
    case 'code-search':
    case 'search':
      return 'i-mdi-magnify text-muted';
    case 'reasoning':
      return 'i-mdi-brain text-purple';
    case 'mcp':
      return 'i-mdi-puzzle-outline text-accent';
    default:
      return 'i-mdi-wrench-outline text-muted';
  }
}

export function toolGroupSummaryKind(steps: readonly StreamWorkStep[]): ToolGroupSummaryKind {
  const toolish = steps.filter(
    (s) => classifyWorkStep(s) !== 'reasoning' && classifyWorkStep(s) !== 'skip',
  );
  if (steps.every((s) => s.stepKind === 'thinking')) {
    return 'reasoning';
  }
  if (toolish.length === 0) {
    return 'other';
  }
  const actions = new Set(toolish.map((s) => classifyWorkStep(s)));
  const withoutSkip = [...actions].filter((a) => a !== 'reasoning' && a !== 'skip');
  if (withoutSkip.length !== 1) {
    return 'mixed';
  }
  const only = withoutSkip[0];
  return only ?? 'other';
}

export function summaryKindIconClass(kind: ToolGroupSummaryKind): string {
  switch (kind) {
    case 'read':
      return 'i-mdi-eye-outline text-muted';
    case 'edit':
      return 'i-mdi-square-edit-outline text-muted';
    case 'command':
      return 'i-mdi-console-line text-muted';
    case 'search':
      return 'i-mdi-web text-muted';
    case 'code-search':
      return 'i-mdi-magnify text-muted';
    case 'reasoning':
      return 'i-mdi-brain text-purple';
    case 'mcp':
      return 'i-mdi-puzzle-outline text-accent';
    case 'mixed':
    case 'other':
      return 'i-mdi-hammer-wrench text-muted';
    default:
      return 'i-mdi-hammer-wrench text-muted';
  }
}

export function formatElapsedSpan(ms: number): string | null {
  if (ms < 1000) {
    return null;
  }
  const sec = Math.floor(ms / 1000);
  const min = Math.floor(sec / 60);
  const hour = Math.floor(min / 60);
  const remSec = sec % 60;
  const remMin = min % 60;
  if (hour > 0) {
    return `${hour}h ${remMin}m`;
  }
  if (min > 0) {
    return `${min}m ${remSec}s`;
  }
  return `${sec}s`;
}

export function formatElapsedBetween(
  startIso: string | undefined,
  endIso: string | undefined,
): string | null {
  if (startIso === undefined || endIso === undefined) {
    return null;
  }
  const start = Date.parse(startIso);
  const end = Date.parse(endIso);
  if (Number.isNaN(start) || Number.isNaN(end)) {
    return null;
  }
  return formatElapsedSpan(end - start);
}

export function formatWorkedDuration(
  startIso: string | undefined,
  endIso: string | undefined,
): string {
  const span = formatElapsedBetween(startIso, endIso);
  return span === null ? 'Worked' : `Worked for ${span}`;
}

export function formatWorkingDuration(
  startIso: string | undefined,
  endIso: string | undefined,
): string {
  const span = formatElapsedBetween(startIso, endIso);
  return span === null ? 'Working' : `Working for ${span}`;
}

export function minIsoTimestamp(a: string | undefined, b: string | undefined): string | undefined {
  if (a === undefined) {
    return b;
  }
  if (b === undefined) {
    return a;
  }
  const aMs = Date.parse(a);
  const bMs = Date.parse(b);
  if (Number.isNaN(aMs)) {
    return b;
  }
  if (Number.isNaN(bMs)) {
    return a;
  }
  return aMs <= bMs ? a : b;
}

export function maxIsoTimestamp(a: string | undefined, b: string | undefined): string | undefined {
  if (a === undefined) {
    return b;
  }
  if (b === undefined) {
    return a;
  }
  const aMs = Date.parse(a);
  const bMs = Date.parse(b);
  if (Number.isNaN(aMs)) {
    return b;
  }
  if (Number.isNaN(bMs)) {
    return a;
  }
  return aMs >= bMs ? a : b;
}

export function formatTimeOfDay(iso: string | undefined): string {
  if (iso === undefined) {
    return '--:--';
  }
  const parsed = Date.parse(iso);
  if (Number.isNaN(parsed)) {
    return '--:--';
  }
  const date = new Date(parsed);
  const hours = String(date.getHours()).padStart(2, '0');
  const minutes = String(date.getMinutes()).padStart(2, '0');
  return `${hours}:${minutes}`;
}

export function collectStepTimestamps(steps: readonly StreamWorkStep[]): {
  startedAt?: string;
  endedAt?: string;
} {
  let startedAt: string | undefined;
  let endedAt: string | undefined;
  const visit = (list: readonly StreamWorkStep[]): void => {
    for (const step of list) {
      if (step.timestamp !== undefined && step.timestamp.trim() !== '') {
        if (startedAt === undefined) {
          startedAt = step.timestamp;
        }
        endedAt = maxIsoTimestamp(endedAt, step.timestamp);
      }
      // A merged step ends when its terminal event arrived, not when it started.
      if (step.endTimestamp !== undefined && step.endTimestamp.trim() !== '') {
        endedAt = maxIsoTimestamp(endedAt, step.endTimestamp);
      }
      if (step.children.length > 0) {
        visit(step.children);
      }
    }
  };
  visit(steps);
  return { startedAt, endedAt };
}

/** Formats a tool duration in ms as `142ms` or `1.4s`. */
export function formatStepDuration(durationMs: number): string | undefined {
  if (!Number.isFinite(durationMs) || durationMs <= 0) {
    return undefined;
  }
  if (durationMs < 1000) {
    return `${Math.round(durationMs)}ms`;
  }
  const seconds = durationMs / 1000;
  if (seconds < 10) {
    return `${(Math.round(seconds * 10) / 10).toFixed(1)}s`;
  }
  return `${Math.round(seconds)}s`;
}

interface TurnWorkPart {
  readonly kind: string;
  readonly steps?: readonly StreamWorkStep[];
}

function collectTurnWorkStats(parts: readonly TurnWorkPart[]): {
  readonly edits: number;
  readonly adds: number;
  readonly dels: number;
  readonly cmds: number;
} {
  let edits = 0;
  let adds = 0;
  let dels = 0;
  let cmds = 0;
  const visit = (steps: readonly StreamWorkStep[]): void => {
    for (const step of steps) {
      if (step.edit !== undefined) {
        edits += 1;
        adds += step.edit.adds ?? 0;
        dels += step.edit.dels ?? 0;
      } else if (step.exec !== undefined) {
        cmds += 1;
      }
      if (step.children.length > 0) {
        visit(step.children);
      }
    }
  };
  for (const part of parts) {
    if (part.kind === 'step_group' && part.steps !== undefined) visit(part.steps);
  }
  return { edits, adds, dels, cmds };
}

/** Rich collapsed-turn fold label, e.g. `Worked for 12s · 3 edits (+42 −9), 2 cmds`. */
export function summarizeTurnWorkParts(
  parts: readonly TurnWorkPart[],
  startedAt: string | undefined,
  endedAt: string | undefined,
): string {
  const base = formatWorkedDuration(startedAt, endedAt);
  const stats = collectTurnWorkStats(parts);
  const segments: string[] = [];
  if (stats.edits > 0) {
    const withCounts = stats.adds > 0 || stats.dels > 0 ? ` (+${stats.adds} −${stats.dels})` : '';
    segments.push(`${stats.edits} ${stats.edits === 1 ? 'edit' : 'edits'}${withCounts}`);
  }
  if (stats.cmds > 0) {
    segments.push(`${stats.cmds} ${stats.cmds === 1 ? 'cmd' : 'cmds'}`);
  }
  if (segments.length === 0) {
    return base;
  }
  return `${base} · ${segments.join(', ')}`;
}
