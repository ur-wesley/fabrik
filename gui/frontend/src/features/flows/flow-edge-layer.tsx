import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import {
  portsForKind,
  type FlowEdge,
  type FlowNode,
  type FlowNodePosition,
} from '../../types/flow';

export interface DraftWire {
  readonly fromNodeId: string;
  readonly fromPort: string;
  readonly toPos: FlowNodePosition;
}

export interface FlowEdgeLayerProps {
  readonly nodes: readonly FlowNode[];
  readonly edges: readonly FlowEdge[];
  readonly selectedEdgeId?: string | null;
  readonly draftWire?: DraftWire | null;
  readonly onSelectEdge?: (id: string) => void;
}

const CARD_WIDTH = 224;

function outputPortPos(node: FlowNode, port: string): FlowNodePosition {
  const outputs = portsForKind(node.kind).outputs;
  const idx = Math.max(0, outputs.indexOf(port));
  return {
    x: node.position.x + CARD_WIDTH,
    y: node.position.y + 28 + idx * 24,
  };
}

function inputPortPos(node: FlowNode): FlowNodePosition {
  return {
    x: node.position.x,
    y: node.position.y + 40,
  };
}

function bezierPath(a: FlowNodePosition, b: FlowNodePosition): string {
  const dx = Math.max(48, Math.abs(b.x - a.x) * 0.5);
  return `M ${a.x} ${a.y} C ${a.x + dx} ${a.y}, ${b.x - dx} ${b.y}, ${b.x} ${b.y}`;
}

function edgeStrokeClass(fromPort: string, selected: boolean): string {
  if (selected) return 'stroke-accent';
  if (fromPort === 'fail' || fromPort === 'false') return 'stroke-danger';
  if (fromPort === 'pass' || fromPort === 'approve' || fromPort === 'true') {
    return 'stroke-success';
  }
  return 'stroke-line';
}

export function FlowEdgeLayer(props: FlowEdgeLayerProps): JSX.Element {
  const [local] = splitProps(props, [
    'nodes',
    'edges',
    'selectedEdgeId',
    'draftWire',
    'onSelectEdge',
  ]);
  const nodeMap = createMemo(() => new Map(local.nodes.map((n) => [n.id, n])));

  const draftPath = createMemo(() => {
    const draft = local.draftWire;
    if (!draft) {
      return null;
    }
    const from = nodeMap().get(draft.fromNodeId);
    if (!from) {
      return null;
    }
    const a = outputPortPos(from, draft.fromPort);
    return bezierPath(a, draft.toPos);
  });

  return (
    <svg class="pointer-events-none absolute inset-0 h-full w-full overflow-visible">
      <For each={local.edges}>
        {(edge) => {
          const endpoints = createMemo(() => {
            const map = nodeMap();
            const f = map.get(edge.from);
            const t = map.get(edge.to);
            return f && t ? { from: f, to: t } : null;
          });
          const pathD = createMemo(() => {
            const pair = endpoints();
            if (!pair) return '';
            const a = outputPortPos(pair.from, edge.from_port);
            const b = inputPortPos(pair.to);
            return bezierPath(a, b);
          });
          const isSelected = () => local.selectedEdgeId === edge.id;
          return (
            <Show when={endpoints() !== null}>
              <g>
                <path
                  class={edgeStrokeClass(edge.from_port, isSelected())}
                  d={pathD()}
                  fill="none"
                  stroke-width={isSelected() ? '2.5' : '1.75'}
                />
                <path
                  class="pointer-events-auto cursor-pointer"
                  d={pathD()}
                  fill="none"
                  stroke="transparent"
                  stroke-width="14"
                  onClick={(e) => {
                    e.stopPropagation();
                    local.onSelectEdge?.(edge.id);
                  }}
                />
              </g>
            </Show>
          );
        }}
      </For>
      <Show when={draftPath()}>
        {(d) => (
          <path class="stroke-accent" d={d()} fill="none" stroke-dasharray="5 4" stroke-width="2" />
        )}
      </Show>
    </svg>
  );
}
