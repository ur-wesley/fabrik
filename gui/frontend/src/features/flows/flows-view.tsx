import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { claimFlowDuplicateShortcut } from './flow-keyboard';
import { useAppContext } from '../../context/app-context';
import { writeClipboardText } from '../../lib/clipboard';
import {
  flowUsesIssueContext,
  parseDroppedFlowNodePayload,
  validateFlowDefinition,
} from '../../stores/flow-store-helpers';
import {
  addNode,
  autoLayout,
  cancelRun,
  cloneWorkflowAsCustom,
  createWorkflow,
  deleteWorkflow,
  disconnectNode,
  duplicateNode,
  importWorkflowDefinition,
  loadCatalog,
  loadRunSteps,
  loadWorkflowBySlug,
  loadWorkflows,
  moveNode,
  removeEdge,
  removeNode,
  resumeRun,
  saveWorkflow,
  startRun,
  subscribeFlowEvents,
  syncRepoFlows,
  updateNode,
  updateWorkflowMeta,
  useFlowStore,
} from '../../stores/flow-store';
import { FlowCanvasControls } from './flow-canvas-controls';
import { FlowCard } from './flow-card';
import { FlowEdgeLayer } from './flow-edge-layer';
import { resolveFlowIcon } from './flow-icons';
import { FlowInspectorDrawer } from './flow-inspector-drawer';
import { FlowNewBar } from './flow-new-bar';
import { FLOW_NODE_DND_MIME, FlowPaletteDrawer } from './flow-palette-drawer';
import { FlowToolbar } from './flow-toolbar';
import { useFlowsCanvas } from './use-flows-canvas';
import { EmptyState } from '../../components/ui/empty-state';
import { Button } from '../../components/ui/button';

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
    if (state.screen !== 'flows') return;
    const tag = e.target instanceof HTMLElement ? e.target.tagName : undefined;
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
    if (e.key === 'Escape') {
      canvas.cancelDraftWire();
      return;
    }
    const duplicateId = selectedId();
    if (duplicateId !== null && claimFlowDuplicateShortcut(e, duplicateId)) {
      const cloned = duplicateNode(duplicateId);
      if (cloned) {
        setSelectedId(cloned.id);
        setSelectedEdgeId(null);
      }
      return;
    }
    if (e.key === 'Delete' || e.key === 'Backspace') {
      const nodeId = selectedId();
      const edgeId = selectedEdgeId();
      if (nodeId) {
        e.preventDefault();
        removeNode(nodeId);
        setSelectedId(null);
      } else if (edgeId) {
        e.preventDefault();
        removeEdge(edgeId);
        setSelectedEdgeId(null);
      }
    }
  };

  onMount(() => {
    void loadCatalog(repo());
    void loadWorkflows();
    const unsub = subscribeFlowEvents();
    // Capture phase: a claimed Mod+D (duplicate the selected node) must beat the global
    // bubble-phase Mod+D binding (workspace drop drawer).
    window.addEventListener('keydown', onKeyDown, true);
    onCleanup(() => {
      unsub();
      window.removeEventListener('keydown', onKeyDown, true);
    });
  });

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

  const handleToggleSkill = (skillId: string): void => {
    const node = selectedNode();
    if (!node) return;
    const prev = node.skills ?? [];
    const next = prev.includes(skillId) ? prev.filter((s) => s !== skillId) : [...prev, skillId];
    updateNode(node.id, { skills: next });
  };

  const handleRun = async (): Promise<void> => {
    const rep = validation();
    if (!rep.valid && rep.errors[0]) {
      toast.error(rep.errors[0].message);
      setInspectorOpen(true);
      if (rep.errors[0].node_id) {
        setSelectedId(rep.errors[0].node_id);
      }
      return;
    }
    if (store.dirty()) {
      const saved = await saveWorkflow('', repo());
      if (!saved) return;
    }
    const slug = store.activeSlug();
    if (slug) {
      void startRun(slug, repo(), issueId().trim());
    }
  };

  const handleSyncRepo = async (): Promise<void> => {
    const r = repo();
    if (!r) {
      toast.error('Select a repository before syncing .fabrik/flows');
      return;
    }
    await syncRepoFlows(r);
    if (!store.loadError()) {
      toast.success('Synced .fabrik/flows/*.yaml');
    }
  };

  const handleClone = (): void => {
    const cloned = cloneWorkflowAsCustom();
    if (cloned) {
      setSelectedId(null);
      setSelectedEdgeId(null);
      canvas.resetLastFittedSlug();
      toast.success(`Forked as ${cloned.slug} — click Save to persist`);
    }
  };

  const handleAutoLayout = async (): Promise<void> => {
    await autoLayout();
    canvas.fitToView();
  };

  const nodeCatalogIcon = (kind: string): string => {
    const tool = toolMetaByKind().get(kind);
    if (tool?.icon) return resolveFlowIcon(kind, tool.icon);
    if (kind.startsWith('subagent.')) {
      return resolveFlowIcon(kind, agentMetaById().get(kind)?.icon);
    }
    return resolveFlowIcon(kind);
  };

  const nodeCatalogDesc = (kind: string): string | undefined => {
    const tool = toolMetaByKind().get(kind);
    if (tool?.description) return tool.description;
    if (kind.startsWith('subagent.')) {
      return agentMetaById().get(kind)?.description;
    }
    return undefined;
  };

  const submitNewFlow = (): void => {
    if (!newFlowTitle().trim()) return;
    createWorkflow(newFlowTitle(), undefined, newFlowDesc());
    setNewFlowTitle('');
    setNewFlowDesc('');
    setNewFlowOpen(false);
    setSelectedId(null);
    setSelectedEdgeId(null);
    canvas.fitToView();
  };

  return (
    <div class="flex h-full min-h-0 w-full min-w-0 flex-col overflow-hidden">
      <FlowToolbar
        workflows={store.workflows()}
        catalogPresets={store.catalogPresets()}
        activeSlug={store.activeSlug()}
        activeWorkflow={store.activeWorkflow()}
        hasDefinition={Boolean(def())}
        repoPath={repo()}
        dirty={store.dirty()}
        saving={store.saving()}
        runStatus={store.runStatus()}
        usesIssue={flowUsesIssueContext(def() ?? null)}
        issueId={issueId()}
        paletteOpen={paletteOpen()}
        inspectorOpen={inspectorOpen()}
        onSelectWorkflow={(slug) => {
          setSelectedId(null);
          setSelectedEdgeId(null);
          setIssueId('');
          canvas.resetLastFittedSlug();
          void loadWorkflowBySlug(slug);
        }}
        onToggleNewFlow={() => setNewFlowOpen((v) => !v)}
        onCloneFlow={handleClone}
        onSyncRepo={() => void handleSyncRepo()}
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

      <Show when={def()}>
        {(d) => (
          <div class="flex shrink-0 items-center justify-between gap-3 border-b border-line bg-panel/30 px-3 py-1.5 text-body">
            <div class="flex min-w-0 flex-1 items-center gap-2">
              <Show when={store.activeWorkflow()?.scope}>
                {(scope) => <Badge variant="neutral">{scope()}</Badge>}
              </Show>
              <span class="truncate text-muted">
                {d().description || 'No workflow description yet — add one in the Inspector.'}
              </span>
            </div>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setSelectedId(null);
                setSelectedEdgeId(null);
                setInspectorOpen(true);
              }}
              class="shrink-0 text-accent-text"
            >
              Edit Details
            </Button>
          </div>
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
        <FlowPaletteDrawer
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

        <div
          ref={canvas.setCanvasRef}
          class="relative min-h-0 min-w-0 flex-1 cursor-grab overflow-hidden bg-base active:cursor-grabbing"
          onPointerDown={canvas.handleCanvasPointerDown}
          onWheel={canvas.handleCanvasWheel}
          onClick={() => {
            canvas.cancelDraftWire();
            setSelectedId(null);
            setSelectedEdgeId(null);
          }}
          onDragOver={(e) => {
            if (e.dataTransfer?.types.includes(FLOW_NODE_DND_MIME)) {
              e.preventDefault();
              e.dataTransfer.dropEffect = 'copy';
            }
          }}
          onDrop={(e) => {
            const payload = parseDroppedFlowNodePayload(
              e.dataTransfer?.getData(FLOW_NODE_DND_MIME) ?? '',
            );
            if (!payload) return;
            e.preventDefault();
            const pos = canvas.canvasPointFromClient(e.clientX, e.clientY);
            const created = addNode(payload.kind, payload.title, pos, {
              description: payload.description,
            });
            if (created) {
              setSelectedId(created.id);
              setSelectedEdgeId(null);
            }
          }}
        >
          <Show
            when={def()}
            fallback={<EmptyState icon="i-mdi-sitemap-outline" title="No workflow loaded" />}
          >
            {(d) => (
              <div
                class="pointer-events-auto relative h-full w-full"
                style={{
                  transform: `translate3d(${canvas.pan().x}px, ${canvas.pan().y}px, 0) scale(${canvas.zoom()})`,
                  'transform-origin': '0 0',
                }}
              >
                <FlowEdgeLayer
                  nodes={d().nodes}
                  edges={d().edges}
                  selectedEdgeId={selectedEdgeId()}
                  draftWire={canvas.draftWire()}
                  onSelectEdge={(edgeId) => {
                    setSelectedEdgeId(edgeId);
                    setSelectedId(null);
                  }}
                />
                <For each={d().nodes}>
                  {(node) => {
                    const step = () => store.stepStates()[node.id];
                    const edgeCount = () =>
                      d().edges.filter((e) => e.from === node.id || e.to === node.id).length;
                    return (
                      <FlowCard
                        node={node}
                        icon={nodeCatalogIcon(node.kind)}
                        fallbackDescription={nodeCatalogDesc(node.kind)}
                        durationMs={step()?.duration_ms ?? step()?.output?.duration_ms}
                        connectedEdgeCount={edgeCount()}
                        zoom={canvas.zoom()}
                        selected={selectedId() === node.id}
                        status={step()?.status}
                        wiringFrom={
                          canvas.draftWire() !== null && canvas.draftWire()?.fromNodeId !== node.id
                        }
                        onSelect={(id) => {
                          setSelectedId(id);
                          setSelectedEdgeId(null);
                        }}
                        onInspect={(id) => {
                          setSelectedId(id);
                          setSelectedEdgeId(null);
                          setInspectorOpen(true);
                        }}
                        onDuplicate={(id) => {
                          const cloned = duplicateNode(id);
                          if (cloned) {
                            setSelectedId(cloned.id);
                            setSelectedEdgeId(null);
                          }
                        }}
                        onDisconnect={(id) => {
                          disconnectNode(id);
                          setSelectedEdgeId(null);
                        }}
                        onCopyId={(id) => {
                          void writeClipboardText(id).then(() => toast.success(`Copied ${id}`));
                        }}
                        onMove={moveNode}
                        onDelete={(id) => {
                          removeNode(id);
                          if (selectedId() === id) {
                            setSelectedId(null);
                          }
                        }}
                        onStartWire={canvas.handleStartWire}
                        onBeginClickWire={canvas.handleBeginClickWire}
                        onCompleteWire={canvas.handleCompleteWire}
                      />
                    );
                  }}
                </For>
              </div>
            )}
          </Show>

          <FlowCanvasControls
            zoom={canvas.zoom()}
            onZoomOut={() => canvas.zoomBy(1 / 1.2)}
            onZoomIn={() => canvas.zoomBy(1.2)}
            onFit={canvas.fitToView}
            onAutoLayout={() => void handleAutoLayout()}
          />
        </div>

        <FlowInspectorDrawer
          open={inspectorOpen()}
          definition={def() ?? null}
          workflowScope={store.activeWorkflow()?.scope}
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
      </div>

      <Show when={store.loadError()}>
        <p class="shrink-0 border-t border-line px-3 py-1 text-body text-danger">
          {store.loadError()}
        </p>
      </Show>
    </div>
  );
}
