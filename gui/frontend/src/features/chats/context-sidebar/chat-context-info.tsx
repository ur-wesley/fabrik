import { Show, splitProps, type JSX } from 'solid-js';
import type {
  CanvasACPSession,
  CanvasChatMessage,
  CanvasChatMCPStatus,
  CanvasThought,
} from '../../../types/canvas';
import type { ChatTodoItem } from '../chat-todos';
import type { ThreadBuildState } from '../build-flow/build-flow-model';
import type { ContextArtifactItem } from './chat-artifacts-model';
import type { ChatOutlineTurn } from '../../../components/agent-stream/chat-outline';
import type { ChatLiveUsageSnapshot, ContextModelMeta } from './chat-context-helpers';
import { ChatContextArtifacts } from './chat-context-artifacts';
import { ChatTickets } from './chat-tickets';
import { ChatContextLinks } from './chat-context-links';
import { ChatContextOutline } from './chat-context-outline';
import { ChatContextPlan } from './chat-context-plan';
import { ChatContextScope } from './chat-context-scope';
import { ChatContextTools } from './chat-context-tools';
import { ChatContextWindow } from './chat-context-window';

export interface ChatContextInfoProps {
  readonly session: CanvasACPSession | null;
  readonly messages: readonly CanvasChatMessage[];
  readonly scopedThoughts: readonly CanvasThought[];
  readonly allThoughts: readonly CanvasThought[];
  readonly constraints: readonly CanvasThought[];
  readonly models?: readonly ContextModelMeta[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly filesCount: number;
  readonly toolEventsCount: number;
  readonly activeSkillsCount: number;
  readonly activeMCPCount: number;
  readonly estimatedPromptTokens: number;
  readonly messageCount: number;
  readonly onCompact?: () => void;
  readonly compacting?: boolean;
  readonly supportsNativeCompact?: boolean;
  readonly artifacts: readonly ContextArtifactItem[];
  readonly onOpenArtifact: (item: ContextArtifactItem) => void;
  readonly sessionId: string | null;
  readonly repoPath: string | null;
  readonly toolsConfigJSON: string;
  readonly refreshNonce?: number;
  readonly recheckNonce?: number;
  readonly onDraftToolsConfigChange?: (nextJSON: string) => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
  readonly onMcpServersChange?: (servers: readonly CanvasChatMCPStatus[]) => void;
  readonly onSummaryChange?: (summary: {
    readonly activeSkills: number;
    readonly activeMCP: number;
    readonly overrideCount: number;
  }) => void;
  readonly canEditScope: boolean;
  readonly onUpdateScope: (nextIds: readonly string[]) => void;
  readonly onOpenThought: (thoughtId: string) => void;
  readonly seedQuery: string;
  readonly buildState: ThreadBuildState;
  readonly onOpenGantt: () => void;
  readonly planArtifacts: readonly ContextArtifactItem[];
  readonly agentTodos: readonly ChatTodoItem[];
  readonly streaming?: boolean;
  readonly outlineTurns: readonly ChatOutlineTurn[];
  readonly activeOutlineAnchorId?: string | null;
  readonly onJumpToOutline?: (anchorId: string) => void;
  /** T3 chat frame mode: hide the scope picker and tools that need the classic composer. */
  readonly t3Mode?: boolean;
}

/**
 * Single flat scrollable `Info` inspector in three tiers: the always-visible
 * session window, the thread's own state (outline, plan, artifacts), then
 * scope, links and tools. Every child owns exactly one header, so no section
 * label is repeated here.
 */
export function ChatContextInfo(props: ChatContextInfoProps): JSX.Element {
  const [local] = splitProps(props, [
    'session',
    'messages',
    'scopedThoughts',
    'allThoughts',
    'constraints',
    'models',
    'liveUsage',
    'filesCount',
    'toolEventsCount',
    'activeSkillsCount',
    'activeMCPCount',
    'estimatedPromptTokens',
    'messageCount',
    'onCompact',
    'compacting',
    'supportsNativeCompact',
    'artifacts',
    'onOpenArtifact',
    'sessionId',
    'repoPath',
    'toolsConfigJSON',
    'refreshNonce',
    'recheckNonce',
    'onDraftToolsConfigChange',
    'onSessionUpdated',
    'onMcpServersChange',
    'onSummaryChange',
    'canEditScope',
    'onUpdateScope',
    'onOpenThought',
    'seedQuery',
    'buildState',
    'onOpenGantt',
    'planArtifacts',
    'agentTodos',
    'streaming',
    'outlineTurns',
    'activeOutlineAnchorId',
    'onJumpToOutline',
    't3Mode',
  ]);
  return (
    <div class="flex flex-col gap-4" data-testid="chat-context-info">
      <ChatContextWindow
        session={local.session}
        messages={local.messages}
        scopedThoughts={local.scopedThoughts}
        constraints={local.constraints}
        models={local.models}
        liveUsage={local.liveUsage}
        filesCount={local.filesCount}
        toolEventsCount={local.toolEventsCount}
        activeSkillsCount={local.activeSkillsCount}
        activeMCPCount={local.activeMCPCount}
        estimatedPromptTokens={local.estimatedPromptTokens}
        messageCount={local.messageCount}
        onCompact={local.onCompact}
        compacting={local.compacting}
        supportsNativeCompact={local.supportsNativeCompact}
      />

      <div class="flex flex-col gap-3" data-testid="chat-context-active-group">
        <ChatContextOutline
          turns={local.outlineTurns}
          activeAnchorId={local.activeOutlineAnchorId}
          onJump={(anchorId) => local.onJumpToOutline?.(anchorId)}
        />
        <ChatTickets
          sessionId={local.sessionId}
          repo={local.repoPath}
          config={local.toolsConfigJSON}
          messages={local.messages}
          readOnly={local.session?.access_mode === 'read-only'}
          onUpdated={local.onSessionUpdated}
        />
        <ChatContextPlan
          state={local.buildState}
          onOpenThought={local.onOpenThought}
          onOpenGantt={local.onOpenGantt}
          planArtifacts={local.planArtifacts}
          onOpenArtifact={local.onOpenArtifact}
          agentTodos={local.agentTodos}
          streaming={local.streaming}
        />
        <ChatContextArtifacts artifacts={local.artifacts} onOpenArtifact={local.onOpenArtifact} />
      </div>

      <div
        class="flex flex-col gap-3 border-t border-line-subtle pt-3"
        data-testid="chat-context-config-group"
      >
        <Show when={local.t3Mode !== true}>
          <ChatContextScope
            scopedThoughts={local.scopedThoughts}
            allThoughts={local.allThoughts}
            constraints={local.constraints}
            canEditScope={local.canEditScope}
            onUpdateScope={local.onUpdateScope}
            onOpenThought={local.onOpenThought}
          />
        </Show>
        <ChatContextLinks
          scopedThoughts={local.scopedThoughts}
          seedQuery={local.seedQuery}
          repoPath={local.repoPath}
        />
        <ChatContextTools
          sessionId={local.sessionId}
          repoPath={local.repoPath}
          toolsConfigJSON={local.toolsConfigJSON}
          refreshNonce={local.refreshNonce}
          recheckNonce={local.recheckNonce}
          onDraftToolsConfigChange={local.onDraftToolsConfigChange}
          onSessionUpdated={local.onSessionUpdated}
          onMcpServersChange={local.onMcpServersChange}
          onSummaryChange={local.onSummaryChange}
          t3Mode={local.t3Mode}
        />
      </div>
    </div>
  );
}
