import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { dispatchPaletteCommand } from '../../lib/palette-events';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import {
  InspectorHeaderActions,
  type InspectorHeaderActionsProps,
} from './inspector-header-actions';
import { useGraphEvents } from './use-graph-events';

// A remote guest holding exactly these capabilities (view is implicit).
async function remoteWith(caps: Capability[]): Promise<void> {
  await makeRemoteActive('office');
  const view = JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal: false,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
  spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    (_env: string, method: string) =>
      resolvedCall(method === '$server.Permissions' ? view : 'null') as never,
  );
  await refreshRemotePermissions();
}

const NOT_PERMITTED = 'Not permitted on the remote machine';

let host: HTMLDivElement | null = null;
let dispose: (() => void) | undefined;

function mount(view: () => unknown): HTMLDivElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => never, host);
  return host;
}

function buttonNamed(root: ParentNode, label: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (b) => b.getAttribute('aria-label') === label || b.textContent?.trim() === label,
  );
}

beforeEach(async () => {
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  dispose?.();
  dispose = undefined;
  host?.remove();
  host = null;
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

// Plain data for the header. The cast narrows only the canvas thought shape.
const headerProps = (): InspectorHeaderActionsProps =>
  ({
    thought: { id: 'n1', kind: 'task', title: 'Ship it', body: '', status: 'open' },
    kind: 'task',
    editing: false,
    confirming: false,
    linkedSessionCount: 0,
    primarySessionId: null,
    splitOpen: false,
    onToggleEdit: () => undefined,
    onUpdateThought: () => undefined,
    onDelete: () => undefined,
    onRequestDelete: () => undefined,
    onToggleSplit: () => undefined,
    onOpenRollup: () => undefined,
  }) as unknown as InspectorHeaderActionsProps;

const header = () => <InspectorHeaderActions {...headerProps()} />;

// Options for useGraphEvents. Members the tested paths read are real; any other accessor
// returns undefined and is never reached on these paths.
function eventOptions(writes: { readonly deleted: string[]; readonly created: string[] }): unknown {
  const base: Record<string, unknown> = {
    appState: { screen: 'graph', canvas: { branchId: '', thoughtId: null } },
    selectedEdgeId: () => null,
    selectedIds: () => new Set<string>(),
    selectedId: () => 'n1',
    deleteThoughtUndo: (id: string) => writes.deleted.push(id),
    deleteSelectedNodes: () => undefined,
    deleteEdgeUndo: () => undefined,
    createThoughtAt: (kind: string) => {
      writes.created.push(kind);
      return Promise.resolve();
    },
    visibleThoughts: () => [],
    thoughts: () => [],
    sessions: () => [],
    activeBoard: () => '',
    pan: () => ({ x: 0, y: 0 }),
    zoom: () => 1,
  };
  return new Proxy(base, {
    get: (target, key: string) => (key in target ? target[key] : () => undefined),
  });
}

function mountGraphEvents(opts: unknown): void {
  mount(() => {
    useGraphEvents(opts as never);
    return <div />;
  });
}

function pressDelete(): void {
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true }));
}

describe('inspector header: edit node and delete node', () => {
  it('disables Edit node and Delete node with a hint without edit on a remote machine', async () => {
    await remoteWith([Capability.CapChat]);
    const root = mount(header);
    const edit = buttonNamed(root, 'Edit node');
    const del = buttonNamed(root, 'Delete node');
    expect(edit?.disabled).toBe(true);
    expect(edit?.title).toBe(NOT_PERMITTED);
    expect(del?.disabled).toBe(true);
    expect(del?.title).toBe(NOT_PERMITTED);
  });

  it('enables Edit node and Delete node with edit on a remote machine', async () => {
    await remoteWith([Capability.CapEdit]);
    const root = mount(header);
    expect(buttonNamed(root, 'Edit node')?.disabled).toBe(false);
    expect(buttonNamed(root, 'Delete node')?.disabled).toBe(false);
  });
});

describe('graph keyboard and palette write shortcuts', () => {
  it('does nothing on Delete without edit on a remote machine', async () => {
    await remoteWith([Capability.CapChat]);
    const writes = { deleted: [] as string[], created: [] as string[] };
    mountGraphEvents(eventOptions(writes));
    pressDelete();
    expect(writes.deleted).toEqual([]);
  });

  it('deletes the selected node on Delete with edit on a remote machine', async () => {
    await remoteWith([Capability.CapEdit]);
    const writes = { deleted: [] as string[], created: [] as string[] };
    mountGraphEvents(eventOptions(writes));
    pressDelete();
    expect(writes.deleted).toEqual(['n1']);
  });

  it('does nothing on the graph-new-node palette command without edit', async () => {
    await remoteWith([Capability.CapChat]);
    const writes = { deleted: [] as string[], created: [] as string[] };
    mountGraphEvents(eventOptions(writes));
    dispatchPaletteCommand({ type: 'graph-new-node', kind: 'task' } as never);
    expect(writes.created).toEqual([]);
  });

  it('creates the node from the palette command with edit on a remote machine', async () => {
    await remoteWith([Capability.CapEdit]);
    const writes = { deleted: [] as string[], created: [] as string[] };
    mountGraphEvents(eventOptions(writes));
    dispatchPaletteCommand({ type: 'graph-new-node', kind: 'task' } as never);
    expect(writes.created).toEqual(['task']);
  });
});
