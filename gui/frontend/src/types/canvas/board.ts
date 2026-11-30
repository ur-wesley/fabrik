import type {
  CanvasBoard as CanvasBoardShape,
  CanvasProject as CanvasProjectShape,
} from './bindings';

export type CanvasSub = 'projects' | 'viewport' | 'chat' | 'decide' | 'promote' | 'acp' | 'gantt';

export interface CanvasDeepLink {
  readonly sub: CanvasSub;
  readonly projectId: string | null;
  readonly boardId: string | null;
  readonly branchId: string | null;
  readonly thoughtId: string | null;
  readonly sessionId: string | null;
}

export type CanvasNavPatch = Partial<CanvasDeepLink>;

export function emptyCanvasLink(): CanvasDeepLink {
  return {
    sub: 'projects',
    projectId: null,
    boardId: null,
    branchId: null,
    thoughtId: null,
    sessionId: null,
  };
}

export function isVirtualProject(project: Pick<CanvasProjectShape, 'repo_path'>): boolean {
  const repo = project.repo_path ?? null;
  if (repo === null) {
    return true;
  }
  return repo.trim() === '';
}

export function canvasProjectLabel(project: CanvasProjectShape): string {
  if (project.title === '') {
    return project.id;
  }
  return project.title;
}

export function canvasBoardLabel(board: CanvasBoardShape): string {
  if (board.title === '') {
    return board.id;
  }
  return board.title;
}

export type LoopCardType =
  | 'root'
  | 'thread'
  | 'discuss'
  | 'task'
  | 'build'
  | 'spec'
  | 'verify'
  | 'context'
  | 'constraint'
  | 'note';

export type LegacyCardType = 'idea' | 'decision' | 'feature' | 'todo-draft';

export type CardType = LoopCardType | LegacyCardType;

export const LOOP_CARD_TYPES: readonly LoopCardType[] = [
  'root',
  'thread',
  'discuss',
  'task',
  'build',
  'spec',
  'verify',
  'context',
  'constraint',
  'note',
] as const;

export const LEGACY_CARD_TYPES: readonly LegacyCardType[] = [
  'idea',
  'decision',
  'feature',
  'todo-draft',
] as const;

export const ALL_CARD_TYPES: readonly CardType[] = [
  ...LOOP_CARD_TYPES,
  ...LEGACY_CARD_TYPES,
] as const;

export function isLoopCardType(value: string): value is LoopCardType {
  return (LOOP_CARD_TYPES as readonly string[]).includes(value);
}

export function isCardType(value: string): value is CardType {
  return (ALL_CARD_TYPES as readonly string[]).includes(value);
}

export function normalizeCardType(value: string): CardType {
  const v = value.trim().toLowerCase();
  if (isCardType(v)) {
    return v;
  }
  return 'note';
}

export type OutcomeStatus = 'pending' | 'rolled_up' | 'discarded';

export interface Outcome {
  readonly id: string;
  readonly board_id: string;
  readonly thought_id: string | null;
  readonly session_id: string | null;
  readonly summary: string;
  readonly status: string;
  readonly target_thought_id: string | null;
  readonly mem_obs_id: string | null;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface OutcomeInput {
  readonly ThoughtID: string;
  readonly SessionID: string;
  readonly Summary: string;
  readonly Status: string;
  readonly TargetThoughtID: string;
  readonly MemObsID: string;
}

export const OUTCOME_STATUSES: readonly OutcomeStatus[] = [
  'pending',
  'rolled_up',
  'discarded',
] as const;

export function emptyOutcomeInput(): OutcomeInput {
  return {
    ThoughtID: '',
    SessionID: '',
    Summary: '',
    Status: 'pending',
    TargetThoughtID: '',
    MemObsID: '',
  };
}

export function isOutcomeStatus(value: string): value is OutcomeStatus {
  return value === 'pending' || value === 'rolled_up' || value === 'discarded';
}

export function isPendingOutcome(item: Pick<Outcome, 'status'>): boolean {
  return item.status === 'pending';
}

export type RollupEdgeKind = 'rollup' | 'context';

export interface RollupEdge {
  readonly id: string;
  readonly from_id: string;
  readonly to_id: string;
  readonly kind: RollupEdgeKind;
}

export function isRollupEdgeKind(value: string): value is RollupEdgeKind {
  return value === 'rollup' || value === 'context';
}

export interface GraphDeepLink {
  readonly nodeId: string | null;
  readonly sessionId: string | null;
  readonly dropOpen: boolean;
}

export function emptyGraphLink(): GraphDeepLink {
  return { nodeId: null, sessionId: null, dropOpen: false };
}

export function parseGraphLink(params: {
  readonly get: (key: string) => string | null;
}): GraphDeepLink {
  const nodeRaw = params.get('nodeId');
  const sessionRaw = params.get('sessionId');
  const dropRaw = params.get('drop');
  return {
    nodeId: nodeRaw !== null && nodeRaw.trim() !== '' ? nodeRaw : null,
    sessionId: sessionRaw !== null && sessionRaw.trim() !== '' ? sessionRaw : null,
    dropOpen: dropRaw === '1' || dropRaw === 'open' || dropRaw === 'true',
  };
}

export interface CanvasProjectFile {
  readonly path: string;
  readonly dir: string;
  readonly name: string;
}
