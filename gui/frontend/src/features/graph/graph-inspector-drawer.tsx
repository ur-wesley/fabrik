import { Show, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { RollupPreviewContent } from '../../components/graph/rollup-preview-modal';
import { RichMarkdown } from '../../components/markdown';
import { Sidebar } from '../../components/layout/sidebar';
import { IconButton } from '../../components/ui/icon-button';
import {
  DEFAULT_SPLIT_WIDTHS,
  SPLIT_MAX_WIDTH,
  SPLIT_MIN_WIDTH,
  splitPaneKey,
} from '../../core/constants';
import { cn } from '../../lib/utils';
import type {
  CanvasACPSession,
  CanvasChatAgentId,
  CanvasEdge,
  CanvasThought,
} from '../../types/canvas';
import { normalizeCardType } from '../../types/canvas';
import { DecisionGatePanel } from './decision-gate-panel';
import { ContextFileRefsEditor } from './context-file-refs-editor';
import { InspectorHeaderActions } from './inspector-header-actions';
import { InspectorPostBuildCard } from './inspector-post-build-card';
import { InspectorRelatedSections } from './inspector-sections';
import { TaskSplitPanel } from './task-split-panel';
import { ThoughtEditorFormPanel } from './thought-editor-form';
import { emitGraphChanged, useNodeInspector } from './use-node-inspector';
import { PaneHeader } from '../../components/ui/pane-header';
import { EmptyState } from '../../components/ui/empty-state';
import type { ThoughtThreadSummary } from './graph-build-links';
import type { SwarmTarget } from './graph-swarm-links';

export interface NodeInspectorBodyProps {
  readonly thought: CanvasThought;
  readonly boardId: string;
  readonly repoPath: string;
  readonly sessionId?: string | null;
  readonly sessions?: readonly CanvasACPSession[];
  readonly threadSummary?: ThoughtThreadSummary;
  readonly jobs?: readonly CanvasQueueJob[];
  readonly targetThoughtId?: string | null;
  readonly edges?: readonly CanvasEdge[];
  readonly thoughtsById?: ReadonlyMap<string, CanvasThought>;
  readonly splitOpen?: boolean;
  readonly hasChildren?: boolean;
  readonly isFolded?: boolean;
  readonly foldedCount?: number;
  readonly onSplitOpenChange?: (open: boolean) => void;
  readonly onOpenChat?: (
    thoughtId: string,
    opts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly seedPrompt?: string;
    },
  ) => void;
  readonly onSpinDiscuss?: (thoughtId: string) => void;
  readonly onConvertKind?: (thoughtId: string, nextKind: string) => void | Promise<void>;
  readonly onMaterialize?: (thoughtId: string) => void;
  readonly onEnqueue?: (thoughtId: string) => void;
  readonly onVerify?: (thoughtId: string) => void;
  readonly onInspectDiff?: (job: CanvasQueueJob) => void;
  readonly onAddFollowUp?: (thoughtId: string) => void;
  readonly onDebugFailed?: (thoughtId: string) => void;
  readonly onToggleFold?: (thoughtId: string) => void;
  readonly onArchive?: (
    thoughtId: string,
    opts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThreadSession?: (sessionId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenGantt?: (thoughtId: string) => void;
  readonly onDelete?: (thoughtId: string) => void;
  readonly onUpdateThought?: (id: string, title: string, body: string) => void | Promise<void>;
  readonly onDeleteEdge?: (edgeId: string) => void | Promise<void>;
  readonly onSelectThought?: (id: string) => void;
  readonly onBoardMutated?: () => void;
  readonly onAfterTaskSplit?: () => void | Promise<void>;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onRunWithSwarm?: (thoughtId: string, agentRef: string) => void;
}

export interface GraphInspectorDrawerProps {
  readonly thought: CanvasThought | null;
  readonly boardId: string;
  readonly repoPath: string;
  readonly sessionId?: string | null;
  readonly sessions?: readonly CanvasACPSession[];
  readonly targetThoughtId?: string | null;
  readonly edges?: readonly CanvasEdge[];
  readonly thoughtsById?: ReadonlyMap<string, CanvasThought>;
  readonly class?: string;
  readonly onClose: () => void;
  readonly onEnqueue?: (thoughtId: string) => void;
  readonly onPromote?: (thoughtId: string) => void;
  readonly onDelete?: (thoughtId: string) => void;
  readonly onUpdateThought?: (id: string, title: string, body: string) => void | Promise<void>;
  readonly onDeleteEdge?: (edgeId: string) => void | Promise<void>;
}

export function NodeInspectorBody(props: NodeInspectorBodyProps): JSX.Element {
  const [local] = splitProps(props, [
    'thought',
    'boardId',
    'repoPath',
    'sessionId',
    'sessions',
    'threadSummary',
    'jobs',
    'targetThoughtId',
    'edges',
    'thoughtsById',
    'splitOpen',
    'hasChildren',
    'isFolded',
    'foldedCount',
    'onSplitOpenChange',
    'onOpenChat',
    'onSpinDiscuss',
    'onConvertKind',
    'onMaterialize',
    'onEnqueue',
    'onVerify',
    'onInspectDiff',
    'onAddFollowUp',
    'onDebugFailed',
    'onToggleFold',
    'onArchive',
    'onOpenJob',
    'onOpenThreadSession',
    'onOpenIssue',
    'onOpenGantt',
    'onDelete',
    'onUpdateThought',
    'onDeleteEdge',
    'onSelectThought',
    'onBoardMutated',
    'onAfterTaskSplit',
    'swarmTargets',
    'onRunWithSwarm',
  ]);

  const vm = useNodeInspector({
    thought: () => local.thought,
    boardId: () => local.boardId,
    repoPath: () => local.repoPath,
    sessionId: () => local.sessionId,
    sessions: () => local.sessions,
    targetThoughtId: () => local.targetThoughtId,
    edges: () => local.edges,
    thoughtsById: () => local.thoughtsById,
    splitOpenProp: () => local.splitOpen,
    onSplitOpenChange: () => local.onSplitOpenChange,
    onUpdateThought: () => local.onUpdateThought,
    onDelete: () => local.onDelete,
  });

  const thought = (): CanvasThought => local.thought;

  return (
    <Show
      when={!vm.rollupOpen()}
      fallback={
        <div
          data-testid="rollup-preview-panel"
          tabIndex={-1}
          onKeyDown={(e) => {
            if (e.key === 'Escape' && !e.defaultPrevented) {
              e.stopPropagation();
              vm.setRollupOpen(false);
            }
          }}
          class="flex h-full min-h-0 flex-col overflow-hidden bg-base text-fg outline-none"
        >
          <RollupPreviewContent
            open={vm.rollupOpen()}
            onOpenChange={vm.setRollupOpen}
            transcript={vm.rollupTranscript()}
            outcome={vm.outcome()}
            onOutcomeChange={vm.setOutcome}
            saveToMemory={vm.saveMemory()}
            onSaveToMemoryChange={vm.setSaveMemory}
            isRollingUp={vm.rolling()}
            onRollup={() => {
              void vm.doRollup();
            }}
          />
        </div>
      }
    >
      <div class="flex h-full min-h-0 flex-col">
        <InspectorHeaderActions
          thought={thought()}
          kind={vm.kind()}
          editing={vm.editing()}
          confirming={vm.confirming()}
          linkedSessionCount={vm.linkedSessions().length}
          primarySessionId={vm.linkedSessions()[0]?.id ?? null}
          splitOpen={vm.isSplitOpen()}
          hasChildren={local.hasChildren}
          jobs={local.jobs}
          onConvertKind={local.onConvertKind}
          onToggleEdit={() => (vm.editing() ? vm.setEditing(false) : vm.startEdit())}
          onUpdateThought={local.onUpdateThought}
          onDelete={local.onDelete}
          onRequestDelete={vm.requestDelete}
          onOpenChat={local.onOpenChat}
          onSpinDiscuss={local.onSpinDiscuss}
          onToggleSplit={() => vm.setSplitOpen(!vm.isSplitOpen())}
          onOpenRollup={() => vm.setRollupOpen(true)}
          onMaterialize={local.onMaterialize}
          onEnqueue={local.onEnqueue}
          onOpenGantt={local.onOpenGantt}
          swarmTargets={local.swarmTargets}
          onRunWithSwarm={
            local.onRunWithSwarm === undefined
              ? undefined
              : (agentRef) => local.onRunWithSwarm?.(thought().id, agentRef)
          }
        />

        <div class="min-h-0 flex-1 overflow-y-auto p-3">
          <Show when={vm.isSplitOpen()}>
            <TaskSplitPanel
              thought={thought()}
              boardId={local.boardId}
              onClose={() => vm.setSplitOpen(false)}
              onCommitted={() => {
                void (async () => {
                  await Promise.resolve(local.onBoardMutated?.());
                  await local.onAfterTaskSplit?.();
                })();
              }}
              onRefineInChat={(thoughtId, seedPrompt) => {
                local.onOpenChat?.(thoughtId, { agent: 'architect', seedPrompt });
              }}
            />
          </Show>

          <Show when={vm.kind() === 'context'}>
            <ContextFileRefsEditor
              thought={thought()}
              repoPath={local.repoPath}
              onBoardMutated={local.onBoardMutated}
            />
          </Show>

          <Show when={vm.editing()}>
            <ThoughtEditorFormPanel
              initial={{
                title: thought().title,
                kind: normalizeCardType(thought().kind),
                body: thought().body,
              }}
              onCancel={() => vm.setEditing(false)}
              onSave={vm.saveEdit}
            />
          </Show>

          <Show when={!vm.editing() && thought().body.trim() !== ''}>
            <div class="graph-inspector-prose mb-3">
              <RichMarkdown source={thought().body} repoPath={local.repoPath} />
            </div>
          </Show>

          <Show when={!vm.editing() && thought().body.trim() === ''}>
            <EmptyState
              variant="compact"
              class="mb-3"
              title="No notes yet — click Edit or Start Chat to shape this node through ping-pong"
            />
          </Show>

          <Show
            when={
              local.onArchive !== undefined ||
              local.onToggleFold !== undefined ||
              local.onVerify !== undefined ||
              local.onInspectDiff !== undefined
            }
          >
            <InspectorPostBuildCard
              thought={thought()}
              jobs={local.jobs}
              hasChildren={local.hasChildren}
              isFolded={local.isFolded}
              foldedCount={local.foldedCount}
              closeIssuesOnArchive={vm.closeIssuesOnArchive()}
              onCloseIssuesOnArchiveChange={vm.setCloseIssuesOnArchive}
              archiveChatsOnArchive={vm.archiveChatsOnArchive()}
              onArchiveChatsOnArchiveChange={vm.setArchiveChatsOnArchive}
              onVerify={local.onVerify}
              onInspectDiff={local.onInspectDiff}
              onAddFollowUp={local.onAddFollowUp}
              onEnqueue={local.onEnqueue}
              onDebugFailed={local.onDebugFailed}
              onToggleFold={local.onToggleFold}
              onArchive={local.onArchive}
            />
          </Show>

          <Show
            when={
              vm.decision() !== null ||
              vm.kind() === 'decision' ||
              vm.kind() === 'discuss' ||
              vm.kind() === 'root'
            }
          >
            <DecisionGatePanel
              thought={thought()}
              boardId={local.boardId}
              decision={vm.decision()}
              defaultExpanded={vm.kind() === 'decision' || vm.decision() !== null}
              onDecisionChange={(next) => {
                vm.setDecision(next);
                emitGraphChanged();
              }}
              onDeleteDecision={vm.removeDecision}
            />
          </Show>

          <InspectorRelatedSections
            thoughtId={thought().id}
            issueId={thought().issue_id}
            issueStatus={vm.issueStatus()}
            issueTitle={vm.issueTitle()}
            issueAcceptance={vm.issueAcceptance()}
            jobs={local.jobs ?? []}
            threadSummary={local.threadSummary}
            linkedSessions={vm.linkedSessions()}
            nodeOutcomes={vm.nodeOutcomes()}
            hasEdges={local.edges !== undefined}
            incomingEdges={vm.incomingEdges()}
            outgoingEdges={vm.outgoingEdges()}
            edgePeerTitle={vm.edgePeerTitle}
            onOpenIssue={local.onOpenIssue}
            onOpenJob={local.onOpenJob}
            onOpenThreadSession={local.onOpenThreadSession}
            onOpenChat={local.onOpenChat}
            onRemoveOutcome={vm.removeOutcome}
            onSelectThought={local.onSelectThought}
            onDeleteEdge={local.onDeleteEdge}
          />
        </div>
      </div>
    </Show>
  );
}

export function GraphInspectorDrawer(props: GraphInspectorDrawerProps): JSX.Element {
  const [local] = splitProps(props, [
    'thought',
    'boardId',
    'repoPath',
    'sessionId',
    'sessions',
    'targetThoughtId',
    'edges',
    'thoughtsById',
    'class',
    'onClose',
    'onEnqueue',
    'onPromote',
    'onDelete',
    'onUpdateThought',
    'onDeleteEdge',
  ]);

  return (
    <Sidebar
      side="right"
      mode="docked"
      open={local.thought !== null}
      resizable
      defaultSize={DEFAULT_SPLIT_WIDTHS['graph-inspector'] ?? 480}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={SPLIT_MAX_WIDTH}
      storageKey={splitPaneKey('graph-inspector')}
      ariaLabel="Node inspector"
      class={cn('h-full bg-base', local.class)}
    >
      <div class="flex h-full min-h-0 w-full flex-col">
        <PaneHeader class="justify-between">
          <span class="text-label">Node</span>
          <IconButton icon="i-mdi-close" label="Close inspector" onClick={() => local.onClose()} />
        </PaneHeader>
        <Show when={local.thought}>
          {(item) => (
            <NodeInspectorBody
              thought={item()}
              boardId={local.boardId}
              repoPath={local.repoPath}
              sessionId={local.sessionId}
              sessions={local.sessions}
              targetThoughtId={local.targetThoughtId}
              edges={local.edges}
              thoughtsById={local.thoughtsById}
              onMaterialize={local.onPromote}
              onEnqueue={local.onEnqueue}
              onDelete={local.onDelete}
              onUpdateThought={local.onUpdateThought}
              onDeleteEdge={local.onDeleteEdge}
            />
          )}
        </Show>
      </div>
    </Sidebar>
  );
}
