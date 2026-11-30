/**
 * Runtime decoding and ELK auto-layout helpers for the workflow builder store.
 */

import { computeElkLayout } from '../features/graph/elk-layout';
import type { ComboboxFieldOption } from '../components/ui/combobox';
import { isPlainRecord, isUnknownArray, recordNumber, recordString } from '../lib/record-utils';
import type { Issue } from '../types/issue';
import type {
  FlowDefinition,
  FlowEdge,
  FlowNode,
  FlowNodePosition,
  FlowValidationIssue,
  FlowValidationReport,
  WorkflowEventPayload,
  WorkflowRunRecord,
  WorkflowStepOutput,
  WorkflowStepRunRecord,
  WorkflowStepStatus,
} from '../types/flow';
import { portsForKind } from '../types/flow';

export function isWorkflowEventPayload(raw: unknown): raw is WorkflowEventPayload {
  return isPlainRecord(raw) && 'node_id' in raw;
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
): raw is { readonly status?: string; readonly id?: string } {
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
  return {
    id: recordString(raw, 'id'),
    kind: recordString(raw, 'kind'),
    title: recordString(raw, 'title'),
    ...(typeof descVal === 'string' && descVal.trim() !== '' ? { description: descVal } : {}),
    position: pos,
    ...(config !== undefined ? { config } : {}),
    ...(typeof providerVal === 'string' ? { provider: providerVal } : {}),
    ...(skills !== undefined ? { skills } : {}),
  };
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
  return {
    id: recordString(parsed, 'id'),
    slug: recordString(parsed, 'slug'),
    title: recordString(parsed, 'title'),
    description: recordString(parsed, 'description'),
    ...(typeof categoryVal === 'string' && categoryVal.trim() !== ''
      ? { category: categoryVal }
      : {}),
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
    nodes: def.nodes.map((n) => ({
      id: n.id,
      kind: n.kind,
      title: n.title,
      description: n.description ?? '',
      position: { x: Math.round(n.position.x), y: Math.round(n.position.y) },
      config: n.config ? { ...n.config } : undefined,
      provider: n.provider ?? '',
      skills: n.skills ? [...n.skills] : undefined,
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

function configStringField(node: FlowNode, key: string): string {
  const val = node.config?.[key];
  return typeof val === 'string' ? val.trim() : '';
}

function validateNodeConfigRules(node: FlowNode, errors: FlowValidationIssue[]): void {
  if (node.kind.startsWith('subagent.subagent.')) {
    errors.push({
      severity: 'error',
      code: 'double_subagent_prefix',
      node_id: node.id,
      message: `Node "${node.title || node.id}" has double-prefixed kind "${node.kind}"`,
    });
  }
  if (node.kind === 'connector.app_cli' && !configStringField(node, 'command')) {
    errors.push({
      severity: 'error',
      code: 'missing_command',
      node_id: node.id,
      message: `App CLI node "${node.title || node.id}" requires a command`,
    });
  }
  if (
    node.kind === 'connector.mcp_tool' &&
    (!configStringField(node, 'server') || !configStringField(node, 'tool'))
  ) {
    errors.push({
      severity: 'error',
      code: 'missing_mcp_target',
      node_id: node.id,
      message: `MCP Tool node "${node.title || node.id}" requires server and tool`,
    });
  }
  if (node.kind === 'connector.http_request' && !configStringField(node, 'url')) {
    errors.push({
      severity: 'error',
      code: 'missing_url',
      node_id: node.id,
      message: `HTTP Request node "${node.title || node.id}" requires a URL`,
    });
  }
  if (node.kind === 'connector.cross_repo' && !configStringField(node, 'repo_path')) {
    errors.push({
      severity: 'error',
      code: 'missing_repo_path',
      node_id: node.id,
      message: `Cross Repo node "${node.title || node.id}" requires repo_path`,
    });
  }
  if (node.kind === 'sandbox.unkernel' && !configStringField(node, 'command')) {
    errors.push({
      severity: 'error',
      code: 'missing_sandbox_command',
      node_id: node.id,
      message: `Sandbox node "${node.title || node.id}" requires a command`,
    });
  }
}

export function validateFlowDefinition(def: FlowDefinition | null): FlowValidationReport {
  if (!def) {
    return { valid: false, errors: [], warnings: [] };
  }
  const errors: FlowValidationIssue[] = [];
  const warnings: FlowValidationIssue[] = [];
  if (!def.slug.trim()) {
    errors.push({ severity: 'error', code: 'missing_slug', message: 'Workflow slug is required' });
  }
  if (!def.title.trim()) {
    errors.push({
      severity: 'error',
      code: 'missing_title',
      message: 'Workflow title is required',
    });
  }
  if (def.nodes.length === 0) {
    errors.push({
      severity: 'error',
      code: 'empty_nodes',
      message: 'Workflow must have at least one node',
    });
    return { valid: false, errors, warnings };
  }

  const byId = new Map<string, FlowNode>();
  let hasTrigger = false;
  for (const node of def.nodes) {
    const id = node.id.trim();
    if (!id) {
      errors.push({ severity: 'error', code: 'empty_node_id', message: 'Node is missing an id' });
      continue;
    }
    if (byId.has(id)) {
      errors.push({
        severity: 'error',
        code: 'duplicate_node_id',
        node_id: id,
        message: `Duplicate node id "${id}"`,
      });
      continue;
    }
    byId.set(id, node);
    if (node.kind.startsWith('trigger.')) {
      hasTrigger = true;
    }
    validateNodeConfigRules(node, errors);
  }
  if (!hasTrigger) {
    warnings.push({
      severity: 'warning',
      code: 'no_trigger',
      message: 'No trigger.* node in flow; add Manual or Ready Issue trigger',
    });
  }

  const indeg = new Map<string, number>();
  const adj = new Map<string, string[]>();
  const degree = new Map<string, number>();
  for (const id of byId.keys()) {
    indeg.set(id, 0);
    adj.set(id, []);
    degree.set(id, 0);
  }
  for (const edge of def.edges) {
    if (edge.from === edge.to) {
      errors.push({
        severity: 'error',
        code: 'self_loop_edge',
        node_id: edge.from,
        edge_id: edge.id,
        message: `Edge "${edge.id}" cannot connect a node to itself`,
      });
      continue;
    }
    const fromNode = byId.get(edge.from);
    const toNode = byId.get(edge.to);
    if (!fromNode || !toNode) {
      errors.push({
        severity: 'error',
        code: 'dangling_edge',
        edge_id: edge.id,
        message: `Edge "${edge.id}" references a missing node`,
      });
      continue;
    }
    const fromPort = edge.from_port || 'out';
    if (!portsForKind(fromNode.kind).outputs.includes(fromPort)) {
      errors.push({
        severity: 'error',
        code: 'invalid_from_port',
        node_id: edge.from,
        edge_id: edge.id,
        message: `Edge "${edge.id}" uses unknown output port "${fromPort}"`,
      });
    }
    degree.set(edge.from, (degree.get(edge.from) ?? 0) + 1);
    degree.set(edge.to, (degree.get(edge.to) ?? 0) + 1);
    if (fromPort !== 'fail' && fromPort !== 'review') {
      adj.get(edge.from)?.push(edge.to);
      indeg.set(edge.to, (indeg.get(edge.to) ?? 0) + 1);
    }
  }

  const queue: string[] = [];
  for (const [id, d] of indeg.entries()) {
    if (d === 0) queue.push(id);
  }
  let visited = 0;
  while (queue.length > 0) {
    const cur = queue.shift();
    if (!cur) break;
    visited += 1;
    for (const nxt of adj.get(cur) ?? []) {
      const nextDeg = (indeg.get(nxt) ?? 0) - 1;
      indeg.set(nxt, nextDeg);
      if (nextDeg === 0) queue.push(nxt);
    }
  }
  if (visited !== byId.size) {
    errors.push({
      severity: 'error',
      code: 'cycle',
      message: 'Forward workflow graph contains a cycle outside fail/review retry branches',
    });
  }
  if (byId.size > 1) {
    for (const [id, node] of byId.entries()) {
      if ((degree.get(id) ?? 0) === 0) {
        warnings.push({
          severity: 'warning',
          code: 'disconnected_node',
          node_id: id,
          message: `Node "${node.title || id}" is disconnected`,
        });
      }
    }
  }

  return { valid: errors.length === 0, errors, warnings };
}
