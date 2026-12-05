import { type JSX } from 'solid-js';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { CanvasACPSession, CanvasChatMCPStatus } from '../../types/canvas';
import type { ChatThreadItem } from './chats-types';
import type {
  ChatLiveUsageSnapshot,
  ContextModelMeta,
} from './context-sidebar/chat-context-helpers';
import { ChatContextSidebar } from './context-sidebar/chat-context-sidebar';

export interface ChatMiniContextProps {
  readonly boardId: string | null;
  readonly repoPath?: string | null;
  readonly sessionId: string | null;
  readonly thread: ChatThreadItem | null;
  readonly events?: readonly AgentStreamEvent[];
  readonly streaming?: boolean;
  readonly models?: readonly ContextModelMeta[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly draftToolsConfigJSON?: string;
  readonly onDraftToolsConfigChange?: (nextJSON: string) => void;
  readonly onMcpServersChange?: (servers: readonly CanvasChatMCPStatus[]) => void;
  readonly activeOutlineAnchorId?: string | null;
  readonly onJumpToOutline?: (anchorId: string) => void;
  readonly collapsed?: boolean;
  readonly onToggleCollapse?: () => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onInsertMention?: (filePath: string) => void;
  readonly onSessionCompacted?: () => void;
}

export function ChatMiniContext(props: ChatMiniContextProps): JSX.Element {
  return <ChatContextSidebar {...props} />;
}
