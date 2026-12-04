import { For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { EmptyState } from '../../components/ui/empty-state';
import { writeClipboardText } from '../../lib/clipboard';
import { parseDroppedFlowNodePayload } from '../../stores/flow-store-helpers';
import type {
  FlowDefinition,
  FlowNode,
  FlowNodePosition,
  WorkflowEventPayload,
} from '../../types/flow';
import { FlowCanvasControls } from './flow-canvas-controls';
import { FlowCard } from './flow-card';
import { FlowEdgeLayer, type DraftWire } from './flow-edge-layer';
import { FLOW_NODE_DND_MIME } from './flow-palette-drawer';

export interface FlowCanvasStageProps {
  readonly definition: FlowDefinition | null;
  readonly stepStates: Readonly<Record<string, WorkflowEventPayload>>;
  readonly selectedId: string | null;
  readonly selectedEdgeId: string | null;
  readonly pan: FlowNodePosition;
  readonly zoom: number;
  readonly draftWire: DraftWire | null;
  readonly setCanvasRef: (el: HTMLDivElement) => void;
  readonly canvasPointFromClient: (cx: number, cy: number) => FlowNodePosition;
  readonly nodeCatalogIcon: (kind: string) => string;
  readonly nodeCatalogDesc: (kind: string) => string | undefined;
  readonly onCanvasPointerDown: (e: PointerEvent) => void;
  readonly onCanvasWheel: (e: WheelEvent) => void;
  readonly onCancelDraftWire: () => void;
  readonly onSelectNode: (id: string | null) => void;
  readonly onSelectEdge: (id: string | null) => void;
  readonly onInspectNode: (id: string) => void;
  readonly onAddDroppedNode: (
    kind: string,
    title: string,
    pos: FlowNodePosition,
    desc?: string,
  ) => void;
  readonly onTestFire: (id: string) => void;
  readonly onDuplicateNode: (id: string) => void;
  readonly onDisconnectNode: (id: string) => void;
  readonly onMoveNode: (id: string, pos: FlowNodePosition) => void;
  readonly onDeleteNode: (id: string) => void;
  readonly onStartWire: (nodeId: string, port: string, clientX: number, clientY: number) => void;
  readonly onBeginClickWire: (nodeId: string, port: string) => void;
  readonly onCompleteWire: (nodeId: string, port: string) => void;
  readonly onZoomOut: () => void;
  readonly onZoomIn: () => void;
  readonly onFit: () => void;
  readonly onAutoLayout: () => void;
}

export function FlowCanvasStage(props: FlowCanvasStageProps): JSX.Element {
  const [local] = splitProps(props, [
    'definition',
    'stepStates',
    'selectedId',
    'selectedEdgeId',
    'pan',
    'zoom',
    'draftWire',
    'setCanvasRef',
    'canvasPointFromClient',
    'nodeCatalogIcon',
    'nodeCatalogDesc',
    'onCanvasPointerDown',
    'onCanvasWheel',
    'onCancelDraftWire',
    'onSelectNode',
    'onSelectEdge',
    'onInspectNode',
    'onAddDroppedNode',
    'onTestFire',
    'onDuplicateNode',
    'onDisconnectNode',
    'onMoveNode',
    'onDeleteNode',
    'onStartWire',
    'onBeginClickWire',
    'onCompleteWire',
    'onZoomOut',
    'onZoomIn',
    'onFit',
    'onAutoLayout',
  ]);

  return (
    <div
      ref={local.setCanvasRef}
      class="relative min-h-0 min-w-0 flex-1 cursor-grab overflow-hidden bg-base active:cursor-grabbing"
      onPointerDown={(e) => local.onCanvasPointerDown(e)}
      onWheel={(e) => local.onCanvasWheel(e)}
      onClick={() => {
        local.onCancelDraftWire();
        local.onSelectNode(null);
        local.onSelectEdge(null);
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
        const pos = local.canvasPointFromClient(e.clientX, e.clientY);
        local.onAddDroppedNode(payload.kind, payload.title, pos, payload.description);
      }}
    >
      <Show
        when={local.definition}
        fallback={<EmptyState icon="i-mdi-sitemap-outline" title="No workflow loaded" />}
      >
        {(d) => (
          <div
            class="pointer-events-auto relative h-full w-full"
            style={{
              transform: `translate3d(${local.pan.x}px, ${local.pan.y}px, 0) scale(${local.zoom})`,
              'transform-origin': '0 0',
            }}
          >
            <FlowEdgeLayer
              nodes={d().nodes}
              edges={d().edges}
              selectedEdgeId={local.selectedEdgeId}
              draftWire={local.draftWire}
              onSelectEdge={(edgeId) => {
                local.onSelectEdge(edgeId);
                local.onSelectNode(null);
              }}
            />
            <For each={d().nodes}>
              {(node: FlowNode) => {
                const step = () => local.stepStates[node.id];
                const edgeCount = () =>
                  d().edges.filter((e) => e.from === node.id || e.to === node.id).length;
                return (
                  <FlowCard
                    node={node}
                    icon={local.nodeCatalogIcon(node.kind)}
                    fallbackDescription={local.nodeCatalogDesc(node.kind)}
                    durationMs={step()?.duration_ms ?? step()?.output?.duration_ms}
                    connectedEdgeCount={edgeCount()}
                    zoom={local.zoom}
                    selected={local.selectedId === node.id}
                    status={step()?.status}
                    wiringFrom={local.draftWire !== null && local.draftWire.fromNodeId !== node.id}
                    onSelect={(id) => {
                      local.onSelectNode(id);
                      local.onSelectEdge(null);
                    }}
                    onInspect={local.onInspectNode}
                    onTestFire={local.onTestFire}
                    onDuplicate={local.onDuplicateNode}
                    onDisconnect={local.onDisconnectNode}
                    onCopyId={(id) => {
                      void writeClipboardText(id).then(() => toast.success(`Copied ${id}`));
                    }}
                    onMove={local.onMoveNode}
                    onDelete={local.onDeleteNode}
                    onStartWire={local.onStartWire}
                    onBeginClickWire={local.onBeginClickWire}
                    onCompleteWire={local.onCompleteWire}
                  />
                );
              }}
            </For>
          </div>
        )}
      </Show>

      <FlowCanvasControls
        zoom={local.zoom}
        onZoomOut={local.onZoomOut}
        onZoomIn={local.onZoomIn}
        onFit={local.onFit}
        onAutoLayout={local.onAutoLayout}
      />
    </div>
  );
}
