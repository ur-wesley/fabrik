import { For, Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';

export interface FlowNodeContextMenuProps {
  readonly nodeId: string;
  readonly isTrigger?: boolean;
  readonly outputs: readonly string[];
  readonly connectedEdgeCount: number;
  readonly onInspect?: (id: string) => void;
  readonly onTestFire?: (id: string) => void;
  readonly onDuplicate?: (id: string) => void;
  readonly onBeginClickWire?: (nodeId: string, port: string) => void;
  readonly onDisconnect?: (id: string) => void;
  readonly onCopyId?: (id: string) => void;
  readonly onDelete?: (id: string) => void;
}

export function FlowNodeContextMenu(props: FlowNodeContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'nodeId',
    'isTrigger',
    'outputs',
    'connectedEdgeCount',
    'onInspect',
    'onTestFire',
    'onDuplicate',
    'onBeginClickWire',
    'onDisconnect',
    'onCopyId',
    'onDelete',
  ]);

  return (
    <ContextMenuContent class="min-w-52">
      <Show when={local.onInspect}>
        <ContextMenuItem iconClass="i-mdi-tune" onSelect={() => local.onInspect?.(local.nodeId)}>
          Inspect / Edit Step
        </ContextMenuItem>
      </Show>
      <Show when={local.isTrigger && local.onTestFire}>
        <ContextMenuItem
          iconClass="i-mdi-lightning-bolt-outline"
          onSelect={() => local.onTestFire?.(local.nodeId)}
        >
          Test Fire Trigger
        </ContextMenuItem>
      </Show>
      <Show when={local.onDuplicate}>
        <ContextMenuItem
          iconClass="i-mdi-content-copy"
          shortcut="Mod+D"
          onSelect={() => local.onDuplicate?.(local.nodeId)}
        >
          Duplicate Node
        </ContextMenuItem>
      </Show>
      <Show when={local.onBeginClickWire && local.outputs.length > 0}>
        <For each={local.outputs}>
          {(port) => (
            <ContextMenuItem
              iconClass="i-mdi-vector-polyline-plus"
              onSelect={() => local.onBeginClickWire?.(local.nodeId, port)}
            >
              Connect from {port}
            </ContextMenuItem>
          )}
        </For>
      </Show>
      <Show when={local.onDisconnect}>
        <ContextMenuItem
          iconClass="i-mdi-link-off"
          disabled={local.connectedEdgeCount === 0}
          onSelect={() => local.onDisconnect?.(local.nodeId)}
        >
          Disconnect Edges ({local.connectedEdgeCount})
        </ContextMenuItem>
      </Show>
      <Show when={local.onCopyId}>
        <ContextMenuItem
          iconClass="i-mdi-identifier"
          onSelect={() => local.onCopyId?.(local.nodeId)}
        >
          Copy Node ID
        </ContextMenuItem>
      </Show>
      <Show when={local.onDelete}>
        <ContextMenuSeparator />
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-delete-outline"
          shortcut="Del"
          onSelect={() => local.onDelete?.(local.nodeId)}
        >
          Delete Node
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}
