import { isPlainRecord, recordString } from '../lib/record-utils';
import type {
  FlowDefinition,
  FlowNode,
  FlowValidationIssue,
  FlowValidationReport,
  ManualInputSpec,
} from '../types/flow';
import { portsForKind } from '../types/flow';

export function extractManualInputs(def: FlowDefinition | null): readonly ManualInputSpec[] {
  if (!def) return [];
  const out: ManualInputSpec[] = [];
  for (const n of def.nodes) {
    if (n.kind !== 'trigger.manual' || !n.config) continue;
    const raw = n.config['inputs'];
    if (!Array.isArray(raw)) continue;
    for (const item of raw) {
      if (!isPlainRecord(item)) continue;
      const name = recordString(item, 'name').trim();
      if (!name) continue;
      const optsRaw = item['options'];
      const options = Array.isArray(optsRaw)
        ? optsRaw.filter((o): o is string => typeof o === 'string')
        : undefined;
      const defVal = item['default'];
      const typedDefault =
        typeof defVal === 'string' || typeof defVal === 'number' || typeof defVal === 'boolean'
          ? defVal
          : undefined;
      out.push({
        name,
        ...(typeof item['label'] === 'string' ? { label: item['label'] } : {}),
        ...(typeof item['type'] === 'string' ? { type: item['type'] } : {}),
        ...(typedDefault !== undefined ? { default: typedDefault } : {}),
        ...(item['required'] === true ? { required: true } : {}),
        ...(options && options.length > 0 ? { options } : {}),
        ...(typeof item['description'] === 'string' ? { description: item['description'] } : {}),
      });
    }
  }
  return out;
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
  if (node.kind === 'trigger.schedule' && !configStringField(node, 'cron')) {
    errors.push({
      severity: 'error',
      code: 'missing_cron',
      node_id: node.id,
      message: `Schedule trigger "${node.title || node.id}" requires a cron expression`,
    });
  }
  if (node.kind === 'trigger.manual' && Array.isArray(node.config?.inputs)) {
    const seen = new Set<string>();
    for (const item of node.config.inputs) {
      if (!isPlainRecord(item)) continue;
      const name = recordString(item, 'name').trim();
      if (!name) {
        errors.push({
          severity: 'error',
          code: 'missing_manual_input_name',
          node_id: node.id,
          message: `Manual trigger "${node.title || node.id}" has an input without a name`,
        });
        continue;
      }
      if (seen.has(name)) {
        errors.push({
          severity: 'error',
          code: 'duplicate_manual_input',
          node_id: node.id,
          message: `Manual trigger "${node.title || node.id}" has duplicate input "${name}"`,
        });
      }
      seen.add(name);
    }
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
