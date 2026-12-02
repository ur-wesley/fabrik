import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import { FileViewerDialog } from './file-viewer-dialog';
import { VirtualizedCodeViewer } from './virtualized-code-viewer';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppContext(): readonly [AppState, AppActions] {
  const [state] = createStore<AppState>({
    currentRepo: 'c:/Arbeit/fabrik',
    recentRepos: [],
    openTabs: ['c:/Arbeit/fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'overview',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
  });
  const actions: AppActions = {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
  return [state, actions] as const;
}

async function flushUi(ms = 40): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitForSelector(
  root: ParentNode | null | undefined,
  selector: string,
  timeoutMs = 1500,
): Promise<Element | null> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = root?.querySelector(selector) ?? null;
    if (found !== null) {
      return found;
    }
    await flushUi(15);
  }
  return root?.querySelector(selector) ?? null;
}

describe('FileViewerDialog', () => {
  test('renders read-only file viewer with Explorer and Code Editor buttons', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [fileRef, setFileRef] = createSignal<string | null>('src/example.ts:2');
    const revealed: string[] = [];
    const edited: string[] = [];
    let closed = 0;

    const dispose = render(
      () => (
        <FileViewerDialog
          fileRef={fileRef()}
          repoPath="c:/Arbeit/fabrik"
          onClose={() => {
            closed += 1;
            setFileRef(null);
          }}
          onRevealInExplorer={(ref) => {
            revealed.push(ref);
          }}
          onOpenInEditor={(ref) => {
            edited.push(ref);
          }}
        />
      ),
      host,
    );

    try {
      await flushUi();
      const dialog = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(dialog).not.toBeNull();
      expect(document.body.querySelector('[role="dialog"]')).toBeNull();
      expect(dialog?.textContent).toContain('src/example.ts');
      expect(dialog?.textContent).toContain('Read-only');
      expect(dialog?.textContent).toContain('L2');

      const actionGroup = dialog?.querySelector('[data-testid="file-viewer-action-group"]');
      expect(actionGroup).not.toBeNull();
      expect(actionGroup?.querySelectorAll('button').length).toBe(3);

      const minimap = dialog?.querySelector('[data-testid="code-minimap"]');
      expect(minimap).not.toBeNull();

      const explorerBtn = dialog?.querySelector<HTMLButtonElement>(
        '[data-testid="file-viewer-explorer-btn"]',
      );
      const editorBtn = dialog?.querySelector<HTMLButtonElement>(
        '[data-testid="file-viewer-editor-btn"]',
      );
      expect(explorerBtn).not.toBeNull();
      expect(editorBtn).not.toBeNull();

      explorerBtn?.click();
      editorBtn?.click();
      expect(revealed).toEqual(['src/example.ts']);
      expect(edited).toEqual(['src/example.ts:2']);
      expect(closed).toBe(0);

      setFileRef(null);
      await flushUi(20);
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });

  test('defaults markdown files to rendered preview mode with code toggle', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [fileRef, setFileRef] = createSignal<string | null>('README.md');

    const dispose = render(
      () => (
        <AppContext.Provider value={createMockAppContext()}>
          <FileViewerDialog
            fileRef={fileRef()}
            repoPath="c:/Arbeit/fabrik"
            onClose={() => setFileRef(null)}
            onRevealInExplorer={() => undefined}
            onOpenInEditor={() => undefined}
          />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flushUi(60);
      const dialog = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(dialog).not.toBeNull();
      expect(dialog?.querySelector('.canvas-chat-prose')).not.toBeNull();
      expect(dialog?.textContent).toContain('Highlights');
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });

  test('shows repository prompt instead of blank body when repoPath is empty', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FileViewerDialog
          fileRef="src/example.ts"
          repoPath=""
          onClose={() => undefined}
          onRevealInExplorer={() => undefined}
          onOpenInEditor={() => undefined}
        />
      ),
      host,
    );
    try {
      await flushUi(20);
      const panel = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(panel).not.toBeNull();
      expect(panel?.textContent).toContain('Open a repository to preview files.');
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });

  test('renders CSV table preview by default and switches to Code mode', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [fileRef, setFileRef] = createSignal<string | null>('data/report.csv');

    const dispose = render(
      () => (
        <FileViewerDialog
          fileRef={fileRef()}
          repoPath="c:/Arbeit/fabrik"
          onClose={() => setFileRef(null)}
          onRevealInExplorer={() => undefined}
          onOpenInEditor={() => undefined}
        />
      ),
      host,
    );

    try {
      const panel = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(panel).not.toBeNull();
      const grid = await waitForSelector(panel, '[data-testid="data-grid-table"]');
      expect(grid).not.toBeNull();
      expect(grid?.textContent).toContain('Alpha');

      const codeBtn = [...(panel?.querySelectorAll('label') ?? [])].find(
        (b) => b.textContent?.trim() === 'Code',
      );
      expect(codeBtn).toBeDefined();
      codeBtn?.click();
      expect(await waitForSelector(panel, '[data-testid="code-viewer-lines"]')).not.toBeNull();
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });

  test('renders JSON tree, SVG image, PNG image, and PDF previews', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [fileRef, setFileRef] = createSignal<string | null>('config.json');

    const dispose = render(
      () => (
        <FileViewerDialog
          fileRef={fileRef()}
          repoPath="c:/Arbeit/fabrik"
          onClose={() => setFileRef(null)}
          onRevealInExplorer={() => undefined}
          onOpenInEditor={() => undefined}
        />
      ),
      host,
    );

    try {
      const panel = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(await waitForSelector(panel, '[data-testid="json-preview"]')).not.toBeNull();
      expect(panel?.textContent).toContain('fabrik');

      setFileRef('assets/icon.svg');
      expect(await waitForSelector(panel, '[data-testid="image-preview"] img')).not.toBeNull();

      setFileRef('assets/pixel.png');
      expect(await waitForSelector(panel, '[data-testid="image-preview"] img')).not.toBeNull();

      setFileRef('docs/spec.pdf');
      expect(await waitForSelector(panel, '[data-testid="pdf-preview"]')).not.toBeNull();
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });
});

describe('VirtualizedCodeViewer', () => {
  test('renders lines immediately, highlights with Shiki, and virtualizes large files', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const lines = Array.from({ length: 400 }, (_, i) => `export const line${i + 1} = ${i + 1};`);
    const selected: number[] = [];

    const dispose = render(
      () => (
        <div style={{ height: '240px', display: 'flex' }}>
          <VirtualizedCodeViewer
            path="src/sample.tsx"
            contents={lines.join('\n')}
            focusLine={2}
            showMinimap={true}
            onSelectLine={(line) => selected.push(line)}
          />
        </div>
      ),
      host,
    );

    try {
      // Frame-0 synchronous plain-text rendering must never be empty.
      const renderedInitial = host.querySelectorAll('[data-line]');
      expect(renderedInitial.length).toBeGreaterThan(0);
      expect(renderedInitial.length).toBeLessThan(400);
      expect(host.textContent).toContain('export const line1 = 1;');

      const line3Btn = host.querySelector<HTMLButtonElement>('button[data-line-number="3"]');
      line3Btn?.click();
      expect(selected).toEqual([3]);

      await flushUi(120);
      const tokenSpans = host.querySelectorAll('.code-viewer-shiki span');
      expect(tokenSpans.length).toBeGreaterThan(0);
      const hasShikiColor = [...tokenSpans].some((el) =>
        (el.getAttribute('style') ?? '').includes('--shiki-light'),
      );
      expect(hasShikiColor).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('FileViewerDialog on a remote environment', () => {
  test('hides Explorer and Code Editor when the caller omits the local handlers', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [fileRef, setFileRef] = createSignal<string | null>('src/example.ts:2');

    const dispose = render(
      () => (
        <FileViewerDialog
          fileRef={fileRef()}
          repoPath="/srv/repo"
          onClose={() => setFileRef(null)}
        />
      ),
      host,
    );

    try {
      await flushUi();
      const dialog = document.body.querySelector('[data-testid="file-viewer-panel"]');
      expect(dialog).not.toBeNull();
      expect(dialog?.querySelector('[data-testid="file-viewer-explorer-btn"]')).toBeNull();
      expect(dialog?.querySelector('[data-testid="file-viewer-editor-btn"]')).toBeNull();
      setFileRef(null);
      await flushUi(20);
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
    }
  });
});
