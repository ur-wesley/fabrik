export type FlowMode = 'manual' | 'guided' | 'autopilot';

export interface FlowNodePosition {
  readonly x: number;
  readonly y: number;
}

export interface FlowNode {
  readonly id: string;
  readonly kind: string;
  readonly title: string;
  readonly description?: string;
  readonly position: FlowNodePosition;
  readonly config?: Record<string, unknown>;
  readonly provider?: string;
  readonly skills?: readonly string[];
  readonly if?: string;
  readonly env?: Readonly<Record<string, string>>;
  readonly working_directory?: string;
  readonly timeout_sec?: number;
  readonly continue_on_error?: boolean;
}

export interface FlowEdge {
  readonly id: string;
  readonly from: string;
  readonly from_port: string;
  readonly to: string;
  readonly to_port: string;
}

export interface FlowConcurrency {
  readonly group: string;
  readonly mode: string;
}

export interface ManualInputSpec {
  readonly name: string;
  readonly label?: string;
  readonly type?: string;
  readonly default?: string | number | boolean;
  readonly required?: boolean;
  readonly options?: readonly string[];
  readonly description?: string;
}

export interface FlowDefinition {
  readonly id: string;
  readonly slug: string;
  readonly title: string;
  readonly description: string;
  readonly category?: string;
  readonly enabled?: boolean;
  readonly env?: Readonly<Record<string, string>>;
  readonly concurrency?: FlowConcurrency | null;
  readonly timeout_sec?: number;
  readonly nodes: readonly FlowNode[];
  readonly edges: readonly FlowEdge[];
}

export interface CatalogAgent {
  readonly id: string;
  readonly title: string;
  readonly category: string;
  readonly execution_lane: string;
  readonly description: string;
  readonly icon: string;
}

export interface CatalogSkill {
  readonly id: string;
  readonly title: string;
  readonly source: string;
  readonly summary: string;
}

export interface CatalogNativeTool {
  readonly kind: string;
  readonly title: string;
  readonly description: string;
  readonly icon: string;
}

export interface CatalogPreset {
  readonly slug: string;
  readonly title: string;
  readonly description: string;
  readonly category?: string;
}

export interface WorkflowRecord {
  readonly id: string;
  readonly slug: string;
  readonly title: string;
  readonly description: string;
  readonly scope: string;
  readonly enabled?: boolean;
  readonly definition_json: string;
}

export interface WorkflowRunRecord {
  readonly id: string;
  readonly workflow_id: string;
  readonly repo_path: string;
  readonly trigger_kind: string;
  readonly trigger_ref: string;
  readonly status: string;
  readonly current_node_id: string;
  readonly inputs_json?: string;
  readonly trigger_payload_json?: string;
  readonly started_at?: string;
  readonly finished_at?: string;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface WorkflowStepRunRecord {
  readonly id: string;
  readonly run_id: string;
  readonly node_id: string;
  readonly node_kind: string;
  readonly title: string;
  readonly status: string;
  readonly attempt: number;
  readonly output_json: string;
  readonly error_text: string;
  readonly started_at?: string;
  readonly finished_at?: string;
}

export type WorkflowStepStatus =
  | 'pending'
  | 'running'
  | 'passed'
  | 'failed'
  | 'waiting_human'
  | 'skipped';

export interface WorkflowStepOutput {
  readonly node_id: string;
  readonly kind: string;
  readonly status: string;
  readonly port?: string;
  readonly payload?: unknown;
  readonly stdout?: string;
  readonly stderr?: string;
  readonly exit_code?: number;
  readonly error?: string;
  readonly attempt?: number;
  readonly duration_ms?: number;
  readonly started_at?: string;
  readonly finished_at?: string;
}

export interface WorkflowEventPayload {
  readonly run_id: string;
  readonly repo_path?: string;
  readonly node_id: string;
  readonly node_kind: string;
  readonly title?: string;
  readonly status: WorkflowStepStatus;
  readonly attempt?: number;
  readonly duration_ms?: number;
  readonly message?: string;
  readonly output?: WorkflowStepOutput;
}

export const FLOW_EVENT_SANDBOX_EXEC = 'canvas-workflow-sandbox-exec';
export const FLOW_EVENT_UPDATED = 'canvas-workflow-updated';
export const FLOW_EVENT_STEP_STREAM = 'canvas-workflow-step-stream';
export const FLOW_EVENT_STEP_LOG = 'canvas-workflow-step-log';
export const FLOW_EVENT_TRIGGER_STATUS = 'canvas-workflow-trigger-status';
export const FLOW_EVENT_TRIGGER_FIRED = 'canvas-workflow-trigger-fired';

export interface WorkflowLogChunkPayload {
  readonly run_id: string;
  readonly node_id: string;
  readonly stream: string;
  readonly chunk: string;
  readonly timestamp: string;
}

export interface WorkflowTriggerEventItem {
  readonly id: string;
  readonly workflow_id: string;
  readonly workflow_slug: string;
  readonly repo_path: string;
  readonly trigger_kind: string;
  readonly event_name: string;
  readonly outcome: string;
  readonly reason: string;
  readonly run_id: string;
  readonly payload_json: string;
  readonly created_at: string;
}

export interface ArmedTriggerSummary {
  readonly workflow_id: string;
  readonly workflow_slug: string;
  readonly workflow_name: string;
  readonly node_id: string;
  readonly kind: string;
  readonly repo_path: string;
  readonly summary: string;
  readonly next_run_at?: string;
}

export interface GitHookEntryInfo {
  readonly event: string;
  readonly installed: boolean;
  readonly blocking: boolean;
  readonly workflows?: readonly string[] | null;
}

export interface GitHooksStatusInfo {
  readonly repo_path: string;
  readonly hooks_dir: string;
  readonly hooks: readonly GitHookEntryInfo[] | null;
  readonly all_synced: boolean;
}

export interface FlowTriggerStatusInfo {
  readonly running: boolean;
  readonly host: string;
  readonly port: number;
  readonly webhook_base_url?: string;
  readonly armed_count: number;
  readonly armed_triggers: readonly ArmedTriggerSummary[] | null;
  readonly git_hooks: GitHooksStatusInfo;
}

export interface FlowValidationIssue {
  readonly severity: 'error' | 'warning';
  readonly code: string;
  readonly node_id?: string;
  readonly edge_id?: string;
  readonly message: string;
}

export interface FlowValidationReport {
  readonly valid: boolean;
  readonly errors: readonly FlowValidationIssue[];
  readonly warnings: readonly FlowValidationIssue[];
}

export interface NodePorts {
  readonly inputs: readonly string[];
  readonly outputs: readonly string[];
}

export function portsForKind(kind: string): NodePorts {
  const inputs = kind.startsWith('trigger.') ? [] : ['in'];
  switch (kind) {
    case 'control.quality_gate':
      return { inputs, outputs: ['pass', 'fail'] };
    case 'control.human_cta':
      return { inputs, outputs: ['approve', 'review'] };
    case 'control.condition':
      return { inputs, outputs: ['true', 'false'] };
    default:
      return { inputs, outputs: ['out'] };
  }
}
