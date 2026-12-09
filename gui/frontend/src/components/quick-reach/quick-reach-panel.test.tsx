import { beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  getMockCopyCallsForTest,
  resetMockQuickReachDB,
  setMockCopyConflictsForTest,
  setMockResolvedIconsForTest,
  setMockRunningForTest,
} from '../../lib/api/mock/mock-quick-reach';
import {
  buildIconLookupKey,
  buildRepoFileRefPayload,
  FABRIK_DROP_MIME,
  FABRIK_FILE_REF_MIME,
  FABRIK_NATIVE_DRAG_EVENT,
  installNativeDragBridge,
  PointerFileDragOverlay,
  repoFileDragAttrs,
  type NativeDragHoverDetail,
} from '../../lib/launcher';
import { QUICK_REACH_DRAG_MIME } from './use-quick-reach-dir-drop';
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

      const launchBtn = rail?.querySelector<HTMLElement>(
        '[aria-label="Quick launch Fabrik Workspace"]',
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

      const repoBtn = minimizedBar?.querySelector<HTMLElement>(
        '[aria-label="Quick launch Fabrik Workspace"]',
      );
      const designBtn = minimizedBar?.querySelector<HTMLElement>(
        '[aria-label="Quick launch DESIGN.md"]',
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
      const designBtn = groupMiniBar?.querySelector<HTMLElement>(
        '[aria-label="Quick launch DESIGN.md"]',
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
      expect(rail?.querySelector('[aria-label="Quick launch Fabrik Workspace"]')).not.toBeNull();
      expect(rail?.querySelector('[aria-label="Quick launch DESIGN.md"]')).not.toBeNull();
      expect(rail?.querySelector('button[aria-label="Quick launch Docs Site"]')).not.toBeNull();
      expect(rail?.querySelector('button[aria-label="Quick launch Git Status"]')).not.toBeNull();
      expect(
        rail?.querySelector('button[aria-label="Quick launch stack Dev Environment"]'),
      ).not.toBeNull();

      const binBtn = rail?.querySelector<HTMLElement>('[aria-label="Quick launch Runner"]');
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
      expect(minBar?.querySelector('[aria-label="Quick launch Fabrik Workspace"]')).not.toBeNull();
      expect(minBar?.querySelector('[aria-label="Quick launch DESIGN.md"]')).not.toBeNull();
      expect(minBar?.querySelector('button[aria-label="Quick launch Docs Site"]')).not.toBeNull();
      expect(minBar?.querySelector('button[aria-label="Quick launch Git Status"]')).not.toBeNull();
      expect(
        minBar?.querySelector('button[aria-label="Quick launch stack Dev Environment"]'),
      ).not.toBeNull();

      const minBinBtn = minBar?.querySelector<HTMLElement>('[aria-label="Quick launch Runner"]');
      expect(minBinBtn).not.toBeNull();
      expect(minBinBtn?.querySelector('img')?.getAttribute('src')).toBe(fakePngDataUrl);
    } finally {
      disposePanel();
      panelHost.remove();
    }
  });

  test('dropping files onto a Quick Reach directory row or mini icon copies instead of adding a shortcut', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    const initialCount = store.state.items().length;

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

      const dirRow = host.querySelector<HTMLElement>(
        '[data-quick-reach-row="qri-repo"][data-drop-zone="quick-reach-dir"][data-item-id="qri-repo"]',
      );
      expect(dirRow).not.toBeNull();

      const payload = buildRepoFileRefPayload('C:\\OtherRepo', 'notes/todo.md', false);
      const dropEv = new window.Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(dropEv, 'dataTransfer', {
        value: {
          types: [FABRIK_FILE_REF_MIME],
          files: [],
          getData: (mime: string) => (mime === FABRIK_FILE_REF_MIME ? payload : ''),
        },
      });
      dirRow?.dispatchEvent(dropEv);
      await flushMicrotasks();

      expect(getMockCopyCallsForTest()).toEqual([
        {
          itemId: 'qri-repo',
          sources: ['C:\\OtherRepo\\notes\\todo.md'],
          repoPath: 'C:\\\\Arbeit\\\\fabrik',
          conflict: 'ask',
        },
      ]);
      expect(store.state.items().length).toBe(initialCount);
      expect(droppedToDrop).toEqual([]);

      // Drop a DropCard file reference onto collapsed group dir mini-button
      store.actions.toggleGroupCollapsed('qrg-folders');
      await flushMicrotasks();
      const miniDirBtn = host.querySelector<HTMLElement>(
        '[data-testid="quick-reach-group-minimized-qrg-folders"] [data-drop-zone="quick-reach-dir"][data-item-id="qri-repo"]',
      );
      expect(miniDirBtn).not.toBeNull();
      const dropCardPayload = JSON.stringify({
        id: 'd-99',
        body: '@C:\\Temp\\export.csv',
        kind: 'file',
      });
      const miniDropEv = new window.Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(miniDropEv, 'dataTransfer', {
        value: {
          types: [FABRIK_DROP_MIME],
          files: [],
          getData: (mime: string) => (mime === FABRIK_DROP_MIME ? dropCardPayload : ''),
        },
      });
      miniDirBtn?.dispatchEvent(miniDropEv);
      await flushMicrotasks();

      expect(getMockCopyCallsForTest().at(-1)).toEqual({
        itemId: 'qri-repo',
        sources: ['C:\\Temp\\export.csv'],
        repoPath: 'C:\\\\Arbeit\\\\fabrik',
        conflict: 'ask',
      });

      // Dragging a Quick Reach file item onto the Quick Reach dir mini-button copies it
      const qrDropEv = new window.Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(qrDropEv, 'dataTransfer', {
        value: {
          types: [QUICK_REACH_DRAG_MIME],
          files: [],
          getData: (mime: string) => (mime === QUICK_REACH_DRAG_MIME ? 'qri-design' : ''),
        },
      });
      miniDirBtn?.dispatchEvent(qrDropEv);
      await flushMicrotasks();

      expect(getMockCopyCallsForTest().at(-1)).toEqual({
        itemId: 'qri-repo',
        sources: ['C:\\Arbeit\\fabrik\\DESIGN.md'],
        repoPath: 'C:\\\\Arbeit\\\\fabrik',
        conflict: 'ask',
      });
    } finally {
      dispose();
      host.remove();
    }
  });

  test('opens conflict resolution dialog on collision and applies chosen policy', async () => {
    setMockCopyConflictsForTest(['DESIGN.md']);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const dirRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      expect(dirRow).not.toBeNull();

      const payload = buildRepoFileRefPayload('C:\\Other', 'DESIGN.md', false);
      const dropEv = new window.Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(dropEv, 'dataTransfer', {
        value: {
          types: [FABRIK_FILE_REF_MIME],
          files: [],
          getData: (mime: string) => (mime === FABRIK_FILE_REF_MIME ? payload : ''),
        },
      });
      dirRow?.dispatchEvent(dropEv);
      await flushMicrotasks();

      expect(document.body.textContent).toContain('File already exists in Fabrik Workspace');
      expect(document.body.textContent).toContain('DESIGN.md');

      const keepBothBtn = Array.from(document.body.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Keep Both',
      );
      expect(keepBothBtn).toBeDefined();
      setMockCopyConflictsForTest([]);
      keepBothBtn?.click();
      await flushMicrotasks();

      expect(getMockCopyCallsForTest()).toEqual([
        {
          itemId: 'qri-repo',
          sources: ['C:\\Other\\DESIGN.md'],
          repoPath: 'C:\\\\Arbeit\\\\fabrik',
          conflict: 'ask',
        },
        {
          itemId: 'qri-repo',
          sources: ['C:\\Other\\DESIGN.md'],
          repoPath: 'C:\\\\Arbeit\\\\fabrik',
          conflict: 'rename',
        },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('pointer-dragging a declarative Overview file source onto a Quick Reach directory copies it on disk', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let activeDirRow: HTMLElement | null = null;

    const dispose = render(
      () => (
        <>
          <button
            type="button"
            data-testid="overview-file-row"
            {...repoFileDragAttrs('C:\\Other', 'src/hello.ts', false)}
          >
            hello.ts
          </button>
          <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />
          <PointerFileDragOverlay
            getRepoPath={() => 'C:\\Arbeit\\fabrik'}
            getElementsAtPoint={() => (activeDirRow !== null ? [activeDirRow] : [])}
          />
        </>
      ),
      host,
    );
    try {
      await flushMicrotasks();
      const srcBtn = host.querySelector<HTMLElement>('[data-testid="overview-file-row"]');
      const dirRow = host.querySelector<HTMLElement>('[data-quick-reach-row="qri-repo"]');
      expect(srcBtn).not.toBeNull();
      expect(dirRow).not.toBeNull();
      activeDirRow = dirRow;

      const downEv = new window.Event('pointerdown', { bubbles: true, cancelable: true });
      Object.defineProperty(downEv, 'clientX', { value: 10 });
      Object.defineProperty(downEv, 'clientY', { value: 10 });
      Object.defineProperty(downEv, 'button', { value: 0 });
      Object.defineProperty(downEv, 'buttons', { value: 1 });
      srcBtn?.dispatchEvent(downEv);

      const moveEv = new window.Event('pointermove', { bubbles: true, cancelable: true });
      Object.defineProperty(moveEv, 'clientX', { value: 60 });
      Object.defineProperty(moveEv, 'clientY', { value: 60 });
      Object.defineProperty(moveEv, 'buttons', { value: 1 });
      window.dispatchEvent(moveEv);

      expect(dirRow?.getAttribute('data-pointer-drop-target')).toBe('true');

      const upEv = new window.Event('pointerup', { bubbles: true, cancelable: true });
      Object.defineProperty(upEv, 'clientX', { value: 60 });
      Object.defineProperty(upEv, 'clientY', { value: 60 });
      Object.defineProperty(upEv, 'buttons', { value: 0 });
      window.dispatchEvent(upEv);
      await flushMicrotasks();

      expect(getMockCopyCallsForTest()).toEqual([
        {
          itemId: 'qri-repo',
          sources: ['C:\\Other\\src\\hello.ts'],
          repoPath: 'C:\\\\Arbeit\\\\fabrik',
          conflict: 'ask',
        },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders persistent dropzone footer strip and shows contextual native drag hover banners', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      expect(host.textContent).toContain('Drop binaries, files, folders, or URLs');

      const panelHover: NativeDragHoverDetail = {
        zone: 'quick-reach',
        groupId: '',
        itemId: '',
        label: '',
        pinToRail: false,
      };
      window.dispatchEvent(
        new window.CustomEvent(FABRIK_NATIVE_DRAG_EVENT, { detail: panelHover }),
      );
      await flushMicrotasks();
      expect(host.textContent).toContain('Drop binaries, files, folders, or URLs to add');

      const groupHover: NativeDragHoverDetail = {
        zone: 'quick-reach',
        groupId: 'qrg-tools',
        itemId: '',
        label: 'Tools',
        pinToRail: false,
      };
      window.dispatchEvent(
        new window.CustomEvent(FABRIK_NATIVE_DRAG_EVENT, { detail: groupHover }),
      );
      await flushMicrotasks();
      expect(host.textContent).toContain('Drop to add to Tools');
      const toolsGroup = host.querySelector<HTMLElement>('[data-quick-reach-group="qrg-tools"]');
      expect(toolsGroup?.getAttribute('data-drop-target')).toBe('true');

      const dirHover: NativeDragHoverDetail = {
        zone: 'quick-reach-dir',
        groupId: '',
        itemId: 'qri-repo',
        label: 'Fabrik Workspace',
        pinToRail: false,
      };
      window.dispatchEvent(new window.CustomEvent(FABRIK_NATIVE_DRAG_EVENT, { detail: dirHover }));
      await flushMicrotasks();
      expect(host.textContent).not.toContain('Drop to add to Tools');
      expect(toolsGroup?.getAttribute('data-drop-target')).toBeNull();

      window.dispatchEvent(new window.CustomEvent(FABRIK_NATIVE_DRAG_EVENT, { detail: null }));
      await flushMicrotasks();
      expect(host.textContent).not.toContain('Drop binaries, files, folders, or URLs to add');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ingests dropped binaries, files, and directories with deduplication, and pointer-drops to collapsed rail pin items', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const disposePanel = render(
      () => <QuickReachPanel repoPath="C:\\Arbeit\\fabrik" activeProjectLabel="fabrik" />,
      host,
    );
    try {
      await flushMicrotasks();
      const qrSection = host.querySelector<HTMLElement>(
        '[data-file-drop-target="true"][data-drop-zone="quick-reach"][data-group-id=""]',
      );
      expect(qrSection).not.toBeNull();

      const uriList =
        'file:///C:/Tools/MyApp.exe\nfile:///C:/Docs/notes.txt\nfile:///C:/Projects/Sandbox\n';
      const makeUriDropEvent = () => {
        const ev = new window.Event('drop', { bubbles: true, cancelable: true });
        Object.defineProperty(ev, 'dataTransfer', {
          value: {
            types: ['text/uri-list'],
            files: [],
            getData: (mime: string) => (mime === 'text/uri-list' ? uriList : ''),
          },
        });
        return ev;
      };

      qrSection?.dispatchEvent(makeUriDropEvent());
      await flushMicrotasks();

      const store = useQuickReachStore();
      const exeItem = store.state.items().find((it) => it.target === 'C:/Tools/MyApp.exe');
      const fileItem = store.state.items().find((it) => it.target === 'C:/Docs/notes.txt');
      const dirItem = store.state.items().find((it) => it.target === 'C:/Projects/Sandbox');
      expect(exeItem?.kind).toBe('binary');
      expect(fileItem?.kind).toBe('file');
      expect(dirItem?.kind).toBe('dir');

      const countAfterFirstDrop = store.state.items().length;
      qrSection?.dispatchEvent(makeUriDropEvent());
      await flushMicrotasks();
      expect(store.state.items().length).toBe(countAfterFirstDrop);
    } finally {
      disposePanel();
      host.remove();
    }

    // Now test pointer-dropping an Overview file onto the collapsed left rail pins it for 1-click access.
    const railHost = document.createElement('div');
    document.body.appendChild(railHost);
    let activeRailEl: HTMLElement | null = null;
    const disposeBridge = installNativeDragBridge();
    const disposeRail = render(
      () => (
        <>
          <button
            type="button"
            data-testid="rail-drag-src"
            {...repoFileDragAttrs('C:\\Tools', 'runner.exe', false)}
          >
            runner.exe
          </button>
          <DropScratchpadDrawer items={[]} open={false} repoPath="C:\\Arbeit\\fabrik" />
          <PointerFileDragOverlay
            getRepoPath={() => 'C:\\Arbeit\\fabrik'}
            getElementsAtPoint={() => (activeRailEl !== null ? [activeRailEl] : [])}
          />
        </>
      ),
      railHost,
    );
    try {
      await flushMicrotasks();
      const srcBtn = railHost.querySelector<HTMLElement>('[data-testid="rail-drag-src"]');
      const railDropZone = railHost.querySelector<HTMLElement>(
        '[data-testid="quick-reach-collapsed-rail"][data-drop-zone="quick-reach"][data-group-id=""][data-pin-to-rail="true"]',
      );
      expect(srcBtn).not.toBeNull();
      expect(railDropZone).not.toBeNull();
      activeRailEl = railDropZone;

      const downEv = new window.Event('pointerdown', { bubbles: true, cancelable: true });
      Object.defineProperty(downEv, 'clientX', { value: 10 });
      Object.defineProperty(downEv, 'clientY', { value: 10 });
      Object.defineProperty(downEv, 'button', { value: 0 });
      Object.defineProperty(downEv, 'buttons', { value: 1 });
      srcBtn?.dispatchEvent(downEv);

      const moveEv = new window.Event('pointermove', { bubbles: true, cancelable: true });
      Object.defineProperty(moveEv, 'clientX', { value: 40 });
      Object.defineProperty(moveEv, 'clientY', { value: 120 });
      Object.defineProperty(moveEv, 'buttons', { value: 1 });
      window.dispatchEvent(moveEv);

      expect(railDropZone?.getAttribute('data-pointer-drop-target')).toBe('true');

      const upEv = new window.Event('pointerup', { bubbles: true, cancelable: true });
      Object.defineProperty(upEv, 'clientX', { value: 40 });
      Object.defineProperty(upEv, 'clientY', { value: 120 });
      Object.defineProperty(upEv, 'buttons', { value: 0 });
      window.dispatchEvent(upEv);
      await flushMicrotasks();

      const store = useQuickReachStore();
      const pinned = store.state.items().find((it) => it.target === 'C:\\Tools\\runner.exe');
      expect(pinned).toBeDefined();
      expect(pinned?.kind).toBe('binary');
      expect(pinned?.pinned_to_rail).toBe(true);
    } finally {
      disposeRail();
      disposeBridge();
      railHost.remove();
    }
  });
});
