import { splitProps, type JSX } from 'solid-js';
import { SectionLabel } from '../../../components/ui/section-label';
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
}

/**
 * Single flat scrollable `Info` inspector (Wave 4): window, artifacts, tools,
 * scope, links, plan and outline stacked with `SectionLabel` dividers.
 * Max 1 container level — no nested cards.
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
  ]);
  return (
    <div class="flex flex-col gap-4" data-testid="chat-context-info">
      <section aria-label="Context window" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Context</SectionLabel>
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
        />
      </section>
      <section aria-label="Scope" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Scope</SectionLabel>
        <ChatContextScope
          scopedThoughts={local.scopedThoughts}
          allThoughts={local.allThoughts}
          constraints={local.constraints}
          canEditScope={local.canEditScope}
          onUpdateScope={local.onUpdateScope}
          onOpenThought={local.onOpenThought}
        />
      </section>
      <section aria-label="Linked context" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Links</SectionLabel>
        <ChatContextLinks
          scopedThoughts={local.scopedThoughts}
          seedQuery={local.seedQuery}
          repoPath={local.repoPath}
        />
      </section>
      <section aria-label="Plan" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Plan</SectionLabel>
        <ChatContextPlan
          state={local.buildState}
          onOpenThought={local.onOpenThought}
          onOpenGantt={local.onOpenGantt}
          planArtifacts={local.planArtifacts}
          onOpenArtifact={local.onOpenArtifact}
          agentTodos={local.agentTodos}
          streaming={local.streaming}
        />
      </section>
      <section aria-label="Outline" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Outline</SectionLabel>
        <ChatContextOutline
          turns={local.outlineTurns}
          activeAnchorId={local.activeOutlineAnchorId}
          onJump={(anchorId) => local.onJumpToOutline?.(anchorId)}
        />
      </section>
      <section aria-label="Artifacts" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Artifacts</SectionLabel>
        <ChatContextArtifacts artifacts={local.artifacts} onOpenArtifact={local.onOpenArtifact} />
      </section>
      <section aria-label="Tools" class="flex flex-col gap-1.5">
        <SectionLabel as="h4">Tools</SectionLabel>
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
        />
      </section>
    </div>
  );
}
