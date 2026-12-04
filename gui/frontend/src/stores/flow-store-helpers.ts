/**
 * Runtime decoding and ELK auto-layout helpers for the workflow builder store.
 */

import { computeElkLayout } from '../lib/elk-layout';
import type { ComboboxFieldOption } from '../components/ui/combobox';
import { isPlainRecord, isUnknownArray, recordNumber, recordString } from '../lib/record-utils';
import type { Issue } from '../types/issue';
import type {
  FlowConcurrency,
  FlowDefinition,
  FlowEdge,
  FlowNode,
  FlowNodePosition,
  FlowTriggerStatusInfo,
  WorkflowEventPayload,
  WorkflowLogChunkPayload,
  WorkflowRunRecord,
  WorkflowStepOutput,
  WorkflowStepRunRecord,
  WorkflowStepStatus,
} from '../types/flow';

export { extractManualInputs, validateFlowDefinition } from './flow-store-validation';

export function isWorkflowEventPayload(raw: unknown): raw is WorkflowEventPayload {
  return isPlainRecord(raw) && 'node_id' in raw;
}

export function isWorkflowLogChunkPayload(raw: unknown): raw is WorkflowLogChunkPayload {
  return isPlainRecord(raw) && 'chunk' in raw && 'node_id' in raw;
}

export function isFlowTriggerStatusPayload(raw: unknown): raw is FlowTriggerStatusInfo {
  return isPlainRecord(raw) && 'armed_count' in raw && 'running' in raw;
}

export function normalizeStepStatus(raw: string): WorkflowStepStatus {
  if (
    raw === 'pending' ||
    raw === 'running' ||
    raw === 'passed' ||
    raw === 'failed' ||
    raw === 'waiting_human' ||
    raw === 'skipped'
  ) {
    return raw;
  }
  return 'passed';
}

export function parseWorkflowStepOutput(rawJson: string): WorkflowStepOutput | undefined {
  if (!rawJson || rawJson === '{}') {
    return undefined;
  }
  try {
    const parsed: unknown = JSON.parse(rawJson);
    if (!isPlainRecord(parsed)) {
      return undefined;
    }
    const exitRaw = parsed['exit_code'];
    const attemptRaw = parsed['attempt'];
    const durRaw = parsed['duration_ms'];
    return {
      node_id: recordString(parsed, 'node_id'),
      kind: recordString(parsed, 'kind'),
      status: recordString(parsed, 'status'),
      ...(typeof parsed['port'] === 'string' ? { port: parsed['port'] } : {}),
      ...('payload' in parsed ? { payload: parsed['payload'] } : {}),
      ...(typeof parsed['stdout'] === 'string' ? { stdout: parsed['stdout'] } : {}),
      ...(typeof parsed['stderr'] === 'string' ? { stderr: parsed['stderr'] } : {}),
      ...(typeof exitRaw === 'number' ? { exit_code: exitRaw } : {}),
      ...(typeof parsed['error'] === 'string' ? { error: parsed['error'] } : {}),
      ...(typeof attemptRaw === 'number' ? { attempt: attemptRaw } : {}),
      ...(typeof durRaw === 'number' ? { duration_ms: durRaw } : {}),
      ...(typeof parsed['started_at'] === 'string' ? { started_at: parsed['started_at'] } : {}),
      ...(typeof parsed['finished_at'] === 'string' ? { finished_at: parsed['finished_at'] } : {}),
    };
  } catch {
    return undefined;
  }
}

export function stepRunsToStateMap(
  run: WorkflowRunRecord,
  steps: readonly WorkflowStepRunRecord[],
): Record<string, WorkflowEventPayload> {
  const next: Record<string, WorkflowEventPayload> = {};
  for (const s of steps) {
    next[s.node_id] = {
      run_id: run.id,
      node_id: s.node_id,
      node_kind: s.node_kind,
      title: s.title,
      status: normalizeStepStatus(s.status),
      attempt: s.attempt,
      message: s.error_text || undefined,
      output: parseWorkflowStepOutput(s.output_json),
    };
  }
  return next;
}

export function isFlowUpdatedPayload(
  raw: unknown,
): raw is { readonly status?: string; readonly id?: string; readonly repo_path?: string } {
  return isPlainRecord(raw);
}

function decodeFlowNode(raw: unknown): FlowNode | null {
  if (!isPlainRecord(raw)) {
    return null;
  }
  const posRaw = raw['position'];
  const pos: FlowNodePosition = isPlainRecord(posRaw)
    ? { x: recordNumber(posRaw, 'x', 0), y: recordNumber(posRaw, 'y', 0) }
    : { x: 0, y: 0 };
  const cfgRaw = raw['config'];
  const config = isPlainRecord(cfgRaw) ? { ...cfgRaw } : undefined;
  const skillsRaw = raw['skills'];
  const skills = isUnknownArray(skillsRaw)
    ? skillsRaw.filter((item): item is string => typeof item === 'string')
    : undefined;
  const providerVal = raw['provider'];
  const descVal = raw['description'];
  const ifVal = raw['if'];
  const wdVal = raw['working_directory'];
  const timeoutVal = raw['timeout_sec'];
  const coeVal = raw['continue_on_error'];
  const envRaw = raw['env'];
  const env = isPlainRecord(envRaw) ? decodeStringMap(envRaw) : undefined;
  return {
    id: recordString(raw, 'id'),
    kind: recordString(raw, 'kind'),
    title: recordString(raw, 'title'),
    ...(typeof descVal === 'string' && descVal.trim() !== '' ? { description: descVal } : {}),
    position: pos,
    ...(config !== undefined ? { config } : {}),
    ...(typeof providerVal === 'string' ? { provider: providerVal } : {}),
    ...(skills !== undefined ? { skills } : {}),
    ...(typeof ifVal === 'string' && ifVal.trim() !== '' ? { if: ifVal } : {}),
    ...(env !== undefined && Object.keys(env).length > 0 ? { env } : {}),
    ...(typeof wdVal === 'string' && wdVal.trim() !== '' ? { working_directory: wdVal } : {}),
    ...(typeof timeoutVal === 'number' && timeoutVal > 0 ? { timeout_sec: timeoutVal } : {}),
    ...(coeVal === true ? { continue_on_error: true } : {}),
  };
}

function decodeStringMap(raw: Readonly<Record<string, unknown>>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'string') {
      out[k] = v;
    } else if (typeof v === 'number' || typeof v === 'boolean') {
      out[k] = String(v);
    }
  }
  return out;
}

function decodeFlowEdge(raw: unknown): FlowEdge | null {
  if (!isPlainRecord(raw)) {
    return null;
  }
  return {
    id: recordString(raw, 'id'),
    from: recordString(raw, 'from'),
    from_port: recordString(raw, 'from_port', 'out'),
    to: recordString(raw, 'to'),
    to_port: recordString(raw, 'to_port', 'in'),
  };
}

export function parseFlowDefinitionJson(rawJson: string): FlowDefinition {
  const parsed: unknown = JSON.parse(rawJson);
  if (!isPlainRecord(parsed) || !isUnknownArray(parsed['nodes'])) {
    return { id: '', slug: '', title: '', description: '', nodes: [], edges: [] };
  }
  const nodes = parsed['nodes']
    .map(decodeFlowNode)
    .filter((node): node is FlowNode => node !== null);
  const edgesRaw = parsed['edges'];
  const edges = isUnknownArray(edgesRaw)
    ? edgesRaw.map(decodeFlowEdge).filter((edge): edge is FlowEdge => edge !== null)
    : [];
  const categoryVal = parsed['category'];
  const enabledVal = parsed['enabled'];
  const timeoutVal = parsed['timeout_sec'];
  const envRaw = parsed['env'];
  const env = isPlainRecord(envRaw) ? decodeStringMap(envRaw) : undefined;
  const concRaw = parsed['concurrency'];
  const concurrency: FlowConcurrency | undefined = isPlainRecord(concRaw)
    ? {
        group: recordString(concRaw, 'group'),
        mode: recordString(concRaw, 'mode', 'cancel'),
      }
    : undefined;
  return {
    id: recordString(parsed, 'id'),
    slug: recordString(parsed, 'slug'),
    title: recordString(parsed, 'title'),
    description: recordString(parsed, 'description'),
    ...(typeof categoryVal === 'string' && categoryVal.trim() !== ''
      ? { category: categoryVal }
      : {}),
    ...(enabledVal === true ? { enabled: true } : {}),
    ...(env !== undefined && Object.keys(env).length > 0 ? { env } : {}),
    ...(concurrency !== undefined ? { concurrency } : {}),
    ...(typeof timeoutVal === 'number' && timeoutVal > 0 ? { timeout_sec: timeoutVal } : {}),
    nodes,
    edges,
  };
}

export function slugifyTitle(title: string): string {
  return title
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

export function buildWorkflowSavePayload(def: FlowDefinition, slug: string, title: string) {
  return {
    id: def.id || `flow-${slug}`,
    slug,
    title,
    description: def.description ?? '',
    category: def.category ?? '',
    ...(def.enabled !== undefined ? { enabled: def.enabled } : {}),
    ...(def.env && Object.keys(def.env).length > 0 ? { env: { ...def.env } } : {}),
    ...(def.concurrency ? { concurrency: { ...def.concurrency } } : {}),
    ...(def.timeout_sec !== undefined && def.timeout_sec > 0
      ? { timeout_sec: def.timeout_sec }
      : {}),
    nodes: def.nodes.map((n) => ({
      id: n.id,
      kind: n.kind,
      title: n.title,
      description: n.description ?? '',
      position: { x: Math.round(n.position.x), y: Math.round(n.position.y) },
      config: n.config ? { ...n.config } : undefined,
      provider: n.provider ?? '',
      skills: n.skills ? [...n.skills] : undefined,
      ...(n.if ? { if: n.if } : {}),
      ...(n.env && Object.keys(n.env).length > 0 ? { env: { ...n.env } } : {}),
      ...(n.working_directory ? { working_directory: n.working_directory } : {}),
      ...(n.timeout_sec !== undefined && n.timeout_sec > 0 ? { timeout_sec: n.timeout_sec } : {}),
      ...(n.continue_on_error ? { continue_on_error: true } : {}),
    })),
    edges: def.edges.map((e) => ({
      id: e.id,
      from: e.from,
      from_port: e.from_port,
      to: e.to,
      to_port: e.to_port,
    })),
  };
}

export function duplicateFlowNode(
  def: FlowDefinition,
  id: string,
): { readonly nextDef: FlowDefinition; readonly created: FlowNode } | null {
  const source = def.nodes.find((n) => n.id === id);
  if (!source) {
    return null;
  }
  const idx = def.nodes.length + 1;
  const created: FlowNode = {
    ...source,
    id: `n_${Date.now().toString(36)}_${idx}`,
    title: `${source.title || source.id} (Copy)`,
    position: { x: source.position.x + 32, y: source.position.y + 32 },
    ...(source.config ? { config: { ...source.config } } : {}),
    ...(source.skills ? { skills: [...source.skills] } : {}),
  };
  return {
    nextDef: { ...def, nodes: [...def.nodes, created] },
    created,
  };
}

export function disconnectFlowNode(def: FlowDefinition, id: string): FlowDefinition {
  return {
    ...def,
    edges: def.edges.filter((e) => e.from !== id && e.to !== id),
  };
}

export interface DroppedFlowNodePayload {
  readonly kind: string;
  readonly title: string;
  readonly description?: string;
}

export function parseDroppedFlowNodePayload(raw: string): DroppedFlowNodePayload | null {
  if (!raw) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!isPlainRecord(parsed)) {
      return null;
    }
    const kind = parsed['kind'];
    const title = parsed['title'];
    if (typeof kind !== 'string' || typeof title !== 'string') {
      return null;
    }
    const description =
      typeof parsed['description'] === 'string' ? parsed['description'] : undefined;
    return { kind, title, ...(description ? { description } : {}) };
  } catch {
    return null;
  }
}

export function flowUsesIssueContext(def: FlowDefinition | null): boolean {
  if (!def) {
    return false;
  }
  return def.nodes.some(
    (n) =>
      n.kind === 'trigger.issue_ready' ||
      n.kind === 'fabrik.issue_ops' ||
      n.kind === 'control.foreach_issue',
  );
}

export function buildFlowIssueOptions(
  issues: readonly Issue[],
  readyIds: readonly string[],
): readonly ComboboxFieldOption[] {
  const readySet = new Set(readyIds);
  const openIssues = issues.filter((i) => i.status !== 'done' && i.status !== 'cancelled');
  const sorted = openIssues.toSorted((a, b) => {
    const ar = readySet.has(a.id) ? 0 : 1;
    const br = readySet.has(b.id) ? 0 : 1;
    if (ar !== br) return ar - br;
    return a.priority - b.priority;
  });
  return [
    { value: '', label: 'Auto (next ready issue)' },
    ...sorted.map((i) => ({
      value: i.id,
      label: `${readySet.has(i.id) ? '[ready] ' : ''}${i.id} · ${i.title}`,
    })),
  ];
}

export async function computeFlowAutoLayoutPositions(
  def: FlowDefinition,
): Promise<ReadonlyMap<string, FlowNodePosition>> {
  const positions = await computeElkLayout(
    def.nodes.map((n) => ({
      id: n.id,
      width: 224,
      height: 96,
      x: n.position.x,
      y: n.position.y,
      kind: n.kind,
    })),
    def.edges.map((e) => ({
      id: e.id,
      from_id: e.from,
      to_id: e.to,
    })),
    { direction: 'RIGHT', gridSize: 16 },
  );
  return new Map(positions.map((p) => [p.thought_id, { x: p.x, y: p.y }]));
}
