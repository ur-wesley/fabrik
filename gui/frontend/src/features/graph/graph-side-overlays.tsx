import { Show, Suspense, lazy, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { RollupTranscriptEntry } from '../../components/graph/rollup-preview-modal';
import type { NewRootForm } from '../../schemas/forms';
import type {
  CanvasACPSession,
  CanvasChatAgentId,
  CanvasEdge,
  CanvasThought,
} from '../../types/canvas';
import {
  savePersistedChatTabs,
  type CanvasChatTab,
  type CanvasSidePanelTabId,
} from './canvas-chat-tabs';
import type { WorldPos } from './node-geometry-store';
import type { ThoughtThreadSummary } from './graph-build-links';
import type { BoardSwarmOverview, SwarmTarget } from './graph-swarm-links';

// Every overlay here is heavy and closed most of the time: `ghostty-web` and the chat pane
// ride with CanvasSidePanel, `@pierre/diffs` with the diff panel, `@tanstack/solid-form`
// with the root and rollup forms. None of them belong in the `/graph` shell chunk.
const LazyCanvasSidePanel = lazy(() =>
  import('./canvas-side-panel').then((m) => ({ default: m.CanvasSidePanel })),
);
const LazyNewRootPanel = lazy(() =>
  import('./new-root-dialog').then((m) => ({ default: m.NewRootPanel })),
);
const LazyRollupPreviewPanel = lazy(() =>
  import('../../components/graph/rollup-preview-modal').then((m) => ({
    default: m.RollupPreviewPanel,
  })),
);
const LazyDiffReviewPanel = lazy(() =>
  import('../../components/diff-inspector/diff-fullscreen-dialog').then((m) => ({
    default: m.DiffReviewPanel,
  })),
);

export interface GraphSideOverlaysProps {
  readonly boardId: string;
  readonly repoPath: string;
  readonly selectedThought: CanvasThought | null;
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly edges: readonly CanvasEdge[];
  readonly sessions: readonly CanvasACPSession[];
  readonly threadSummaries?: ReadonlyMap<string, ThoughtThreadSummary>;
  readonly selectedJobs: readonly CanvasQueueJob[];
  readonly chatTabs: readonly CanvasChatTab[];
  readonly activeTabId: CanvasSidePanelTabId;
  readonly splitOpen: boolean;
  readonly hasChildren: boolean;
  readonly foldedCount: number;
  readonly boardSwarmOverview?: BoardSwarmOverview;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly swarmFocusId?: string | null;
  readonly onFocusSwarmThought?: (thoughtId: string) => void;
  readonly onOpenSwarmThread?: (sessionId: string, thoughtId?: string) => void;
  readonly onRunWithSwarm?: (thoughtId: string, agentRef: string) => void;
  readonly onClearSwarmFocus?: () => void;
  readonly rollupId: string | null;
  readonly rollupTranscript: readonly RollupTranscriptEntry[];
  readonly rollupText: string;
  readonly rollupMemory: boolean;
  readonly rolling: boolean;
  readonly diffJob: CanvasQueueJob | null;
  readonly rootOpen: boolean;
  readonly newRootPos: WorldPos | null;
  readonly newRootKind?: NewRootForm['kind'];
  readonly pan: WorldPos;
  readonly zoom: number;
  readonly onSetActiveTab: (tabId: CanvasSidePanelTabId) => void;
  readonly onSetChatTabs: (tabs: readonly CanvasChatTab[]) => void;
  readonly onCloseTab: (tabId: string) => void;
  readonly onReopenTab?: () => void;
  readonly onOpenChatForThoughts: (
    thoughtIds: readonly string[],
    opts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly seedPrompt?: string;
    },
  ) => void;
  readonly onOpenBoardChat: () => void;
  readonly onSessionCreated: (tabId: string, board: string, session: CanvasACPSession) => void;
  readonly onAutoTitle: (tabId: string, title: string) => void;
  readonly onPopOutChat: (sessionId: string) => void;
  readonly onSplitOpenChange: (open: boolean) => void;
  readonly onSelectSingle: (id: string | null) => void;
  readonly onSpawnChild: (parentId: string, kind: string) => void;
  readonly onConvertKind: (id: string, kind: string) => Promise<void>;
  readonly onMaterialize: (id: string) => void;
  readonly onEnqueue: (id: string) => void;
  readonly onVerify: (id: string) => void;
  readonly onInspectDiff: (job: CanvasQueueJob | null) => void;
  readonly onDebugFailed: (thoughtId: string) => void;
  readonly onToggleFold: (id: string) => void;
  readonly onArchive: (
    id: string,
    opts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ) => void;
  readonly onOpenJob: (jobId: string) => void;
  readonly onOpenThreadSession?: (sessionId: string) => void;
  readonly onOpenIssue: (issueId: string) => void;
  readonly onOpenGantt: (thoughtId: string) => void;
  readonly onDeleteThought: (id: string) => void;
  readonly onUpdateThought: (id: string, title: string, body: string) => void;
  readonly onDeleteEdge: (edgeId: string) => void;
  readonly onBoardMutated: () => void;
  readonly onAfterTaskSplit: () => void;
  readonly onRollupClose: () => void;
  readonly onRollupTextChange: (next: string) => void;
  readonly onRollupMemoryChange: (next: boolean) => void;
  readonly onSubmitRollup: () => void;
  readonly onCancelRoot: () => void;
  readonly onCreateRoot: (
    title: string,
    body: string,
    at: WorldPos,
    kind: NewRootForm['kind'],
  ) => void;
}

/**
 * Right-hand inspector/chat drawer, new-root panel, outcome rollup panel, and diff panel for GraphView.
 */
export function GraphSideOverlays(props: GraphSideOverlaysProps): JSX.Element {
  return (
    <>
      <Show
        when={
          props.selectedThought !== null ||
          props.chatTabs.length > 0 ||
          props.activeTabId === 'swarm'
        }
      >
        <Suspense>
          <LazyCanvasSidePanel
            boardId={props.boardId}
            repoPath={props.repoPath}
            selectedThought={props.selectedThought}
            thoughtsById={props.thoughtsById}
            edges={props.edges}
            sessions={props.sessions}
            threadSummary={
              props.selectedThought !== null
                ? props.threadSummaries?.get(props.selectedThought.id)
                : undefined
            }
            selectedJobs={props.selectedJobs}
            chatTabs={props.chatTabs}
            activeTabId={props.activeTabId}
            splitOpen={props.splitOpen}
            hasChildren={props.hasChildren}
            foldedCount={props.foldedCount}
            isFolded={props.foldedCount > 0}
            boardSwarmOverview={props.boardSwarmOverview}
            swarmTargets={props.swarmTargets}
            swarmFocusId={props.swarmFocusId}
            onFocusSwarmThought={props.onFocusSwarmThought}
            onOpenSwarmThread={props.onOpenSwarmThread}
            onRunWithSwarm={props.onRunWithSwarm}
            onClearSwarmFocus={props.onClearSwarmFocus}
            onSelectTab={(tabId) => {
              props.onSetActiveTab(tabId);
              savePersistedChatTabs(props.boardId, props.chatTabs, tabId);
            }}
            onCloseTab={props.onCloseTab}
            onReopenTab={props.onReopenTab}
            onNewBoardChat={() => {
              if (props.selectedThought !== null) {
                props.onOpenChatForThoughts([props.selectedThought.id], { sessionId: null });
              } else {
                props.onOpenBoardChat();
              }
            }}
            onOpenChatForThought={(thoughtId, opts) =>
              props.onOpenChatForThoughts([thoughtId], opts)
            }
            onSessionCreated={props.onSessionCreated}
            onAutoTitle={props.onAutoTitle}
            onPopOutChat={props.onPopOutChat}
            onSplitOpenChange={props.onSplitOpenChange}
            onCloseNode={() => props.onSelectSingle(null)}
            onCloseAll={() => {
              props.onSelectSingle(null);
              props.onSetChatTabs([]);
              props.onSetActiveTab('node');
              savePersistedChatTabs(props.boardId, [], 'node');
            }}
            onSelectThought={(id) => props.onSelectSingle(id)}
            onSpinDiscuss={(id) => props.onSpawnChild(id, 'discuss')}
            onConvertKind={props.onConvertKind}
            onMaterialize={props.onMaterialize}
            onEnqueue={props.onEnqueue}
            onVerify={props.onVerify}
            onInspectDiff={(job) => props.onInspectDiff(job)}
            onAddFollowUp={(id) => props.onSpawnChild(id, 'task')}
            onDebugFailed={props.onDebugFailed}
            onToggleFold={props.onToggleFold}
            onArchive={props.onArchive}
            onOpenJob={props.onOpenJob}
            onOpenThreadSession={props.onOpenThreadSession}
            onOpenIssue={props.onOpenIssue}
            onOpenGantt={props.onOpenGantt}
            onDeleteThought={props.onDeleteThought}
            onUpdateThought={props.onUpdateThought}
            onDeleteEdge={props.onDeleteEdge}
            onBoardMutated={props.onBoardMutated}
            onAfterTaskSplit={props.onAfterTaskSplit}
          />
        </Suspense>
      </Show>
      <Show when={props.rootOpen}>
        <Suspense>
          <LazyNewRootPanel
            open={true}
            defaultKind={props.newRootKind}
            onCancel={props.onCancelRoot}
            onCreate={(title, body, kind) => {
              const at = props.newRootPos ?? {
                x: -props.pan.x / props.zoom + 120,
                y: -props.pan.y / props.zoom + 120,
              };
              props.onCreateRoot(title, body, at, kind);
            }}
          />
        </Suspense>
      </Show>
      <Show when={props.rollupId !== null}>
        <Suspense>
          <LazyRollupPreviewPanel
            open={true}
            onOpenChange={(open: boolean) => {
              if (!open) {
                props.onRollupClose();
              }
            }}
            transcript={props.rollupTranscript}
            outcome={props.rollupText}
            onOutcomeChange={props.onRollupTextChange}
            saveToMemory={props.rollupMemory}
            onSaveToMemoryChange={props.onRollupMemoryChange}
            isRollingUp={props.rolling}
            onRollup={props.onSubmitRollup}
          />
        </Suspense>
      </Show>
      <Show when={props.diffJob !== null}>
        <Suspense>
          <LazyDiffReviewPanel
            open={true}
            onOpenChange={(open: boolean) => {
              if (!open) {
                props.onInspectDiff(null);
              }
            }}
            title={props.diffJob?.title || `Diff · ${props.diffJob?.id ?? ''}`}
            diff={props.diffJob?.diff_text ?? ''}
            repoPath={props.repoPath}
            hasJob={true}
          />
        </Suspense>
      </Show>
    </>
  );
}
