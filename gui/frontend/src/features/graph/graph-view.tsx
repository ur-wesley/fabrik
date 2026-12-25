import {
  Show,
  Suspense,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  on,
  splitProps,
  type JSX,
} from 'solid-js';
import { cn } from '../../lib/utils';
import { isChatAvailable } from '../../lib/embed';
import { routeChatOpen } from '../../lib/chat-open-route';
import { isT3ChatActive } from '../../lib/t3-chat/settings';
import { GraphCanvasStage } from './graph-canvas-stage';
import { GraphSideOverlays } from './graph-side-overlays';
import { GraphToolbar } from './graph-toolbar';
import { buildSwarmTargets } from './graph-swarm-links';
import type { GraphViewProps } from './graph-view-helpers';
import { useGraphController } from './use-graph-controller';

// The Gantt sub-view carries its own timeline, inspector and formatting; fetch it only
// when the canvas is actually switched to `sub === 'gantt'`.
const LazyFeatureGanttView = lazy(() =>
  import('./gantt/feature-gantt-view').then((m) => ({ default: m.FeatureGanttView })),
);

export type { GraphViewProps };

/**
 * Loop Factory spatial canvas. Infinite pan/zoom on `bg-base`, SVG edges
 * with rollup highlight, drop intake, ELK worker layout, inspector drawer.
 */
export function GraphView(props: GraphViewProps): JSX.Element {
  const [local, others] = splitProps(props, ['boardId', 'initialNodeId', 'repoPath', 'class']);
  const ctrl = useGraphController(local);
  const [swarmFocusId, setSwarmFocusId] = createSignal<string | null>(null);
  createEffect(
    on(
      () => ctrl.state.boardId(),
      () => {
        setSwarmFocusId(null);
      },
      { defer: true },
    ),
  );
  const swarmTargets = createMemo(() =>
    buildSwarmTargets(ctrl.state.teamSquads(), ctrl.state.teamAgents()),
  );
  const openSwarmForThought = (thoughtId: string): void => {
    setSwarmFocusId(thoughtId);
    ctrl.crud.selectSingle(thoughtId, { preservePanelTab: true });
    ctrl.viewport.centerOnThought(ctrl.derivations.nodePosFor(thoughtId));
    ctrl.chatTabs.setActivePanelTab('swarm');
  };
  const focusSwarmThought = (thoughtId: string): void => {
    ctrl.crud.selectSingle(thoughtId, { preservePanelTab: true });
    ctrl.viewport.centerOnThought(ctrl.derivations.nodePosFor(thoughtId));
  };
  const openSwarmThread = (sessionId: string, thoughtId?: string): void => {
    if (!isChatAvailable() || isT3ChatActive()) {
      routeChatOpen({ threadId: sessionId, navigate: () => {} });
      return;
    }
    ctrl.chatTabs.openChatForThoughts(
      thoughtId !== undefined && thoughtId !== '' ? [thoughtId] : [],
      { sessionId },
    );
  };
  const runWithSwarm = (thoughtId: string, agentRef: string): void => {
    ctrl.buildArchive.enqueueSwarmBuild(thoughtId, agentRef);
  };

  return (
    <Show
      when={ctrl.appState.canvas.sub === 'gantt'}
      fallback={
        <div
          class={cn(
            'relative flex h-full min-h-0 w-full flex-1 overflow-hidden bg-base',
            local.class,
          )}
          {...others}
        >
          <div class="relative flex min-h-0 min-w-0 flex-1 flex-col">
            <GraphToolbar
              prefs={ctrl.state.prefs()}
              onPrefsChange={ctrl.state.setPrefs}
              onResetView={ctrl.viewport.resetView}
              zoom={ctrl.viewport.zoom()}
              onZoomIn={() => ctrl.viewport.zoomBy(1.2)}
              onZoomOut={() => ctrl.viewport.zoomBy(1 / 1.2)}
              onResetZoom={ctrl.viewport.resetZoom}
              onFit={() => ctrl.viewport.fitToContent(ctrl.derivations.placedSnapshot())}
              isolate={ctrl.state.isolate()}
              onToggleIsolate={() => ctrl.state.setIsolate((prev) => !prev)}
              interactionMode={ctrl.state.interactionMode()}
              onInteractionModeChange={ctrl.state.setInteractionMode}
              layouting={ctrl.state.layouting()}
              onAutoLayout={ctrl.buildArchive.runAutoLayout}
              onNewRoot={() => {
                ctrl.state.setNewRootKind('idea');
                ctrl.state.setNewRootPos(null);
                ctrl.state.setRootOpen(true);
              }}
              onOpenBoardChat={ctrl.chatTabs.openBoardChat}
              filters={ctrl.state.filters()}
              onToggleFilter={ctrl.toggleFilter}
              onClearFilters={() => ctrl.state.setFilters(new Set<string>())}
              connectMode={ctrl.state.connectMode()}
              onToggleConnect={ctrl.toggleConnectMode}
              branches={ctrl.state.branches()}
              activeBranchId={ctrl.state.activeBranchId()}
              onSelectBranch={ctrl.branchRollup.handleSelectBranch}
              onCreateBranch={ctrl.branchRollup.handleCreateBranch}
              onDeleteBranch={ctrl.branchRollup.handleDeleteBranch}
              onMergeBranch={ctrl.branchRollup.handleMergeBranch}
              onClearCanvas={ctrl.crud.clearCanvasBoard}
              archivedThoughts={ctrl.derivations.archivedThoughts()}
              onRestoreThought={ctrl.buildArchive.restoreArchivedThought}
              onDeleteArchivedThought={ctrl.buildArchive.deleteArchivedPermanent}
              doneCandidates={ctrl.derivations.doneResult().topLevel}
              onArchiveDoneBatch={ctrl.buildArchive.archiveDoneBatch}
              onDismissDone={ctrl.buildArchive.dismissDone}
              onFocusThought={ctrl.buildArchive.focusDoneThought}
              featureRoots={ctrl.derivations.featureRoots()}
              onOpenGantt={ctrl.chatTabs.openGanttForThought}
              swarmLens={ctrl.state.swarmLens()}
              onToggleSwarmLens={() => ctrl.state.setSwarmLens((prev) => !prev)}
              swarmActiveCount={ctrl.boardSwarmOverview().activeWorkersCount}
              onOpenSwarmPanel={() => ctrl.chatTabs.setActivePanelTab('swarm')}
            />
            <GraphCanvasStage
              loading={ctrl.state.boardMachine.loading()}
              prefs={ctrl.state.prefs()}
              onPrefsChange={ctrl.state.setPrefs}
              pan={ctrl.viewport.pan()}
              zoom={ctrl.viewport.zoom()}
              viewportPixels={ctrl.viewport.viewportPixels()}
              viewportWorld={ctrl.viewport.viewportWorld()}
              isPanning={ctrl.viewport.isPanning()}
              spacePanning={ctrl.viewport.spacePanning()}
              interactionMode={ctrl.state.interactionMode()}
              marqueeScreen={ctrl.viewport.marqueeScreen()}
              draggingId={ctrl.viewport.draggingId()}
              draggingIds={ctrl.viewport.draggingIds()}
              layouting={ctrl.state.layouting()}
              thoughts={ctrl.state.thoughts()}
              edges={ctrl.state.edges()}
              visibleThoughts={ctrl.derivations.visibleThoughts()}
              visibleEdges={ctrl.derivations.visibleEdges()}
              nodeGeo={ctrl.state.nodeGeo}
              fallbackPos={ctrl.derivations.fallbackPos}
              nodePosFor={ctrl.derivations.nodePosFor}
              placedSnapshot={ctrl.derivations.placedSnapshot}
              nodeActivity={ctrl.derivations.nodeActivity()}
              edgeActivity={ctrl.derivations.edgeActivity()}
              foldedCountByRoot={ctrl.derivations.foldState().foldedCountByRoot}
              buildSummaries={ctrl.derivations.buildSummaries()}
              threadSummaries={ctrl.derivations.threadSummaries()}
              subtreeProgress={ctrl.derivations.subtreeProgress()}
              doneById={ctrl.derivations.doneResult().byId}
              swarmLens={ctrl.state.swarmLens()}
              swarmSummaries={ctrl.swarmSummaries()}
              swarmTargets={swarmTargets()}
              onOpenSwarm={openSwarmForThought}
              onRunWithSwarm={runWithSwarm}
              selectedId={ctrl.state.selectedId()}
              selectedIds={ctrl.state.selectedIds()}
              selectedEdgeId={ctrl.state.selectedEdgeId()}
              selectedEdge={ctrl.derivations.selectedEdge()}
              thoughtsById={ctrl.derivations.thoughtsById()}
              connectFromId={ctrl.state.connectFromId()}
              connectHint={ctrl.connectHint()}
              selectionCount={ctrl.state.selectedIds().size}
              selectionCapabilities={ctrl.derivations.selectionCapabilities()}
              selectionMoveMenu={ctrl.move.menuForSelection()}
              minimapNodes={ctrl.derivations.minimapNodes()}
              minimapEdges={ctrl.derivations.minimapEdges()}
              chatCountFor={(id) => ctrl.derivations.sessionsForThought(id).length}
              isThoughtChatStreaming={ctrl.derivations.isThoughtChatStreaming}
              bindViewportElement={ctrl.viewport.bindViewportElement}
              bindCardMeasure={ctrl.viewport.bindCardMeasure}
              onCanvasDrop={ctrl.intake.handleCanvasDrop}
              onViewportDblClick={ctrl.viewport.handleViewportDblClick}
              onViewportPointerDown={ctrl.viewport.handleViewportPointerDown}
              onViewportPointerMove={ctrl.viewport.handleViewportPointerMove}
              onViewportPointerUp={ctrl.viewport.handleViewportPointerUp}
              onViewportPointerCancel={ctrl.viewport.handleViewportPointerCancel}
              onViewportWheel={ctrl.viewport.handleViewportWheel}
              onStartNodeDrag={ctrl.viewport.startNodeDrag}
              onNodeDrop={ctrl.intake.handleNodeDrop}
              onSelectEdge={ctrl.crud.selectEdge}
              onDeselectEdge={() => ctrl.state.setSelectedEdgeId(null)}
              onDeleteEdge={ctrl.crud.deleteEdgeUndo}
              onDismissDone={(ids) => ctrl.buildArchive.dismissDone(ids)}
              onSelectSingle={ctrl.crud.selectSingle}
              onToggleSelect={ctrl.crud.toggleSelect}
              onSelectSubtree={ctrl.crud.selectSubtree}
              moveMenu={ctrl.move.menuFor}
              onDeleteThought={ctrl.crud.deleteThoughtUndo}
              onOpenChat={ctrl.chatTabs.openChatForThoughts}
              onSpawnChild={ctrl.intake.spawnChild}
              onConvertKind={ctrl.branchRollup.convertThoughtKind}
              onSplit={ctrl.branchRollup.openSplitForThought}
              onRollup={ctrl.branchRollup.openRollup}
              onMaterialize={ctrl.branchRollup.materializeThought}
              onBuild={ctrl.buildArchive.enqueueBuild}
              onToggleFold={ctrl.buildArchive.toggleFoldSubtree}
              onVerify={ctrl.buildArchive.enqueueVerify}
              onInspectDiff={(job) => ctrl.state.setDiffJob(job)}
              onArchiveThought={ctrl.buildArchive.archiveThought}
              onDebugFailed={ctrl.buildArchive.debugFailedInChat}
              onOpenJob={(jobId) => void ctrl.appActions.openEntity({ kind: 'queue', id: jobId })}
              onOpenThreadSession={(sessionId) => {
                routeChatOpen({
                  threadId: sessionId,
                  navigate: () => {
                    ctrl.appActions.navigateCanvas({
                      boardId: ctrl.state.activeBoard() || null,
                      sessionId,
                    });
                    ctrl.appActions.setScreen('chats');
                  },
                });
              }}
              onOpenIssue={(issueId) =>
                void ctrl.appActions.openEntity({ kind: 'issue', id: issueId })
              }
              onOpenGantt={ctrl.chatTabs.openGanttForThought}
              onToggleConnectMode={ctrl.toggleConnectMode}
              onArchiveSelected={ctrl.bulk.archiveSelectedNodes}
              onConvertSelectedKind={ctrl.bulk.convertSelectedKind}
              onMaterializeSelected={ctrl.bulk.materializeSelected}
              onBuildSelected={ctrl.bulk.buildSelected}
              onBuildSelectedParallel={ctrl.bulk.buildSelectedParallel}
              onVerifySelected={ctrl.bulk.verifySelected}
              onFoldSelected={ctrl.bulk.foldSelected}
              onDeleteSelected={ctrl.crud.deleteSelectedNodes}
              onClearSelection={ctrl.crud.clearSelection}
              onAutoLayout={ctrl.buildArchive.runAutoLayout}
              onFitToContent={ctrl.viewport.fitToContent}
              onSetPan={ctrl.viewport.setPan}
            />
          </div>
          <GraphSideOverlays
            boardId={ctrl.state.activeBoard()}
            repoPath={ctrl.state.effectiveRepoPath()}
            selectedThought={ctrl.derivations.selectedThought()}
            thoughtsById={ctrl.derivations.thoughtsById()}
            edges={ctrl.state.edges()}
            sessions={ctrl.state.sessions()}
            threadSummaries={ctrl.derivations.threadSummaries()}
            selectedJobs={ctrl.derivations.selectedThoughtJobs()}
            chatTabs={ctrl.chatTabs.openChatTabs()}
            activeTabId={ctrl.chatTabs.activePanelTab()}
            splitOpen={ctrl.state.splitOpen()}
            hasChildren={ctrl.selectedPanelHasChildren()}
            foldedCount={ctrl.selectedPanelFoldCount()}
            boardSwarmOverview={ctrl.boardSwarmOverview()}
            swarmTargets={swarmTargets()}
            swarmFocusId={swarmFocusId()}
            onFocusSwarmThought={focusSwarmThought}
            onOpenSwarmThread={openSwarmThread}
            onRunWithSwarm={runWithSwarm}
            onClearSwarmFocus={() => setSwarmFocusId(null)}
            rollupId={ctrl.state.rollupId()}
            rollupTranscript={ctrl.state.rollupTranscript()}
            rollupText={ctrl.state.rollupText()}
            rollupMemory={ctrl.state.rollupMemory()}
            rolling={ctrl.state.rolling()}
            diffJob={ctrl.state.diffJob()}
            rootOpen={ctrl.state.rootOpen()}
            newRootPos={ctrl.state.newRootPos()}
            newRootKind={ctrl.state.newRootKind()}
            pan={ctrl.viewport.pan()}
            zoom={ctrl.viewport.zoom()}
            onSetActiveTab={ctrl.chatTabs.setActivePanelTab}
            onSetChatTabs={ctrl.chatTabs.setOpenChatTabs}
            onCloseTab={ctrl.chatTabs.handleCloseChatTab}
            onReopenTab={ctrl.chatTabs.reopenLastChatTab}
            onOpenChatForThoughts={ctrl.chatTabs.openChatForThoughts}
            onOpenBoardChat={ctrl.chatTabs.openBoardChat}
            onSessionCreated={ctrl.chatTabs.handleTabSessionCreated}
            onAutoTitle={ctrl.chatTabs.handleTabAutoTitle}
            onPopOutChat={ctrl.chatTabs.popOutChat}
            onSplitOpenChange={ctrl.state.setSplitOpen}
            onSelectSingle={ctrl.crud.selectSingle}
            onSpawnChild={ctrl.intake.spawnChild}
            onConvertKind={ctrl.branchRollup.convertThoughtKind}
            onMaterialize={ctrl.branchRollup.materializeThought}
            onEnqueue={ctrl.buildArchive.enqueueBuild}
            onVerify={ctrl.buildArchive.enqueueVerify}
            onInspectDiff={(job) => ctrl.state.setDiffJob(job)}
            onDebugFailed={ctrl.buildArchive.debugFailedInChat}
            onToggleFold={ctrl.buildArchive.toggleFoldSubtree}
            onArchive={ctrl.buildArchive.archiveThought}
            onOpenJob={(jobId) => void ctrl.appActions.openEntity({ kind: 'queue', id: jobId })}
            onOpenThreadSession={(sessionId) => {
              routeChatOpen({
                threadId: sessionId,
                navigate: () => {
                  ctrl.appActions.navigateCanvas({
                    boardId: ctrl.state.activeBoard() || null,
                    sessionId,
                  });
                  ctrl.appActions.setScreen('chats');
                },
              });
            }}
            onOpenIssue={(issueId) =>
              void ctrl.appActions.openEntity({ kind: 'issue', id: issueId })
            }
            onOpenGantt={ctrl.chatTabs.openGanttForThought}
            onDeleteThought={ctrl.crud.deleteThoughtUndo}
            onUpdateThought={ctrl.branchRollup.updateThought}
            onDeleteEdge={ctrl.crud.deleteEdgeUndo}
            onBoardMutated={() => {
              const board = ctrl.state.activeBoard();
              if (board !== '') {
                void ctrl.state.refreshBoard(board, true);
              }
            }}
            onAfterTaskSplit={() => {
              const board = ctrl.state.activeBoard();
              if (board !== '') {
                void ctrl.state
                  .refreshBoard(board, true)
                  .then(() => ctrl.buildArchive.runAutoLayout());
                return;
              }
              ctrl.buildArchive.runAutoLayout();
            }}
            onRollupClose={() => ctrl.state.setRollupId(null)}
            onRollupTextChange={ctrl.state.setRollupText}
            onRollupMemoryChange={ctrl.state.setRollupMemory}
            onSubmitRollup={() => void ctrl.branchRollup.submitRollup()}
            onCancelRoot={() => {
              ctrl.state.setRootOpen(false);
              ctrl.state.setNewRootPos(null);
            }}
            onCreateRoot={(title, body, at, kind) => {
              void ctrl.intake.createThoughtAt(kind, title, body, at);
              ctrl.state.setRootOpen(false);
              ctrl.state.setNewRootPos(null);
            }}
          />
        </div>
      }
    >
      <Suspense>
        <LazyFeatureGanttView
          boardId={ctrl.state.activeBoard()}
          rootThoughtId={ctrl.derivations.ganttRootId()}
          repoPath={ctrl.state.effectiveRepoPath()}
          onBackToCanvas={(rootId) =>
            ctrl.appActions.navigateCanvas({
              sub: 'viewport',
              boardId: ctrl.state.activeBoard() || null,
              thoughtId: rootId ?? (ctrl.derivations.ganttRootId() || null),
            })
          }
          onSelectRoot={(nextRootId) =>
            ctrl.appActions.navigateCanvas({
              sub: 'gantt',
              boardId: ctrl.state.activeBoard() || null,
              thoughtId: nextRootId,
            })
          }
        />
      </Suspense>
    </Show>
  );
}
