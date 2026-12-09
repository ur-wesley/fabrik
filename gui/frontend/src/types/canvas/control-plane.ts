import type {
  CanvasACPSession,
  CanvasDelegatedTask,
  CanvasDelegateTranscriptResult,
  CanvasForwardedPrompt,
  CanvasProviderCapabilities,
  CanvasSessionDiffStat,
  CanvasShipCapabilities,
  CanvasShipCommitResult,
  CanvasShipMergeResult,
  CanvasShipPRResult,
  CanvasShipPushResult,
  CanvasSpawnBuildChatInput,
  CanvasSpawnBuildChatResult,
  CanvasStartDelegatedTaskInput,
  CanvasThreadWorktreeInfo,
  CanvasThreadWorktreeStatus,
} from './bindings';

/** Native capability matrix for one ACP provider (Wave 2 `capabilities.go`). */
export type ProviderCapabilities = CanvasProviderCapabilities;

/** Per-thread isolated git worktree descriptor. */
export type ThreadWorktreeInfo = CanvasThreadWorktreeInfo;

/** Live worktree state (branch, ahead/behind, dirty) for the ship/worktree menus. */
export type ThreadWorktreeStatus = CanvasThreadWorktreeStatus;

/** Repo/worktree/gh/dirty/branch state gating the ship menu. */
export type ShipCapabilities = CanvasShipCapabilities;

/** Result of `git_ship` commit from a chat thread. */
export type ShipCommitResult = CanvasShipCommitResult;

/** Result of `git_ship` push from a chat thread. */
export type ShipPushResult = CanvasShipPushResult;

/** Result of opening a GitHub PR from a chat thread. */
export type ShipPRResult = CanvasShipPRResult;

/** Result of merging a thread worktree into its base branch. */
export type ShipMergeResult = CanvasShipMergeResult;

/** Tracked async child thread spawned from a parent chat thread. */
export type DelegatedTask = CanvasDelegatedTask;

/** Create-time delegation fields for `thread_delegate`. */
export type StartDelegatedTaskInput = CanvasStartDelegatedTaskInput;

/** Inline build/verify spawn input (`SpawnBuildChat`). */
export type SpawnBuildChatInput = CanvasSpawnBuildChatInput;

/** Inline build/verify spawn result. */
export type SpawnBuildChatResult = CanvasSpawnBuildChatResult;

/** Per-session git diff stat. */
export type SessionDiffStat = CanvasSessionDiffStat;

/** Pending child/job question or permission forwarded into a parent thread. */
export type ForwardedPrompt = CanvasForwardedPrompt;

/** Bounded child-session transcript read. */
export type DelegateTranscriptResult = CanvasDelegateTranscriptResult;

/** Control-plane fields persisted on `canvas_acp_sessions` (migration 029). */
export interface ChatSessionControlPlane {
  readonly worktree_path: string;
  readonly worktree_branch: string;
  readonly base_branch: string;
  readonly auto_continue: boolean;
  readonly auto_continue_count: number;
}

function textField(
  session: CanvasACPSession,
  key: 'worktree_path' | 'worktree_branch' | 'base_branch',
): string {
  const value: unknown = session[key];
  return typeof value === 'string' ? value : '';
}

/** Reads the thread's isolated worktree path (`''` when the thread shares the board repo). */
export function sessionWorktreePath(session: CanvasACPSession | null | undefined): string {
  if (session === null || session === undefined) {
    return '';
  }
  return textField(session, 'worktree_path');
}

/** Reads the thread's worktree branch (`''` when unset). */
export function sessionWorktreeBranch(session: CanvasACPSession | null | undefined): string {
  if (session === null || session === undefined) {
    return '';
  }
  return textField(session, 'worktree_branch');
}

/** Reads the thread's base branch (`''` when unset). */
export function sessionBaseBranch(session: CanvasACPSession | null | undefined): string {
  if (session === null || session === undefined) {
    return '';
  }
  return textField(session, 'base_branch');
}

/** True when the session opts into automatic continuation wakes (default on). */
export function sessionAutoContinue(session: CanvasACPSession | null | undefined): boolean {
  if (session === null || session === undefined) {
    return true;
  }
  const value: unknown = session.auto_continue;
  return typeof value === 'boolean' ? value : true;
}

/** Consecutive auto-continuations without a human message (circuit breaker caps at 3). */
export function sessionAutoContinueCount(session: CanvasACPSession | null | undefined): number {
  if (session === null || session === undefined) {
    return 0;
  }
  const value: unknown = session.auto_continue_count;
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

/** True when the thread runs inside an isolated worktree instead of the board repo. */
export function sessionIsIsolated(session: CanvasACPSession | null | undefined): boolean {
  return sessionWorktreePath(session) !== '';
}

// Wave 3 control-plane Wails event names live alongside the canvas event constants
// in `./events` (`CANVAS_EVENT_CANVAS_CHANGED`, `CANVAS_EVENT_CHAT_CONTINUATION`,
// `CANVAS_EVENT_CHAT_PROMPT_FORWARDED`, `CANVAS_EVENT_DELEGATE_UPDATED`).
export {
  CANVAS_EVENT_CANVAS_CHANGED as CANVAS_EVENT_BOARD_CHANGED,
  CANVAS_EVENT_CHAT_CONTINUATION,
  CANVAS_EVENT_CHAT_PROMPT_FORWARDED,
  CANVAS_EVENT_DELEGATE_UPDATED,
} from './events';

/** Outbox change batch for one board (`canvas_changes` tail). */
export interface CanvasBoardChangedEvent {
  readonly board_id: string;
  readonly seq: number;
  readonly entity: string;
  readonly entity_id: string;
  readonly op: string;
  readonly at: string;
}

/** Idempotent auto-continue wake for one chat thread. */
export interface CanvasChatContinuationEvent {
  readonly session_id: string;
  readonly board_id: string;
  readonly run_id?: string;
  readonly generation?: number;
  readonly summary?: string;
  readonly source?: string;
}

/** Child/job question or permission forwarded into the parent chat thread. */
export interface CanvasChatPromptForwardedEvent {
  readonly session_id: string;
  readonly board_id: string;
  readonly prompt: ForwardedPrompt;
}

/** Async delegation lifecycle update for one parent thread. */
export interface CanvasDelegateUpdatedEvent {
  readonly board_id: string;
  readonly parent_session_id: string;
  readonly task: DelegatedTask;
}
