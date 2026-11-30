import { beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  resetMockQuickReachDB,
  setMockResolvedIconsForTest,
  setMockRunningForTest,
} from '../../lib/api/mock/mock-quick-reach';
import {
  buildIconLookupKey,
  buildRepoFileRefPayload,
  FABRIK_FILE_REF_MIME,
} from '../../lib/launcher';
import {
  normalizeProjectKey,
  resetQuickReachStoreForTest,
  useQuickReachStore,
} from '../../stores/quick-reach-store';
import { DropScratchpadDrawer } from '../drop-scratchpad/drop-scratchpad-drawer';
import { QuickReachPanel } from './quick-reach-panel';

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

describe('QuickReachPanel & DropScratchpadDrawer integration', () => {
  beforeEach(() => {
    localStorage.clear();
    resetMockQuickReachDB();
    resetQuickReachStoreForTest();
  });

  test('renders Quick Reach below Drop inside expanded left sidebar and switches Shortcuts/Stacks', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DropScratchpadDrawer items={[]} open={true} repoPath="C:\\Arbeit\\fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      expect(host.textContent).toContain('Drop');
      expect(host.textContent).toContain('Quick Reach');
      expect(host.textContent).toContain('Fabrik Workspace');

      const stacksBtn = Array.from(
        host.querySelectorAll<HTMLElement>('button, div.rounded-control'),
      ).find((b) => b.textContent?.trim().startsWith('Stacks'));
      expect(stacksBtn).toBeDefined();
      stacksBtn?.click();
      await flushMicrotasks();

      expect(host.textContent).toContain('Dev Environment');
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('collapsed left rail exposes pinned Quick Reach items for 1-click launch', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DropScratchpadDrawer items={[]} open={false} repoPath="C:\\Arbeit\\fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const rail = host.querySelector('[data-testid="quick-reach-collapsed-rail"]');
      expect(rail).not.toBeNull();

      const launchBtn = rail?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch Fabrik Workspace"]',
      );
      expect(launchBtn).not.toBeNull();

      const store = useQuickReachStore();
      const beforeCount = store.state.items().find((i) => i.id === 'qri-repo')?.use_count ?? 0;
      launchBtn?.click();
      await flushMicrotasks();
      const afterCount = store.state.items().find((i) => i.id === 'qri-repo')?.use_count ?? 0;
      expect(afterCount).toBe(beforeCount + 1);
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('QuickReachPanel filters shortcuts by query and scope', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const input = host.querySelector<HTMLInputElement>('input[aria-label="Filter Quick Reach"]');
      expect(input).not.toBeNull();
      if (input !== null) {
        input.value = 'DESIGN';
        input.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      await flushMicrotasks();
      expect(host.textContent).toContain('DESIGN.md');
      expect(host.textContent).not.toContain('Fabrik Workspace');

      if (input !== null) {
        input.value = '';
        input.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      await flushMicrotasks();
      const globalBtn = Array.from(
        host.querySelectorAll<HTMLElement>('button, div.rounded-control'),
      ).find((b) => b.textContent?.trim() === 'Global');
      expect(globalBtn).toBeDefined();
      globalBtn?.click();
      await flushMicrotasks();
      expect(host.textContent).toContain('Fabrik Workspace');

      const projectBtn = Array.from(
        host.querySelectorAll<HTMLElement>('button, div.rounded-control'),
      ).find((b) => b.textContent?.trim() === 'fabrik');
      expect(projectBtn).toBeDefined();
      projectBtn?.click();
      await flushMicrotasks();
      expect(host.textContent).not.toContain('Fabrik Workspace');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders extracted native OS icon <img> for .exe binary items when auto-detected', async () => {
    const store = useQuickReachStore();
    const fakePngDataUrl =
      'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=';
    setMockResolvedIconsForTest({
      [buildIconLookupKey('binary', 'C:\\Apps\\CustomTool.exe', '')]: fakePngDataUrl,
    });
    await store.actions.upsertItem({
      label: 'CustomTool',
      kind: 'binary',
      target: 'C:\\Apps\\CustomTool.exe',
      icon: '',
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const img = host.querySelector<HTMLImageElement>('img');
      expect(img).not.toBeNull();
      expect(img?.getAttribute('src')).toBe(fakePngDataUrl);
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('exposes Wails data-file-drop-target zones and ingests dropped repo files and rail drops without leaking to Drop', async () => {
    const droppedToDrop: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <DropScratchpadDrawer
          items={[]}
          open={true}
          repoPath="C:\\Arbeit\\fabrik"
          onDropItems={(bodies) => droppedToDrop.push(...bodies)}
        />
      ),
      host,
    );
    try {
      await flushMicrotasks();
      const qrSection = host.querySelector<HTMLElement>(
        '[data-file-drop-target="true"][data-drop-zone="quick-reach"][data-group-id=""]',
      );
      expect(qrSection).not.toBeNull();

      const customGroupDrop = host.querySelector<HTMLElement>(
        '[data-file-drop-target="true"][data-drop-zone="quick-reach"][data-group-id="qrg-tools"]',
      );
      expect(customGroupDrop).not.toBeNull();

      const payload = buildRepoFileRefPayload('C:\\Arbeit\\fabrik', 'gui/main.go', false);
      const dropEv = new window.Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(dropEv, 'dataTransfer', {
        value: {
          types: [FABRIK_FILE_REF_MIME],
          files: [],
          getData: (mime: string) => (mime === FABRIK_FILE_REF_MIME ? payload : ''),
        },
      });
      customGroupDrop?.dispatchEvent(dropEv);
      await flushMicrotasks();

      const store = useQuickReachStore();
      const added = store.state
        .items()
        .find((it) => it.target === 'C:\\Arbeit\\fabrik\\gui\\main.go');
      expect(added).toBeDefined();
      expect(added?.group_id).toBe('qrg-tools');
      expect(droppedToDrop).toEqual([]);
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders staggered 3-step stack icon and supports toggling stack scope', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    const stack = store.state.stacks()[0];
    expect(stack).toBeDefined();
    if (stack !== undefined) {
      await store.actions.upsertStackAction({
        stack_id: stack.id,
        name: 'API Binary',
        action_type: 'binary',
        config_json: JSON.stringify({ target: 'C:\\Apps\\HEDAS-API.exe' }),
      });
      await store.actions.upsertStackAction({
        stack_id: stack.id,
        name: 'Logger',
        action_type: 'cli',
        config_json: JSON.stringify({ target: 'bun run dev' }),
      });
    }

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const stacksBtn = Array.from(
        host.querySelectorAll<HTMLElement>('button, div.rounded-control'),
      ).find((b) => b.textContent?.trim().startsWith('Stacks'));
      stacksBtn?.click();
      await flushMicrotasks();

      const icons = host.querySelectorAll('span.i-catppuccin-exe, span.i-catppuccin-bun');
      expect(icons.length).toBeGreaterThanOrEqual(2);

      if (stack !== undefined) {
        await store.actions.upsertStack({
          ...stack,
          project_key: normalizeProjectKey('C:\\Arbeit\\fabrik'),
        });
        const loggerStep = store.state.actions().find((a) => a.name === 'Logger');
        expect(loggerStep).toBeDefined();
        if (loggerStep !== undefined) {
          setMockRunningForTest([
            {
              id: '555-1',
              stack_id: stack.id,
              action_id: loggerStep.id,
              action_name: 'Logger',
              pid: 555,
              run_id: 'run-1',
              command: 'bun.exe',
              working_dir: 'C:\\Arbeit\\fabrik',
              started_at: '2026-11-26T17:10:00Z',
              status: 'running',
              ports: [
                {
                  port: 8888,
                  protocol: 'tcp',
                  address: '0.0.0.0',
                  pid: 555,
                  url: 'http://localhost:8888',
                },
              ],
            },
          ]);
          await store.actions.refreshRunning();
        }
        await flushMicrotasks();
        const toggleStackBtn = host.querySelector<HTMLButtonElement>(
          'button[aria-label^="Toggle stack"]',
        );
        expect(toggleStackBtn).not.toBeNull();
        toggleStackBtn?.click();
        await flushMicrotasks();
        expect(host.textContent).toContain('fabrik');
        expect(host.textContent).toContain(':8888');
      }
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('minimized Quick Reach panel renders small fast-reach icons for shortcuts and stacks and allocates collapsed split height', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <DropScratchpadDrawer items={[]} open={true} repoPath="C:\\Arbeit\\fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();

      const collapseBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Collapse Quick Reach"]',
      );
      expect(collapseBtn).not.toBeNull();
      collapseBtn?.click();
      await flushMicrotasks();

      const minimizedBar = host.querySelector('[data-testid="quick-reach-minimized-bar"]');
      expect(minimizedBar).not.toBeNull();

      const splitPane1 = host.querySelector<HTMLElement>('[data-testid="split-pane-1"]');
      expect(splitPane1?.style.minHeight).toBe('5rem');

      const repoBtn = minimizedBar?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch Fabrik Workspace"]',
      );
      const designBtn = minimizedBar?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch DESIGN.md"]',
      );
      expect(repoBtn).not.toBeNull();
      expect(designBtn).not.toBeNull();

      const store = useQuickReachStore();
      const beforeCount = store.state.items().find((i) => i.id === 'qri-design')?.use_count ?? 0;
      designBtn?.click();
      await flushMicrotasks();
      const afterCount = store.state.items().find((i) => i.id === 'qri-design')?.use_count ?? 0;
      expect(afterCount).toBe(beforeCount + 1);

      store.actions.setPanelTab('stacks');
      await flushMicrotasks();
      const stackBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="quick-reach-minimized-bar"] button[aria-label="Quick launch stack Dev Environment"]',
      );
      expect(stackBtn).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('collapsed Quick Reach group renders small fast-reach icons for its items', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    store.actions.toggleGroupCollapsed('qrg-folders');
    await flushMicrotasks();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const groupMiniBar = host.querySelector(
        '[data-testid="quick-reach-group-minimized-qrg-folders"]',
      );
      expect(groupMiniBar).not.toBeNull();
      const designBtn = groupMiniBar?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch DESIGN.md"]',
      );
      expect(designBtn).not.toBeNull();

      const beforeCount = store.state.items().find((i) => i.id === 'qri-design')?.use_count ?? 0;
      designBtn?.click();
      await flushMicrotasks();
      const afterCount = store.state.items().find((i) => i.id === 'qri-design')?.use_count ?? 0;
      expect(afterCount).toBe(beforeCount + 1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('all Quick Reach kinds (files, folders, binaries, commands, urls, stacks) show collapsed icons on rail and minimized bar', async () => {
    const store = useQuickReachStore();
    const fakePngDataUrl =
      'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=';
    setMockResolvedIconsForTest({
      [buildIconLookupKey('binary', 'C:\\Apps\\Runner.exe', '')]: fakePngDataUrl,
    });
    const saved = await store.actions.upsertItem({
      label: 'Runner',
      kind: 'binary',
      target: 'C:\\Apps\\Runner.exe',
      icon: '',
      pinned_to_rail: false,
    });
    await store.actions.upsertItem({
      label: 'Docs Site',
      kind: 'url',
      target: 'https://example.com',
      pinned_to_rail: false,
    });
    await store.actions.upsertItem({
      label: 'Git Status',
      kind: 'command',
      target: 'git status',
      pinned_to_rail: false,
    });
    expect(saved).not.toBeNull();

    const railHost = document.createElement('div');
    document.body.appendChild(railHost);
    const disposeRail = render(
      () => <DropScratchpadDrawer items={[]} open={false} repoPath="C:\\Arbeit\\fabrik" />,
      railHost,
    );
    try {
      await flushMicrotasks();
      const rail = railHost.querySelector('[data-testid="quick-reach-collapsed-rail"]');
      expect(
        rail?.querySelector('button[aria-label="Quick launch Fabrik Workspace"]'),
      ).not.toBeNull();
      expect(rail?.querySelector('button[aria-label="Quick launch DESIGN.md"]')).not.toBeNull();
      expect(rail?.querySelector('button[aria-label="Quick launch Docs Site"]')).not.toBeNull();
      expect(rail?.querySelector('button[aria-label="Quick launch Git Status"]')).not.toBeNull();
      expect(
        rail?.querySelector('button[aria-label="Quick launch stack Dev Environment"]'),
      ).not.toBeNull();

      const binBtn = rail?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch Runner"]',
      );
      expect(binBtn).not.toBeNull();
      const binImg = binBtn?.querySelector<HTMLImageElement>('img');
      expect(binImg?.getAttribute('src')).toBe(fakePngDataUrl);

      const beforeCount = store.state.items().find((i) => i.id === saved?.id)?.use_count ?? 0;
      binBtn?.click();
      await flushMicrotasks();
      const afterCount = store.state.items().find((i) => i.id === saved?.id)?.use_count ?? 0;
      expect(afterCount).toBe(beforeCount + 1);
    } finally {
      disposeRail();
      railHost.remove();
    }

    store.actions.setPanelTab('stacks');
    store.actions.setQuickReachCollapsed(true);
    await flushMicrotasks();

    const panelHost = document.createElement('div');
    document.body.appendChild(panelHost);
    const disposePanel = render(
      () => <DropScratchpadDrawer items={[]} open={true} repoPath="C:\\Arbeit\\fabrik" />,
      panelHost,
    );
    try {
      await flushMicrotasks();
      const minBar = panelHost.querySelector('[data-testid="quick-reach-minimized-bar"]');
      expect(
        minBar?.querySelector('button[aria-label="Quick launch Fabrik Workspace"]'),
      ).not.toBeNull();
      expect(minBar?.querySelector('button[aria-label="Quick launch DESIGN.md"]')).not.toBeNull();
      expect(minBar?.querySelector('button[aria-label="Quick launch Docs Site"]')).not.toBeNull();
      expect(minBar?.querySelector('button[aria-label="Quick launch Git Status"]')).not.toBeNull();
      expect(
        minBar?.querySelector('button[aria-label="Quick launch stack Dev Environment"]'),
      ).not.toBeNull();

      const minBinBtn = minBar?.querySelector<HTMLButtonElement>(
        'button[aria-label="Quick launch Runner"]',
      );
      expect(minBinBtn).not.toBeNull();
      expect(minBinBtn?.querySelector('img')?.getAttribute('src')).toBe(fakePngDataUrl);
    } finally {
      disposePanel();
      panelHost.remove();
    }
  });
});
