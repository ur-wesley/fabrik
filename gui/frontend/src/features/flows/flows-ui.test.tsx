import { beforeEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { clearDelegatedEvents, delegateEvents, render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type {
  FlowDefinition,
  FlowEdge,
  FlowNode,
  WorkflowRecord,
  WorkflowRunRecord,
} from '../../types/flow';
import { FlowCard } from './flow-card';
import { FlowEdgeLayer } from './flow-edge-layer';
import { FlowInspectorDrawer } from './flow-inspector-drawer';
import { FlowNodeConfigFields } from './flow-node-config-fields';
import { FlowOverviewInspector } from './flow-overview-inspector';
import { FlowPaletteDrawer } from './flow-palette-drawer';
import { FlowPanelToggles } from './flow-panel-toggles';
import { FlowRunControls } from './flow-run-controls';
import { FlowSwitcherPopover } from './flow-switcher-popover';
import { MachineCiFlowsCard } from './machine-ci-flows-card';
import { validateFlowDefinition } from '../../stores/flow-store-helpers';

let container: HTMLElement;
beforeEach(() => {
  document.body.innerHTML = '';
  container = document.createElement('div');
  document.body.appendChild(container);
});

const sampleDef: FlowDefinition = {
  id: 'flow-local-ci-gate',
  slug: 'local-ci-gate',
  title: 'Local Machine CI',
  description: 'Runs local stack tests and sends desktop notification.',
  category: 'Machine CI',
  nodes: [
    {
      id: 'n_gate',
      kind: 'control.quality_gate',
      title: 'Auto-Detect Stack Gates',
      description: 'Checks Go and Bun tests locally.',
      position: { x: 100, y: 100 },
      config: { auto_detect: true, profile: 'full' },
    },
  ],
  edges: [],
};

const sampleWorkflows: readonly WorkflowRecord[] = [
  {
    id: 'fw-1',
    slug: 'local-ci-gate',
    title: 'Local Machine CI',
    description: 'Runs local stack tests and sends desktop notification.',
    scope: 'preset',
    definition_json: JSON.stringify(sampleDef),
  },
];

describe('Flow Studio description & Machine CI components', () => {
  test('FlowCard renders node description summary', () => {
    const firstNode = sampleDef.nodes[0];
    if (!firstNode) throw new Error('expected sample node');
    const dispose = render(
      () => <FlowCard node={firstNode} icon="i-mdi-check-decagram-outline" />,
      container,
    );
    expect(container.textContent).toContain('Auto-Detect Stack Gates');
    expect(container.textContent).toContain('Checks Go and Bun tests locally.');
    dispose();
  });

  test('FlowInspectorDrawer shows workflow overview with editable description and recent runs', () => {
    let editedDesc = '';
    const runs: readonly WorkflowRunRecord[] = [
      {
        id: 'wr-1',
        workflow_id: 'fw-1',
        repo_path: '/repo',
        trigger_kind: 'manual',
        trigger_ref: '',
        status: 'passed',
        current_node_id: '',
        created_at: '2026-11-25T18:00:00Z',
        updated_at: '2026-11-25T18:00:05Z',
      },
    ];
    const dispose = render(
      () => (
        <FlowInspectorDrawer
          open={true}
          definition={sampleDef}
          workflowScope="preset"
          node={null}
          skillsCatalog={[]}
          recentRuns={runs}
          onUpdateWorkflowMeta={(patch) => {
            if (patch.description !== undefined) editedDesc = patch.description;
          }}
          onUpdateNode={() => undefined}
          onDeleteNode={() => undefined}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Workflow Overview');
    expect(container.textContent).toContain('wr-1');
    const textareas = container.querySelectorAll('textarea');
    expect(textareas.length).toBeGreaterThanOrEqual(1);
    const descBox = textareas[0] as HTMLTextAreaElement;
    descBox.value = 'Updated local CI description';
    descBox.dispatchEvent(new window.Event('input', { bubbles: true }));
    expect(editedDesc).toBe('Updated local CI description');
    dispose();
  });

  test('FlowSwitcherPopover opens and displays preset descriptions', async () => {
    let picked = '';
    const dispose = render(
      () => (
        <FlowSwitcherPopover
          workflows={sampleWorkflows}
          catalogPresets={[
            {
              slug: 'local-ci-gate',
              title: 'Local Machine CI',
              description: 'Runs local stack tests and sends desktop notification.',
              category: 'Machine CI',
            },
          ]}
          activeSlug="local-ci-gate"
          onSelect={(slug) => {
            picked = slug;
          }}
        />
      ),
      container,
    );
    const trigger = container.querySelector('button[aria-label="Active workflow"]');
    expect(trigger).not.toBeNull();
    (trigger as HTMLButtonElement).click();
    expect(document.body.textContent).toContain(
      'Runs local stack tests and sends desktop notification.',
    );
    expect(document.body.textContent).toContain('Machine CI');
    const optionButtons = Array.from(document.body.querySelectorAll('button')).filter((b) =>
      b.textContent?.includes('1 step'),
    );
    expect(optionButtons.length).toBeGreaterThanOrEqual(1);
    (optionButtons[0] as HTMLButtonElement).click();
    expect(picked).toBe('local-ci-gate');
    dispose();
    await new Promise((r) => setTimeout(r, 20));
  });

  test('MachineCiFlowsCard renders section header and Open Flows action', () => {
    let opened = false;
    const dispose = render(
      () => (
        <MachineCiFlowsCard
          repoPath="/repo"
          onOpenFlows={() => {
            opened = true;
          }}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Machine CI Flows');
    const openBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Open Flows'),
    );
    expect(openBtn).not.toBeUndefined();
    (openBtn as HTMLButtonElement).click();
    expect(opened).toBe(true);
    dispose();
  });

  test('FlowCard right-click opens themed node context menu with edit actions', async () => {
    const firstNode = sampleDef.nodes[0];
    if (!firstNode) throw new Error('expected sample node');
    const calls: string[] = [];
    const dispose = render(
      () => (
        <FlowCard
          node={firstNode}
          icon="i-mdi-check-decagram-outline"
          connectedEdgeCount={2}
          onInspect={(id) => calls.push(`inspect:${id}`)}
          onDuplicate={(id) => calls.push(`duplicate:${id}`)}
          onBeginClickWire={(id, port) => calls.push(`wire:${id}:${port}`)}
          onDisconnect={(id) => calls.push(`disconnect:${id}`)}
          onCopyId={(id) => calls.push(`copy:${id}`)}
          onDelete={(id) => calls.push(`delete:${id}`)}
        />
      ),
      container,
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const card = container.querySelector('[data-node-id="n_gate"]');
      expect(card).not.toBeNull();
      const ev = new window.MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 120,
        clientY: 120,
      });
      (card as HTMLElement).dispatchEvent(ev);
      expect(ev.defaultPrevented).toBe(true);

      await new Promise((r) => setTimeout(r, 30));
      const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
      const labels = items.map((i) => i.textContent ?? '');
      expect(labels.some((l) => l.includes('Inspect / Edit Step'))).toBe(true);
      expect(labels.some((l) => l.includes('Duplicate Node'))).toBe(true);
      expect(labels.some((l) => l.includes('Connect from pass'))).toBe(true);
      expect(labels.some((l) => l.includes('Connect from fail'))).toBe(true);
      expect(labels.some((l) => l.includes('Disconnect Edges (2)'))).toBe(true);
      expect(labels.some((l) => l.includes('Copy Node ID'))).toBe(true);
      expect(labels.some((l) => l.includes('Delete Node'))).toBe(true);

      const dupItem = items.find((i) => i.textContent?.includes('Duplicate Node'));
      expect(dupItem).not.toBeUndefined();
      (dupItem as Element).dispatchEvent(
        new window.PointerEvent('pointerup', { bubbles: true, button: 0 }),
      );
      await new Promise((r) => setTimeout(r, 20));
      expect(calls).toContain('duplicate:n_gate');
    } finally {
      uninstall();
      dispose();
      await new Promise((r) => setTimeout(r, 20));
    }
  });

  test('FlowEdgeLayer updates SVG path reactively when nodes move and when edge selection changes', () => {
    const initialNodes: readonly FlowNode[] = [
      { id: 'n1', kind: 'trigger.manual', title: 'Start', position: { x: 80, y: 100 } },
      { id: 'n2', kind: 'control.quality_gate', title: 'Gate', position: { x: 400, y: 100 } },
    ];
    const edges: readonly FlowEdge[] = [
      { id: 'e1', from: 'n1', from_port: 'out', to: 'n2', to_port: 'in' },
    ];
    const [nodes, setNodes] = createSignal(initialNodes);
    const [selectedEdgeId, setSelectedEdgeId] = createSignal<string | null>(null);

    const dispose = render(
      () => <FlowEdgeLayer nodes={nodes()} edges={edges} selectedEdgeId={selectedEdgeId()} />,
      container,
    );

    const paths = () => container.querySelectorAll('svg g path');
    expect(paths().length).toBe(2);
    const beforeD = paths()[0]?.getAttribute('d');
    expect(beforeD).toBe('M 304 128 C 352 128, 352 140, 400 140');
    expect(paths()[0]?.getAttribute('stroke-width')).toBe('1.75');

    setNodes([
      { id: 'n1', kind: 'trigger.manual', title: 'Start', position: { x: 80, y: 100 } },
      { id: 'n2', kind: 'control.quality_gate', title: 'Gate', position: { x: 560, y: 220 } },
    ]);
    setSelectedEdgeId('e1');

    const afterD = paths()[0]?.getAttribute('d');
    expect(afterD).not.toBe(beforeD);
    expect(afterD).toBe('M 304 128 C 432 128, 432 260, 560 260');
    expect(paths()[0]?.getAttribute('stroke-width')).toBe('2.5');
    dispose();
  });

  test('FlowPanelToggles groups Palette and Inspector visibility with aria-pressed state', () => {
    const toggled: string[] = [];
    const dispose = render(
      () => (
        <FlowPanelToggles
          paletteOpen={true}
          inspectorOpen={false}
          onTogglePalette={() => toggled.push('palette')}
          onToggleInspector={() => toggled.push('inspector')}
        />
      ),
      container,
    );
    const group = container.querySelector('[role="group"][aria-label="Flow panels"]');
    expect(group).not.toBeNull();
    const paletteBtn = container.querySelector('button[aria-label="Palette"]');
    const inspectorBtn = container.querySelector('button[aria-label="Inspector"]');
    expect(paletteBtn?.getAttribute('aria-pressed')).toBe('true');
    expect(inspectorBtn?.getAttribute('aria-pressed')).toBe('false');
    (paletteBtn as HTMLButtonElement).click();
    (inspectorBtn as HTMLButtonElement).click();
    expect(toggled).toEqual(['palette', 'inspector']);
    dispose();
  });

  test('FlowRunControls hides target issue picker on repo-only flows and shows it on issue-aware flows', () => {
    const [usesIssue, setUsesIssue] = createSignal(false);
    let ran = 0;
    const dispose = render(
      () => (
        <FlowRunControls
          repoPath="/repo"
          activeSlug="local-ci-gate"
          runStatus={null}
          usesIssue={usesIssue()}
          issueId=""
          onIssueIdChange={() => undefined}
          onRun={() => {
            ran += 1;
          }}
        />
      ),
      container,
    );
    expect(container.querySelector('[aria-label="Target issue"]')).toBeNull();
    setUsesIssue(true);
    expect(container.querySelector('[aria-label="Target issue"]')).not.toBeNull();
    const runBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Run'),
    );
    expect(runBtn).not.toBeUndefined();
    (runBtn as HTMLButtonElement).click();
    expect(ran).toBe(1);
    dispose();
  });

  test('FlowCard right-click opens context menu even when installed after native contextmenu suppression', async () => {
    const firstNode = sampleDef.nodes[0];
    if (!firstNode) throw new Error('expected sample node');

    // Reset prior test delegations, then mirror FabrikGuiRoot.onMount:
    // pre-delegate `contextmenu` before suppressing native menus, then lazy-mount FlowCard.
    clearDelegatedEvents();
    delegateEvents(['contextmenu']);
    const uninstall = installNativeContextMenuSuppression();
    const dispose = render(
      () => (
        <FlowCard
          node={firstNode}
          icon="i-mdi-check-decagram-outline"
          connectedEdgeCount={1}
          onInspect={() => undefined}
          onDuplicate={() => undefined}
          onDelete={() => undefined}
        />
      ),
      container,
    );
    try {
      const card = container.querySelector('[data-node-id="n_gate"]');
      expect(card).not.toBeNull();
      const ev = new window.MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 160,
        clientY: 160,
      });
      (card as HTMLElement).dispatchEvent(ev);
      expect(ev.defaultPrevented).toBe(true);

      await new Promise((r) => setTimeout(r, 30));
      const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
      expect(items.some((i) => i.textContent?.includes('Inspect / Edit Step'))).toBe(true);
      expect(items.some((i) => i.textContent?.includes('Delete Node'))).toBe(true);
    } finally {
      dispose();
      uninstall();
      await new Promise((r) => setTimeout(r, 20));
    }
  });

  test('FlowPaletteDrawer does not double-prefix subagent.* agent ids', () => {
    const added: string[] = [];
    const dispose = render(
      () => (
        <FlowPaletteDrawer
          open={true}
          agents={[
            {
              id: 'subagent.builder',
              title: 'Builder',
              category: 'Implementation',
              execution_lane: 'sequential',
              description: 'TDD builder',
              icon: 'i-mdi-hammer-wrench',
            },
          ]}
          nativeTools={[]}
          skills={[]}
          filter=""
          selectedNodeId={null}
          onFilter={() => undefined}
          onAddNode={(kind) => added.push(kind)}
          onToggleSkill={() => undefined}
        />
      ),
      container,
    );
    const btn = container.querySelector('[role="button"][aria-label="Builder"]');
    expect(btn).not.toBeNull();
    (btn as HTMLElement).click();
    expect(added).toEqual(['subagent.builder']);
    dispose();
  });

  test('FlowNodeConfigFields renders typed fields for memory_ops and foreach_issue', () => {
    const memUpdates: Record<string, unknown>[] = [];
    const dispose = render(
      () => (
        <FlowNodeConfigFields
          node={{
            id: 'n_mem',
            kind: 'fabrik.memory_ops',
            title: 'Save Memory',
            position: { x: 0, y: 0 },
            config: { op: 'save', title: 'Initial' },
          }}
          onUpdateConfig={(next) => memUpdates.push(next)}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Observation Title');
    const input = container.querySelector('input');
    expect(input).not.toBeNull();
    if (input) {
      input.value = 'Updated Title';
      input.dispatchEvent(new window.Event('input', { bubbles: true }));
    }
    expect(memUpdates[0]?.title).toBe('Updated Title');
    dispose();

    const dispose2 = render(
      () => (
        <FlowNodeConfigFields
          node={{
            id: 'n_fe',
            kind: 'control.foreach_issue',
            title: 'Each Issue',
            position: { x: 0, y: 0 },
            config: { mode: 'iterate', kind: 'task', max_items: 5 },
          }}
          onUpdateConfig={() => undefined}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Issue Kind Filter');
    expect(container.textContent).toContain('Max Items');
    dispose2();
  });

  test('validateFlowDefinition catches double-prefix, missing command, and forward cycles', () => {
    const bad = validateFlowDefinition({
      id: 'flow-bad',
      slug: 'bad',
      title: 'Bad',
      description: '',
      nodes: [
        {
          id: 'n1',
          kind: 'subagent.subagent.builder',
          title: 'Bad Agent',
          position: { x: 0, y: 0 },
        },
        {
          id: 'n2',
          kind: 'connector.app_cli',
          title: 'Empty CLI',
          position: { x: 200, y: 0 },
        },
      ],
      edges: [
        { id: 'e1', from: 'n1', from_port: 'out', to: 'n2', to_port: 'in' },
        { id: 'e2', from: 'n2', from_port: 'out', to: 'n1', to_port: 'in' },
      ],
    });
    expect(bad.valid).toBe(false);
    expect(bad.errors.map((e) => e.code)).toContain('double_subagent_prefix');
    expect(bad.errors.map((e) => e.code)).toContain('missing_command');
    expect(bad.errors.map((e) => e.code)).toContain('cycle');
  });

  test('FlowOverviewInspector displays validation checks and selects failing node on click', () => {
    const selected: string[] = [];
    const dispose = render(
      () => (
        <FlowOverviewInspector
          definition={sampleDef}
          validation={{
            valid: false,
            errors: [
              {
                severity: 'error',
                code: 'missing_command',
                node_id: 'n_gate',
                message: 'Missing command on n_gate',
              },
            ],
            warnings: [],
          }}
          onSelectNode={(id) => selected.push(id)}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('1 error(s)');
    const errBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Missing command on n_gate'),
    );
    expect(errBtn).not.toBeUndefined();
    (errBtn as HTMLButtonElement).click();
    expect(selected).toEqual(['n_gate']);
    dispose();
  });
});
