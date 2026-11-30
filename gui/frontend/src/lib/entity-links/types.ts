import type { Screen } from '../../types/workspace';

export type AppEntityKind =
  | 'issue'
  | 'observation'
  | 'thought'
  | 'branch'
  | 'chat'
  | 'queue'
  | 'outcome'
  | 'drop'
  | 'symbol'
  | 'board'
  | 'project'
  | 'file'
  | 'edge'
  | 'agent';

export interface AppEntityRef {
  readonly kind: AppEntityKind;
  readonly id: string;
}

export interface EntityTextMatch {
  readonly start: number;
  readonly end: number;
  readonly ref: AppEntityRef;
}

const URI_SEGMENT_FOR_KIND: Record<AppEntityKind, string> = {
  issue: 'task',
  observation: 'memory',
  thought: 'thought',
  branch: 'branch',
  chat: 'session',
  queue: 'job',
  outcome: 'outcome',
  drop: 'drop',
  symbol: 'symbol',
  board: 'board',
  project: 'project',
  file: 'file',
  edge: 'edge',
  agent: 'agent',
};

export function entityRefKey(ref: AppEntityRef): string {
  return `${ref.kind}:${ref.id}`;
}

export function fabrikEntityHref(ref: AppEntityRef): string {
  const segment = URI_SEGMENT_FOR_KIND[ref.kind] ?? ref.kind;
  return `fabrik://${segment}/${encodeURIComponent(ref.id)}`;
}

const SCREEN_FOR_KIND: Readonly<Record<AppEntityKind, Screen>> = {
  issue: 'tasks',
  observation: 'memory',
  thought: 'graph',
  branch: 'graph',
  chat: 'chats',
  queue: 'tracker',
  outcome: 'next',
  drop: 'graph',
  symbol: 'lookup',
  board: 'graph',
  project: 'graph',
  file: 'graph',
  edge: 'graph',
  agent: 'graph',
};

const LABEL_FOR_KIND: Readonly<Record<AppEntityKind, string>> = {
  issue: 'Task',
  observation: 'Observation',
  thought: 'Card',
  branch: 'Branch',
  chat: 'Chat',
  queue: 'Queue job',
  outcome: 'Outcome',
  drop: 'Drop',
  symbol: 'Symbol',
  board: 'Board',
  project: 'Project',
  file: 'File',
  edge: 'Edge',
  agent: 'Agent',
};

export function screenForEntityKind(kind: AppEntityKind): Screen {
  return SCREEN_FOR_KIND[kind] ?? 'graph';
}

export function entityKindLabel(kind: AppEntityKind): string {
  return LABEL_FOR_KIND[kind] ?? 'Entity';
}
