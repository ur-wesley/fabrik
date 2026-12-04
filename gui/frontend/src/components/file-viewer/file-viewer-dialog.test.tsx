import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import type {
  RepoBinaryContent,
  RepoFileContent,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import { api } from '../../lib/api';
import { CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED } from '../../types/canvas';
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
    artifactViewerTarget: null,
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
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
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

function mockArtifactContent(): RepoFileContent {
  return {
    path: '/tmp/demo-plan.md',
    abs_path: '/tmp/demo-plan.md',
    exists: true,
    is_dir: false,
    size_bytes: 64,
    language: 'Markdown',
    mime_type: 'text/markdown',
    preview_kind: 'markdown',
    focus_line: 0,
    focus_col: 0,
    line_count: 5,
    content: '# Demo Plan\n\nAgent workbench GUI.\n\n## Highlights\n',
    binary: false,
    truncated: false,
  };
}

describe('FileViewerDialog artifact mode', () => {
  test('opens an external artifact without a repo, badges it, and hides local actions', async () => {
    const read = spyOn(api, 'canvasChatReadArtifact').mockImplementation(() =>
      okAsync<RepoFileContent, Error>(mockArtifactContent()),
    );
    const readBinary = spyOn(api, 'canvasChatReadArtifactBinary').mockImplementation(() =>
      okAsync<RepoBinaryContent, Error>({
        path: '/tmp/demo-plan.md',
        abs_path: '/tmp/demo-plan.md',
        exists: true,
        is_dir: false,
        size_bytes: 0,
        mime_type: 'text/markdown',
        preview_kind: 'markdown',
        data_base64: '',
        too_large: false,
      }),
    );
    const handlers = new Map<string, (payload: { data?: unknown }) => void>();
    const onSpy = spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
      handlers.set(name, cb as (payload: { data?: unknown }) => void);
      return () => undefined;
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppContext.Provider value={createMockAppContext()}>
          <FileViewerDialog
            fileRef={null}
            artifactTarget={{
              sessionId: 'cas-art-1',
              artifactId: 'cca-1',
              title: 'Demo Plan',
              path: '/tmp/demo-plan.md',
              kind: 'plan',
              scope: 'external',
              revision: 2,
            }}
            repoPath={null}
            onClose={() => undefined}
            onRevealInExplorer={() => undefined}
            onOpenInEditor={() => undefined}
          />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      const panel = await waitForSelector(document.body, '[data-testid="file-viewer-panel"]');
      expect(panel).not.toBeNull();
      // No repository is needed: the artifact loads through the session allowlist.
      expect(read.mock.calls[0]).toEqual(['cas-art-1', 'cca-1']);
      expect(readBinary.mock.calls.length).toBe(0);
      await waitForSelector(panel, '.canvas-chat-prose');
      expect(panel?.textContent).toContain('Demo Plan');
      expect(panel?.textContent).toContain('Plan · v2');
      expect(panel?.textContent).toContain('Highlights');
      expect(panel?.querySelector('[data-testid="file-viewer-explorer-btn"]')).toBeNull();
      expect(panel?.querySelector('[data-testid="file-viewer-editor-btn"]')).toBeNull();

      // A matching session event reloads the open artifact; other sessions do not.
      handlers.get(CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED)?.({ data: { session_id: 'cas-art-1' } });
      await waitForSelector(panel, '.canvas-chat-prose');
      const reload = async (): Promise<boolean> =>
        read.mock.calls.length > 1 ? true : Promise.resolve(false);
      let settled = false;
      const deadline = Date.now() + 1500;
      while (!settled && Date.now() < deadline) {
        settled = await reload();
        if (!settled) {
          await flushUi(15);
        }
      }
      expect(read.mock.calls.length).toBe(2);
      handlers.get(CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED)?.({ data: { session_id: 'cas-other' } });
      await flushUi(60);
      expect(read.mock.calls.length).toBe(2);
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
      read.mockRestore();
      readBinary.mockRestore();
      onSpy.mockRestore();
    }
  });

  test('shows Explorer and Code Editor for a repo-scope artifact', async () => {
    const read = spyOn(api, 'canvasChatReadArtifact').mockImplementation(() =>
      okAsync<RepoFileContent, Error>(mockArtifactContent()),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppContext.Provider value={createMockAppContext()}>
          <FileViewerDialog
            fileRef={null}
            artifactTarget={{
              sessionId: 'cas-art-1',
              artifactId: 'cca-1',
              title: '',
              path: '.fabrik/specs/demo-plan.md',
              kind: 'plan',
              scope: 'repo',
              revision: 1,
            }}
            repoPath="c:/Arbeit/fabrik"
            onClose={() => undefined}
            onRevealInExplorer={() => undefined}
            onOpenInEditor={() => undefined}
          />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      const panel = await waitForSelector(document.body, '[data-testid="file-viewer-panel"]');
      expect(panel).not.toBeNull();
      await waitForSelector(panel, '.canvas-chat-prose');
      expect(panel?.textContent).toContain('Plan');
      expect(panel?.textContent).not.toContain('Plan · v1');
      expect(panel?.querySelector('[data-testid="file-viewer-explorer-btn"]')).not.toBeNull();
      expect(panel?.querySelector('[data-testid="file-viewer-editor-btn"]')).not.toBeNull();
    } finally {
      dispose();
      await flushUi(20);
      host.remove();
      read.mockRestore();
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
