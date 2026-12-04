import { okAsync } from '@ur-wesley/ts-prelude/result';
import { beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { clearDelegatedEvents, delegateEvents, render } from 'solid-js/web';
import { api } from '../../lib/api';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type {
  FlowDefinition,
  FlowEdge,
  FlowNode,
  WorkflowRecord,
  WorkflowRunRecord,
} from '../../types/flow';
import { FlowCard } from './flow-card';
import { FlowDispatchDialog } from './flow-dispatch-dialog';
import { FlowEdgeLayer } from './flow-edge-layer';
import { FlowEnabledView } from './flow-enabled-view';
import { FlowInspectorDrawer } from './flow-inspector-drawer';
import { FlowNodeConfigFields } from './flow-node-config-fields';
import { FlowOverviewInspector } from './flow-overview-inspector';
import { FlowPaletteDrawer } from './flow-palette-drawer';
import { FlowPanelToggles } from './flow-panel-toggles';
import { FlowRunControls } from './flow-run-controls';
import { FlowRunsView } from './flow-runs-view';
import { FlowStudioHeader } from './flow-studio-header';
import { FlowToolbar } from './flow-toolbar';
import { FlowSwitcherPopover } from './flow-switcher-popover';
import { FlowTriggerStatusPopover } from './flow-trigger-status-popover';
import { FlowYamlEditor } from './flow-yaml-editor';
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
    const firstBtn = optionButtons[0] as HTMLButtonElement;
    expect(firstBtn.className).toContain('items-start');
    expect(firstBtn.className).toContain('text-left');
    firstBtn.click();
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

  test('FlowNodeConfigFields renders visual trigger editors for all 6 trigger kinds', () => {
    const kinds: readonly string[] = [
      'trigger.manual',
      'trigger.git_hook',
      'trigger.file_watch',
      'trigger.schedule',
      'trigger.webhook_event',
      'trigger.fabrik_event',
    ];
    for (const kind of kinds) {
      const dispose = render(
        () => (
          <FlowNodeConfigFields
            node={{ id: 'n_t', kind, title: kind, position: { x: 0, y: 0 }, config: {} }}
            workflowSlug="test-flow"
            repoPath="C:\\repo"
            webhookBaseUrl="http://127.0.0.1:49000"
            onUpdateConfig={() => undefined}
            onTestFire={() => undefined}
          />
        ),
        container,
      );
      expect(container.textContent).toContain('Test Fire Trigger');
      dispose();
      container.innerHTML = '';
    }
  });

  test('FlowDispatchDialog validates required inputs and submits values', () => {
    const submitted: Record<string, unknown>[] = [];
    const dispose = render(
      () => (
        <FlowDispatchDialog
          open={true}
          workflowTitle="Deploy Flow"
          inputs={[
            {
              name: 'env',
              label: 'Environment',
              type: 'choice',
              options: ['staging', 'prod'],
              default: 'staging',
            },
            { name: 'tag', label: 'Release Tag', type: 'string', required: true },
          ]}
          onOpenChange={() => undefined}
          onSubmit={(vals) => {
            submitted.push(vals);
          }}
        />
      ),
      container,
    );
    expect(document.body.textContent).toContain('Run Workflow — Deploy Flow');
    const runBtn = Array.from(document.body.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Run Workflow'),
    ) as HTMLButtonElement | undefined;
    expect(runBtn).not.toBeUndefined();
    runBtn?.click();
    expect(submitted).toHaveLength(0);
    expect(document.body.textContent).toContain('is required');

    const tagInput = document.body.querySelector('input') as HTMLInputElement | null;
    expect(tagInput).not.toBeNull();
    if (tagInput) {
      tagInput.value = 'v1.0.0';
      tagInput.dispatchEvent(new window.Event('input', { bubbles: true }));
    }
    runBtn?.click();
    expect(submitted).toEqual([{ env: 'staging', tag: 'v1.0.0' }]);
    dispose();
  });

  test('FlowRunsView renders runs, step timeline, and live streaming stepLogs', () => {
    const dispose = render(
      () => (
        <FlowRunsView
          definition={sampleDef}
          recentRuns={[
            {
              id: 'wr-live-1',
              workflow_id: 'fw-1',
              repo_path: '/repo',
              trigger_kind: 'trigger.git_hook',
              trigger_ref: 'pre-push',
              status: 'running',
              current_node_id: 'n_gate',
              created_at: '2026-12-01T15:00:00Z',
              updated_at: '2026-12-01T15:00:02Z',
            },
          ]}
          selectedRunId="wr-live-1"
          activeRunId="wr-live-1"
          runStatus="running"
          stepStates={{
            n_gate: {
              run_id: 'wr-live-1',
              node_id: 'n_gate',
              node_kind: 'control.quality_gate',
              title: 'Auto-Detect Stack Gates',
              status: 'running',
            },
          }}
          stepLogs={{ n_gate: 'ok  github.com/ur-wesley/fabrik/cli/internal/flowtrigger\n' }}
          onSelectRun={() => undefined}
          onRerun={() => undefined}
          onCancelRun={() => undefined}
          onResumeRun={() => undefined}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('wr-live-1');
    expect(container.textContent).toContain('git_hook (pre-push)');
    expect(container.textContent).toContain('flowtrigger');
    dispose();
  });

  test('FlowTriggerStatusPopover displays armed count and hook sync warning', () => {
    const dispose = render(
      () => (
        <FlowTriggerStatusPopover
          status={{
            running: true,
            host: 'gui',
            port: 49123,
            webhook_base_url: 'http://127.0.0.1:49123',
            armed_count: 2,
            armed_triggers: [],
            git_hooks: {
              repo_path: '/repo',
              hooks_dir: '/repo/.git/hooks',
              hooks: [],
              all_synced: false,
            },
          }}
          events={[]}
          repoPath="/repo"
          onRefresh={() => undefined}
          onInstallHooks={() => undefined}
          onUninstallHooks={() => undefined}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Triggers: 2 armed');
    expect(container.textContent).toContain('Hooks out of sync');
    dispose();
  });

  test('FlowYamlEditor renders Shiki syntax-highlighted YAML tokens, line numbers, and dirty state', async () => {
    const sampleYaml = [
      'id: flow-local-ci-gate',
      'slug: local-ci-gate',
      'title: Local Machine CI',
      'enabled: true',
      'nodes:',
      '  - id: n_gate',
      '    kind: control.quality_gate',
    ].join('\n');
    const spy = spyOn(api, 'canvasWorkflowToYAML').mockImplementation(() => okAsync(sampleYaml));
    const dispose = render(
      () => <FlowYamlEditor definition={sampleDef} onApplyDefinition={() => undefined} />,
      container,
    );
    try {
      const deadline = Date.now() + 4000;
      while (
        container.querySelectorAll('.code-viewer-shiki span[style]').length === 0 &&
        Date.now() < deadline
      ) {
        await new Promise((r) => setTimeout(r, 20));
      }
      const tokenSpans = Array.from(container.querySelectorAll('.code-viewer-shiki span[style]'));
      expect(tokenSpans.length).toBeGreaterThan(0);
      expect(
        tokenSpans.some((s) => (s.getAttribute('style') ?? '').includes('--shiki-light')),
      ).toBe(true);

      const gutter = container.querySelector('[data-testid="yaml-line-gutter"]');
      expect(gutter?.textContent).toContain('1');
      expect(gutter?.textContent).toContain('7');

      const editor = container.querySelector(
        'textarea[aria-label="Workflow YAML editor"]',
      ) as HTMLTextAreaElement | null;
      expect(editor).not.toBeNull();
      const applyBtn = (): HTMLButtonElement | undefined =>
        Array.from(container.querySelectorAll('button')).find((b) =>
          b.textContent?.includes('Apply to Canvas'),
        );
      expect(applyBtn()?.disabled).toBe(true);

      if (editor) {
        editor.value = `${sampleYaml}\n# edited`;
        editor.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      await new Promise((r) => setTimeout(r, 20));
      expect(container.textContent).toContain('Unapplied edits');
      expect(applyBtn()?.disabled).toBe(false);
    } finally {
      spy.mockRestore();
      dispose();
    }
  });

  test('FlowNodeConfigFields renders full Wiki UI options for fabrik.wiki_ops', () => {
    const [node, setNode] = createSignal<FlowNode>({
      id: 'n_wiki',
      kind: 'fabrik.wiki_ops',
      title: 'Wiki Build',
      position: { x: 0, y: 0 },
      config: {
        op: 'build',
        mode: 'ai',
        fresh: false,
        replan: true,
        site: true,
        root_llms_txt: true,
        concurrency: 6,
      },
    });
    const dispose = render(
      () => (
        <FlowNodeConfigFields
          node={node()}
          onUpdateConfig={(next) => setNode((prev) => ({ ...prev, config: next }))}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('AI Wiki');
    expect(container.textContent).toContain('Quick (No AI)');
    expect(container.textContent).toContain('Re-plan');
    expect(container.textContent).toContain('Generate static GitBook HTML site');
    expect(container.textContent).toContain('Also write /llms.txt at repo root');
    expect(container.textContent).toContain('Parallel Page Concurrency');

    setNode((prev) => ({ ...prev, config: { op: 'status', fail_if_stale: true } }));
    expect(container.textContent).toContain('Fail step if wiki is missing or stale');

    setNode((prev) => ({ ...prev, config: { op: 'export_site', site_dir: '.fabrik/site' } }));
    expect(container.textContent).toContain('Site Output Directory');

    setNode((prev) => ({ ...prev, config: { op: 'ask', question: 'How do triggers work?' } }));
    expect(container.textContent).toContain('Question');
    dispose();
  });

  test('FlowNodeConfigFields renders expanded issue_ops, graph_explore, http_request, and foreach_issue options', () => {
    const [node, setNode] = createSignal<FlowNode>({
      id: 'n_issue',
      kind: 'fabrik.issue_ops',
      title: 'Issue Ops',
      position: { x: 0, y: 0 },
      config: { op: 'create', kind: 'bug', priority: 1, title: 'Failure' },
    });
    const dispose = render(
      () => (
        <FlowNodeConfigFields
          node={node()}
          onUpdateConfig={(next) => setNode((prev) => ({ ...prev, config: next }))}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Issue Title');
    expect(container.textContent).toContain('Acceptance Criteria');
    expect(container.textContent).toContain('Labels (comma separated)');

    setNode({
      id: 'n_graph',
      kind: 'fabrik.graph_explore',
      title: 'Graph',
      position: { x: 0, y: 0 },
      config: { mode: 'context360', query: 'RunWorkflow', fail_if_missing: true },
    });
    expect(container.textContent).toContain('Query / Symbol');
    expect(container.textContent).toContain('Fail step if .fabrik/graph.db is missing');

    setNode({
      id: 'n_http',
      kind: 'connector.http_request',
      title: 'Webhook',
      position: { x: 0, y: 0 },
      config: { method: 'POST', url: 'https://example.local', expected_status: 201 },
    });
    expect(container.textContent).toContain('Headers (Key=Value per line)');
    expect(container.textContent).toContain('Request Body');
    expect(container.textContent).toContain('Expected Status Code');
    expect(container.textContent).toContain('Fail step on HTTP 4xx / 5xx status');

    setNode({
      id: 'n_fe',
      kind: 'control.foreach_issue',
      title: 'Loop Issues',
      position: { x: 0, y: 0 },
      config: { mode: 'collect', max_priority: 1 },
    });
    expect(container.textContent).toContain('Max Priority (optional)');
    dispose();
  });

  test('FlowEnabledView lists enabled flows by default, switches to All to toggle paused flows, and opens/runs flows', () => {
    const wfArmed: WorkflowRecord = {
      id: 'fw-armed',
      slug: 'pre-push-hygiene',
      title: 'Pre-Push Hygiene',
      description: 'Runs before git push.',
      scope: 'preset',
      enabled: true,
      definition_json: JSON.stringify({
        id: 'fw-armed',
        slug: 'pre-push-hygiene',
        title: 'Pre-Push Hygiene',
        description: 'Runs before git push.',
        enabled: true,
        nodes: [
          {
            id: 't_hook',
            kind: 'trigger.git_hook',
            title: 'Git Hook',
            position: { x: 0, y: 0 },
            config: { hook: 'pre-push' },
          },
          { id: 'n_gate', kind: 'control.quality_gate', title: 'Gate', position: { x: 200, y: 0 } },
        ],
        edges: [{ id: 'e1', from: 't_hook', from_port: 'out', to: 'n_gate', to_port: 'in' }],
      }),
    };
    const wfPaused: WorkflowRecord = {
      id: 'fw-paused',
      slug: 'auto-wiki',
      title: 'Auto-Wiki Sync',
      description: 'Rebuilds wiki.',
      scope: 'repo',
      enabled: false,
      definition_json: JSON.stringify({
        id: 'fw-paused',
        slug: 'auto-wiki',
        title: 'Auto-Wiki Sync',
        description: 'Rebuilds wiki.',
        nodes: [
          {
            id: 't_sched',
            kind: 'trigger.schedule',
            title: 'Schedule',
            position: { x: 0, y: 0 },
            config: { cron: '0 2 * * *' },
          },
        ],
        edges: [],
      }),
    };

    const [workflowsList, setWorkflowsList] = createSignal<readonly WorkflowRecord[]>([
      wfArmed,
      wfPaused,
    ]);
    const toggled: [string, boolean][] = [];
    const opened: string[] = [];
    const started: string[] = [];

    const dispose = render(
      () => (
        <FlowEnabledView
          workflows={workflowsList()}
          catalogPresets={[]}
          activeSlug="pre-push-hygiene"
          triggerStatus={{
            running: true,
            host: 'gui',
            port: 49000,
            webhook_base_url: 'http://127.0.0.1:49000',
            armed_count: 1,
            armed_triggers: [],
            git_hooks: {
              repo_path: '/repo',
              hooks_dir: '/repo/.git/hooks',
              hooks: [],
              all_synced: true,
            },
          }}
          triggerEvents={[]}
          repoPath="/repo"
          onToggleWorkflowEnabled={(id, en) => {
            toggled.push([id, en]);
            setWorkflowsList((prev) => prev.map((w) => (w.id === id ? { ...w, enabled: en } : w)));
          }}
          onOpenWorkflow={(slug) => opened.push(slug)}
          onRunWorkflow={(wf) => started.push(wf.slug)}
          onRefreshStatus={() => undefined}
          onInstallGitHooks={() => undefined}
        />
      ),
      container,
    );

    expect(container.textContent).toContain('Pre-Push Hygiene');
    expect(container.textContent).toContain('git_hook: pre-push');
    expect(container.textContent).toContain('Auto-Wiki Sync');
    expect(container.textContent).toContain('schedule: 0 2 * * *');
    expect(container.textContent).toContain('Enabled');
    expect(container.textContent).toContain('Disabled');

    const runBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent === 'Run',
    );
    const editBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent === 'Edit',
    );
    runBtn?.click();
    editBtn?.click();
    expect(started).toEqual(['pre-push-hygiene']);
    expect(opened).toEqual(['pre-push-hygiene']);

    const enabledRadio = container.querySelector('input[type="radio"][value="enabled"]');
    expect(enabledRadio).not.toBeNull();
    (enabledRadio as HTMLInputElement).click();
    expect(container.textContent).not.toContain('Auto-Wiki Sync');

    const allRadio = container.querySelector('input[type="radio"][value="all"]');
    expect(allRadio).not.toBeNull();
    (allRadio as HTMLInputElement).click();
    expect(container.textContent).toContain('Auto-Wiki Sync');

    const switches = Array.from(
      container.querySelectorAll('input[type="checkbox"][role="switch"]'),
    );
    expect(switches.length).toBe(2);
    (switches[1] as HTMLInputElement).click();
    expect(toggled).toEqual([['fw-paused', true]]);
    dispose();
  });

  test('FlowStudioHeader displays Flows/Editor/Runs and FlowToolbar adapts between Editor and Runs', () => {
    const pickedTabs: string[] = [];
    const pickedModes: string[] = [];
    const disposeHeader = render(
      () => (
        <FlowStudioHeader
          workflows={sampleWorkflows}
          activeTab="flows"
          hasDefinition
          dirty
          runStatus="running"
          recentRunsCount={3}
          repoPath="/repo"
          triggerStatus={null}
          triggerEvents={[]}
          onChangeTab={(tab) => pickedTabs.push(tab)}
          onToggleNewFlow={() => undefined}
          onSyncRepo={() => undefined}
          onRefreshTriggerStatus={() => undefined}
          onInstallGitHooks={() => undefined}
          onUninstallGitHooks={() => undefined}
        />
      ),
      container,
    );
    expect(container.textContent).toContain('Flows');
    expect(container.textContent).toContain('Editor');
    expect(container.textContent).toContain('Runs');
    expect(container.querySelector('[data-testid="flow-tab-flows"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="flow-tab-runs"]')).not.toBeNull();

    const editorTab = container.querySelector(
      '[data-testid="flow-tab-editor"]',
    ) as HTMLElement | null;
    expect(editorTab).not.toBeNull();
    editorTab?.click();
    expect(pickedTabs).toEqual(['editor']);
    disposeHeader();

    const toolbarHost = document.createElement('div');
    document.body.appendChild(toolbarHost);
    const [tab, setTab] = createSignal<'editor' | 'runs'>('editor');
    const disposeToolbar = render(
      () => (
        <FlowToolbar
          workflows={sampleWorkflows}
          catalogPresets={[]}
          activeSlug="local-ci-gate"
          activeWorkflow={sampleWorkflows[0] ?? null}
          hasDefinition
          activeTab={tab()}
          editorMode="canvas"
          repoPath="/repo"
          dirty={false}
          saving={false}
          runStatus={null}
          usesIssue={false}
          issueId=""
          paletteOpen
          inspectorOpen
          onSelectWorkflow={() => undefined}
          onChangeEditorMode={(m) => pickedModes.push(m)}
          onCloneFlow={() => undefined}
          onSave={() => undefined}
          onDelete={() => undefined}
          onIssueIdChange={() => undefined}
          onRun={() => undefined}
          onCancel={() => undefined}
          onTogglePalette={() => undefined}
          onToggleInspector={() => undefined}
        />
      ),
      toolbarHost,
    );
    expect(toolbarHost.textContent).toContain('Visual');
    expect(toolbarHost.textContent).toContain('YAML');
    const yamlRadio = toolbarHost.querySelector('input[type="radio"][value="yaml"]');
    expect(yamlRadio).not.toBeNull();
    (yamlRadio as HTMLInputElement).click();
    expect(pickedModes).toEqual(['yaml']);

    setTab('runs');
    expect(toolbarHost.textContent).not.toContain('Visual');
    expect(toolbarHost.textContent).not.toContain('Fork');
    expect(toolbarHost.textContent).toContain('Run');
    disposeToolbar();
  });
});
