import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { CanvasACPSession, CanvasAccessMode, CanvasChatAgentId } from '../../types/canvas';
import type { ChatAttachment } from './chat-attachments';
import type { ChatCenterModel, ChatCenterStateStore } from './use-chat-center-state';
import type { ChatLiveUsageSnapshot } from './context-sidebar/chat-context-helpers';

/** What `useChatStream` needs from its host pane. */
export interface UseChatStreamOptions {
  readonly state: ChatCenterStateStore;
  readonly boardId: () => string | null;
  readonly repoPath: () => string | null | undefined;
  readonly thoughtId: () => string | null | undefined;
  readonly sessionId: () => string | null;
  readonly sessionTitle: () => string | null | undefined;
  /** The screen hosting the pane; anything but `'chats'` is hidden and does no background work. */
  readonly screen?: () => string;
  readonly scopeThoughtIds: () => readonly string[] | undefined;
  readonly initialAgent: () => CanvasChatAgentId | undefined;
  readonly draftToolsConfigJSON?: () => string;
  readonly onClearDraftTools?: () => void;
  readonly onSessionCreated: (boardId: string, session: CanvasACPSession) => void;
  readonly onSessionUpdated?: () => ((session: CanvasACPSession) => void) | undefined;
  readonly onAutoTitle: () => ((sessionId: string, title: string) => void) | undefined;
  readonly onBoardMutated: () => (() => void) | undefined;
  readonly onEventsSnapshot: () =>
    | ((sessionId: string | null, events: readonly AgentStreamEvent[], streaming: boolean) => void)
    | undefined;
  readonly onLiveUsageSnapshot?: () =>
    | ((sessionId: string | null, usage: ChatLiveUsageSnapshot | null) => void)
    | undefined;
  readonly onModelsSnapshot?: () => ((models: readonly ChatCenterModel[]) => void) | undefined;
  readonly onThinkingChange: (next: string) => Promise<void>;
  readonly onAgentChange: (next: CanvasChatAgentId) => Promise<void>;
  readonly onAccessModeChange?: (next: CanvasAccessMode) => Promise<void>;
  /** True when a brand-new thread should start inside an isolated git worktree. */
  readonly worktreeNewThread?: () => boolean;
  /**
   * Where a send goes while a turn is running: the message queue. Absent, the composer keeps today's behaviour and a
   * send during a running turn is dropped. Resolves `true` only when the message really was queued, so the caller can
   * leave the composer untouched on failure.
   */
  readonly onQueueWhileSending?: (
    text: string,
    attachments: readonly ChatAttachment[],
  ) => Promise<boolean>;
  /**
   * Where a send goes when the user asks to steer the running turn instead of queueing behind it. Absent, the send
   * falls back to the queue callback.
   */
  readonly onSteerWhileSending?: (
    text: string,
    attachments: readonly ChatAttachment[],
  ) => Promise<boolean>;
}
