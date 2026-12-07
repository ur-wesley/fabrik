import {
  Show,
  Suspense,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { writeClipboardText } from '../../lib/clipboard';
import {
  extractManualInputs,
  flowUsesIssueContext,
  validateFlowDefinition,
} from '../../stores/flow-store-helpers';
import {
  addNode,
  applyParsedDefinition,
  autoLayout,
  cancelRun,
  cloneWorkflowAsCustom,
  createWorkflow,
  deleteWorkflow,
  disconnectNode,
  duplicateNode,
  ensureFlowsLoaded,
  importWorkflowDefinition,
  loadRunSteps,
  loadTriggerEvents,
  loadTriggerStatus,
  loadWorkflowBySlug,
  moveNode,
  removeEdge,
  removeNode,
  resumeRun,
  saveWorkflow,
  setWorkflowEnabledById,
  startRun,
  subscribeFlowEvents,
  toggleWorkflowEnabled,
  updateNode,
  updateWorkflowMeta,
  useFlowStore,
} from '../../stores/flow-store';
import { FlowDescriptionBar } from './flow-description-bar';
import { FlowEnabledView } from './flow-enabled-view';
import { FlowNewBar } from './flow-new-bar';
import { FlowStudioHeader } from './flow-studio-header';
import { FlowToolbar, type FlowEditorMode, type FlowViewTab } from './flow-toolbar';
import {
  executeFlowRunAction,
  handleFlowKeyDown,
  installFlowGitHooks,
  resolveFlowCatalogDesc,
  resolveFlowCatalogIcon,
  syncFlowRepoAction,
  testFireFlowTrigger,
  toggleFlowSkillAction,
  uninstallFlowGitHooks,
} from './flow-view-handlers';
import { FlowDispatchDialogHost } from './flow-dispatch-dialog-host';
import { useFlowsCanvas } from './use-flows-canvas';
import { createFlowTriggerStatusSync } from './use-flow-trigger-status';
import {
  LazyFlowCanvasStage,
  LazyFlowInspectorDrawer,
  LazyFlowPaletteDrawer,
  LazyFlowRunsView,
  LazyFlowYamlEditor,
} from './flow-lazy-panes';

export interface FlowsViewProps {
  readonly repoPath?: string;
}

export function FlowsView(props: FlowsViewProps): JSX.Element {
  const store = useFlowStore();
  const [state] = useAppContext();
  const [paletteOpen, setPaletteOpen] = createSignal(true);
  const [inspectorOpen, setInspectorOpen] = createSignal(true);
  const [filter, setFilter] = createSignal('');
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [selectedEdgeId, setSelectedEdgeId] = createSignal<string | null>(null);
  const [issueId, setIssueId] = createSignal('');
  const [newFlowOpen, setNewFlowOpen] = createSignal(false);
  const [newFlowTitle, setNewFlowTitle] = createSignal('');
  const [newFlowDesc, setNewFlowDesc] = createSignal('');
  const [activeTab, setActiveTab] = createSignal<FlowViewTab>('flows');
  const [editorMode, setEditorMode] = createSignal<FlowEditorMode>('canvas');
  const [dispatchOpen, setDispatchOpen] = createSignal(false);

  const def = () => store.definition();
  const canvas = useFlowsCanvas(def);
  const repo = () => props.repoPath ?? state.currentRepo ?? '';
  const validation = createMemo(() => validateFlowDefinition(def() ?? null));

  const toolMetaByKind = createMemo(
    () => new Map(store.catalogNativeTools().map((t) => [t.kind, t] as const)),
  );
  const agentMetaById = createMemo(
    () => new Map(store.catalogAgents().map((a) => [a.id, a] as const)),
  );

  const onKeyDown = (e: KeyboardEvent): void => {
    handleFlowKeyDown(e, {
      active: state.screen === 'flows',
      selectedId: selectedId(),
      selectedEdgeId: selectedEdgeId(),
      onCancelWire: canvas.cancelDraftWire,
      onDuplicateNode: (id) => {
        const cloned = duplicateNode(id);
        if (cloned) {
          setSelectedId(cloned.id);
          setSelectedEdgeId(null);
        }
      },
      onDeleteNode: (id) => {
        removeNode(id);
        setSelectedId(null);
      },
      onDeleteEdge: (id) => {
        removeEdge(id);
        setSelectedEdgeId(null);
      },
    });
  };

  onMount(() => {
    void ensureFlowsLoaded(repo());
    const unsub = subscribeFlowEvents();
    // Capture phase: a claimed Mod+D (duplicate the selected node) must beat the global
    // bubble-phase Mod+D binding (workspace drop drawer).
    window.addEventListener('keydown', onKeyDown, true);
    onCleanup(() => {
      unsub();
      window.removeEventListener('keydown', onKeyDown, true);
    });
  });

  createFlowTriggerStatusSync({ repo, visible: () => state.screen === 'flows' });

  createEffect(() => {
    const slug = store.activeSlug();
    const first = store.workflows()[0];
    if (!slug && first) {
      void loadWorkflowBySlug(first.slug);
    }
  });

  const selectedNode = () => def()?.nodes.find((n) => n.id === selectedId()) ?? null;
  const selectedEdge = () => def()?.edges.find((e) => e.id === selectedEdgeId()) ?? null;
  const selectedStepState = () => {
    const id = selectedId();
    return id ? (store.stepStates()[id] ?? null) : null;
  };

  const handleToggleSkill = (skillId: string): void =>
    toggleFlowSkillAction(selectedNode(), skillId);

  const manualInputs = createMemo(() => extractManualInputs(def() ?? null));

  const executeRun = (inputs?: Readonly<Record<string, unknown>>): Promise<void> =>
    executeFlowRunAction({
      validation: validation(),
      dirty: store.dirty(),
      activeSlug: store.activeSlug(),
      repoPath: repo(),
      issueId: issueId(),
      inputs,
      onInvalidNode: (nodeId) => {
        setInspectorOpen(true);
        if (nodeId) setSelectedId(nodeId);
      },
    });

  const handleRun = async (): Promise<void> => {
    if (manualInputs().length > 0) {
      setDispatchOpen(true);
      return;
    }
    await executeRun();
  };

  const handleTestFire = (nodeId: string): Promise<void> =>
    testFireFlowTrigger(nodeId, repo(), store.dirty() || !store.activeWorkflow());

  const resetSelection = (): void => {
    setSelectedId(null);
    setSelectedEdgeId(null);
  };

  const openWorkflow = (slug: string, switchToEditor: boolean): void => {
    resetSelection();
    setIssueId('');
    canvas.resetLastFittedSlug();
    void loadWorkflowBySlug(slug);
    if (switchToEditor) setActiveTab('editor');
  };

  const handleInstallGitHooks = (): Promise<void> => installFlowGitHooks(repo());
  const handleUninstallGitHooks = (): Promise<void> => uninstallFlowGitHooks(repo());
  const handleSyncRepo = (): Promise<void> => syncFlowRepoAction(repo(), store.loadError);

  const handleClone = (): void => {
    const cloned = cloneWorkflowAsCustom();
    if (cloned) {
      resetSelection();
      canvas.resetLastFittedSlug();
      toast.success(`Forked as ${cloned.slug} — click Save to persist`);
    }
  };

  const handleAutoLayout = async (): Promise<void> => {
    await autoLayout();
    canvas.fitToView();
  };

  const nodeCatalogIcon = (kind: string): string =>
    resolveFlowCatalogIcon(toolMetaByKind(), agentMetaById(), kind);

  const nodeCatalogDesc = (kind: string): string | undefined =>
    resolveFlowCatalogDesc(toolMetaByKind(), agentMetaById(), kind);

  const submitNewFlow = (): void => {
    if (!newFlowTitle().trim()) return;
    createWorkflow(newFlowTitle(), undefined, newFlowDesc());
    setNewFlowTitle('');
    setNewFlowDesc('');
    setNewFlowOpen(false);
    resetSelection();
    setActiveTab('editor');
    setEditorMode('canvas');
    canvas.fitToView();
  };

  return (
    <div class="flex h-full min-h-0 w-full min-w-0 flex-col overflow-hidden">
      <FlowStudioHeader
        workflows={store.workflows()}
        activeTab={activeTab()}
        hasDefinition={Boolean(def())}
        dirty={store.dirty()}
        runStatus={store.runStatus()}
        recentRunsCount={store.recentRuns().length}
        repoPath={repo()}
        triggerStatus={store.triggerStatus()}
        triggerEvents={store.triggerEvents()}
        onChangeTab={setActiveTab}
        onToggleNewFlow={() => setNewFlowOpen((v) => !v)}
        onSyncRepo={() => void handleSyncRepo()}
        onRefreshTriggerStatus={() => {
          void loadTriggerStatus(repo(), true);
          void loadTriggerEvents(store.activeWorkflow()?.id ?? '', 25, true);
        }}
        onInstallGitHooks={() => void handleInstallGitHooks()}
        onUninstallGitHooks={() => void handleUninstallGitHooks()}
      />

      <Show when={activeTab() !== 'flows'}>
        <FlowToolbar
          workflows={store.workflows()}
          catalogPresets={store.catalogPresets()}
          activeSlug={store.activeSlug()}
          activeWorkflow={store.activeWorkflow()}
          hasDefinition={Boolean(def())}
          activeTab={activeTab()}
          editorMode={editorMode()}
          workflowEnabled={def()?.enabled ?? store.activeWorkflow()?.enabled ?? false}
          repoPath={repo()}
          dirty={store.dirty()}
          saving={store.saving()}
          runStatus={store.runStatus()}
          usesIssue={flowUsesIssueContext(def() ?? null)}
          issueId={issueId()}
          paletteOpen={paletteOpen()}
          inspectorOpen={inspectorOpen()}
          onSelectWorkflow={(slug) => openWorkflow(slug, false)}
          onChangeEditorMode={setEditorMode}
          onToggleEnabled={(enabled) => void toggleWorkflowEnabled(enabled, repo())}
          onCloneFlow={handleClone}
          onSave={() => void saveWorkflow('', repo())}
          onDelete={(id) => {
            canvas.resetLastFittedSlug();
            void deleteWorkflow(id);
          }}
          onIssueIdChange={setIssueId}
          onRun={() => void handleRun()}
          onCancel={() => {
            const rid = store.activeRunId();
            if (rid) void cancelRun(rid);
          }}
          onTogglePalette={() => setPaletteOpen((v) => !v)}
          onToggleInspector={() => setInspectorOpen((v) => !v)}
        />
      </Show>

      <Show when={activeTab() === 'editor' && editorMode() === 'canvas' ? def() : null}>
        {(d) => (
          <FlowDescriptionBar
            scope={store.activeWorkflow()?.scope}
            description={d().description}
            onEditDetails={() => {
              resetSelection();
              setInspectorOpen(true);
            }}
          />
        )}
      </Show>

      <FlowNewBar
        open={newFlowOpen()}
        title={newFlowTitle()}
        description={newFlowDesc()}
        onTitleInput={setNewFlowTitle}
        onDescriptionInput={setNewFlowDesc}
        onSubmit={submitNewFlow}
        onCancel={() => setNewFlowOpen(false)}
      />

      <div class="flex min-h-0 min-w-0 flex-1 overflow-hidden">
        <Show when={activeTab() === 'editor' && editorMode() === 'canvas'}>
          <Suspense>
            <LazyFlowPaletteDrawer
              open={paletteOpen()}
              agents={store.catalogAgents()}
              nativeTools={store.catalogNativeTools()}
              skills={store.catalogSkills()}
              filter={filter()}
              selectedNodeId={selectedId()}
              selectedNodeSkills={selectedNode()?.skills}
              onFilter={setFilter}
              onAddNode={(kind, title, extra) => {
                const created = addNode(kind, title, canvas.centerPoint(), extra);
                if (created) {
                  setSelectedId(created.id);
                  setSelectedEdgeId(null);
                }
              }}
              onToggleSkill={handleToggleSkill}
            />

            <LazyFlowCanvasStage
              definition={def() ?? null}
              stepStates={store.stepStates()}
              selectedId={selectedId()}
              selectedEdgeId={selectedEdgeId()}
              pan={canvas.pan()}
              zoom={canvas.zoom()}
              draftWire={canvas.draftWire()}
              setCanvasRef={canvas.setCanvasRef}
              canvasPointFromClient={canvas.canvasPointFromClient}
              nodeCatalogIcon={nodeCatalogIcon}
              nodeCatalogDesc={nodeCatalogDesc}
              onCanvasPointerDown={canvas.handleCanvasPointerDown}
              onCanvasWheel={canvas.handleCanvasWheel}
              onCancelDraftWire={canvas.cancelDraftWire}
              onSelectNode={setSelectedId}
              onSelectEdge={setSelectedEdgeId}
              onInspectNode={(id) => {
                setSelectedId(id);
                setSelectedEdgeId(null);
                setInspectorOpen(true);
              }}
              onAddDroppedNode={(kind, title, pos, desc) => {
                const created = addNode(kind, title, pos, { description: desc });
                if (created) {
                  setSelectedId(created.id);
                  setSelectedEdgeId(null);
                }
              }}
              onTestFire={(id) => void handleTestFire(id)}
              onDuplicateNode={(id) => {
                const cloned = duplicateNode(id);
                if (cloned) {
                  setSelectedId(cloned.id);
                  setSelectedEdgeId(null);
                }
              }}
              onDisconnectNode={(id) => {
                disconnectNode(id);
                setSelectedEdgeId(null);
              }}
              onMoveNode={moveNode}
              onDeleteNode={(id) => {
                removeNode(id);
                if (selectedId() === id) {
                  setSelectedId(null);
                }
              }}
              onStartWire={canvas.handleStartWire}
              onBeginClickWire={canvas.handleBeginClickWire}
              onCompleteWire={canvas.handleCompleteWire}
              onZoomOut={() => canvas.zoomBy(1 / 1.2)}
              onZoomIn={() => canvas.zoomBy(1.2)}
              onFit={canvas.fitToView}
              onAutoLayout={() => void handleAutoLayout()}
            />

            <LazyFlowInspectorDrawer
              open={inspectorOpen()}
              definition={def() ?? null}
              workflowScope={store.activeWorkflow()?.scope}
              repoPath={repo()}
              triggerStatus={store.triggerStatus()}
              triggerEvents={store.triggerEvents()}
              validation={validation()}
              node={selectedNode()}
              selectedEdge={selectedEdge()}
              nativeTools={store.catalogNativeTools()}
              agentsCatalog={store.catalogAgents()}
              skillsCatalog={store.catalogSkills()}
              stepState={selectedStepState()}
              activeRunId={store.activeRunId()}
              recentRuns={store.recentRuns()}
              selectedRunId={store.selectedRunId()}
              onUpdateWorkflowMeta={updateWorkflowMeta}
              onToggleEnabled={(enabled) => void toggleWorkflowEnabled(enabled, repo())}
              onInstallGitHooks={() => void handleInstallGitHooks()}
              onTestFire={(id) => void handleTestFire(id)}
              onSelectRun={(run) => void loadRunSteps(run)}
              onSelectNode={(id) => {
                setSelectedId(id);
                setSelectedEdgeId(null);
              }}
              onCloneFlow={handleClone}
              onCopyJson={() => {
                const cur = def();
                if (cur) {
                  void writeClipboardText(JSON.stringify(cur, null, 2)).then(() =>
                    toast.success('Copied blueprint JSON'),
                  );
                }
              }}
              onImportJson={(raw) => {
                const err = importWorkflowDefinition(raw);
                if (!err) {
                  setSelectedId(null);
                  setSelectedEdgeId(null);
                  canvas.resetLastFittedSlug();
                  toast.success('Applied blueprint JSON — click Save to persist');
                }
                return err;
              }}
              onUpdateNode={updateNode}
              onDeleteNode={(id) => {
                removeNode(id);
                setSelectedId(null);
              }}
              onDeleteEdge={(id) => {
                removeEdge(id);
                setSelectedEdgeId(null);
              }}
              onResumeRun={(runId, choice) => void resumeRun(runId, choice)}
            />
          </Suspense>
        </Show>

        <Show when={activeTab() === 'editor' && editorMode() === 'yaml'}>
          <Suspense>
            <LazyFlowYamlEditor
              definition={def() ?? null}
              validation={validation()}
              onApplyDefinition={(next) => {
                applyParsedDefinition(next);
                resetSelection();
                canvas.resetLastFittedSlug();
              }}
            />
          </Suspense>
        </Show>

        <Show when={activeTab() === 'runs'}>
          <Suspense>
            <LazyFlowRunsView
              definition={def() ?? null}
              recentRuns={store.recentRuns()}
              selectedRunId={store.selectedRunId()}
              activeRunId={store.activeRunId()}
              runStatus={store.runStatus()}
              stepStates={store.stepStates()}
              stepLogs={store.stepLogs()}
              onSelectRun={(run) => void loadRunSteps(run)}
              onRerun={() => void handleRun()}
              onCancelRun={(runId) => void cancelRun(runId)}
              onResumeRun={(runId, choice) => void resumeRun(runId, choice)}
            />
          </Suspense>
        </Show>

        <Show when={activeTab() === 'flows'}>
          <FlowEnabledView
            workflows={store.workflows()}
            catalogPresets={store.catalogPresets()}
            activeSlug={store.activeSlug()}
            triggerStatus={store.triggerStatus()}
            triggerEvents={store.triggerEvents()}
            repoPath={repo()}
            onToggleWorkflowEnabled={(id, enabled) =>
              void setWorkflowEnabledById(id, enabled, repo())
            }
            onOpenWorkflow={(slug) => openWorkflow(slug, true)}
            onRunWorkflow={(wf) => {
              void startRun(wf.slug, repo(), '');
              setActiveTab('runs');
            }}
            onRefreshStatus={() => {
              void loadTriggerStatus(repo(), true);
              void loadTriggerEvents('', 25, true);
            }}
            onInstallGitHooks={() => void handleInstallGitHooks()}
          />
        </Show>
      </div>

      <FlowDispatchDialogHost
        open={dispatchOpen()}
        workflowTitle={def()?.title || store.activeSlug() || 'Workflow'}
        inputs={manualInputs()}
        onOpenChange={setDispatchOpen}
        onSubmit={(values) => void executeRun(values)}
      />

      <Show when={store.loadError()}>
        <p class="shrink-0 border-t border-line px-3 py-1 text-body text-danger">
          {store.loadError()}
        </p>
      </Show>
    </div>
  );
}
