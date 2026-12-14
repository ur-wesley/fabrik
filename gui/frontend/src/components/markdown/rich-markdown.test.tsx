import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  AppContext,
  type AppActions,
  type AppContextValue,
  type AppState,
} from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import { RichMarkdown } from './rich-markdown';

function makeAppContextStub(): AppContextValue {
  const state: AppState = {
    currentRepo: 'c:/Arbeit/fabrik',
    openTabs: [],
    recentRepos: [],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: false,
    screen: 'graph',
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
  };
  const actions = {} as AppActions;
  return [state, actions];
}

describe('RichMarkdown component', () => {
  test('renders formatted HTML for headings, bold, lists, and code blocks across updates', async () => {
    const host = document.createElement('div');
    const [source, setSource] = createSignal('# Title\n\nHello **Fabrik**\n\n- one\n- two');
    const [streaming, setStreaming] = createSignal(true);
    const ctxValue = makeAppContextStub();

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={source()} streaming={streaming()} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 250));
      expect(host.querySelector('h1')?.textContent).toBe('Title');
      expect(host.querySelector('strong')?.textContent).toBe('Fabrik');
      expect(host.querySelectorAll('li').length).toBe(2);

      // Rapid streaming bursts should not starve rendered HTML updates.
      setSource('# Title\n\nUpdated **stream**');
      await Promise.resolve();
      setSource('# Title\n\nUpdated **stream**\n\n```ts\nconst x = 1;\n```');
      await new Promise((resolve) => setTimeout(resolve, 120));
      expect(host.querySelector('strong')?.textContent).toBe('stream');
      expect(host.querySelector('pre code')).not.toBeNull();

      setStreaming(false);
      await new Promise((resolve) => setTimeout(resolve, 120));
      expect(host.querySelector('pre code')?.textContent).toContain('const x = 1;');
    } finally {
      dispose();
    }
  });

  test('renders fallback markdown and clears cleanly when source becomes empty', async () => {
    const host = document.createElement('div');
    const [source, setSource] = createSignal('Hello **Fabrik**');
    const ctxValue = makeAppContextStub();

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={source()} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await Promise.resolve();
      expect(host.textContent).toContain('Hello');
      setSource('');
      await Promise.resolve();
      expect(host.textContent?.trim()).toBe('');
    } finally {
      dispose();
    }
  });

  test('stamps sequential data-outline-anchor attributes across mermaid splits', async () => {
    const host = document.createElement('div');
    const ctxValue = makeAppContextStub();
    const md = [
      '# Overview',
      '```bash',
      '# Ignored code comment',
      '```',
      '```mermaid',
      'flowchart LR',
      '  A --> B',
      '```',
      '## Details',
      '### Sub-item',
    ].join('\n');

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={md} outlineScopeId="part-42" />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await Promise.resolve();
      const anchored = [...host.querySelectorAll<HTMLElement>('[data-outline-anchor]')].map(
        (el) => ({
          tag: el.tagName.toLowerCase(),
          anchor: el.getAttribute('data-outline-anchor'),
          text: el.textContent?.trim(),
        }),
      );
      expect(anchored).toEqual([
        { tag: 'h1', anchor: 'part-42:h:0', text: 'Overview' },
        { tag: 'h2', anchor: 'part-42:h:1', text: 'Details' },
        { tag: 'h3', anchor: 'part-42:h:2', text: 'Sub-item' },
      ]);
      const ids = [...host.querySelectorAll<HTMLElement>('h1, h2, h3')].map((el) => el.id);
      expect(ids).toEqual(['overview', 'details', 'sub-item']);
    } finally {
      dispose();
    }
  });

  test('wraps tables in .md-table-wrap and deduplicates repeated heading slug ids', async () => {
    const host = document.createElement('div');
    const ctxValue = makeAppContextStub();
    const md = [
      '## Summary',
      '',
      '| Symbol | Kind | PageRank |',
      '|---|---|---|',
      '| Error | meth | 0.006 |',
      '',
      '## Summary',
    ].join('\n');

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={md} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await Promise.resolve();
      const ids = [...host.querySelectorAll<HTMLElement>('h2')].map((el) => el.id);
      expect(ids).toEqual(['summary', 'summary-2']);
      const wrap = host.querySelector('.md-table-wrap');
      expect(wrap).not.toBeNull();
      expect(wrap?.querySelector('table')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  test('renders a fabrik-widget fence as a plain code block', async () => {
    const host = document.createElement('div');
    const ctxValue = makeAppContextStub();
    const md = [
      'Here is the old payload:',
      '',
      '```fabrik-widget',
      '<div class="card">42 open</div>',
      '```',
      '',
      'Done.',
    ].join('\n');

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={md} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 250));
      expect(host.querySelector('iframe')).toBeNull();
      expect(host.querySelector('pre')).not.toBeNull();
      expect(host.textContent).toContain('42 open');
      expect(host.textContent).toContain('Done.');
    } finally {
      dispose();
    }
  });

  test('keeps Shiki code blocks highlighted without resetting to plain <pre> during streaming', async () => {
    const host = document.createElement('div');
    const [source, setSource] = createSignal('```ts\nconst a = 1;\n```\n\nIntro');
    const [streaming, setStreaming] = createSignal(true);
    const ctxValue = makeAppContextStub();

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={source()} streaming={streaming()} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 250));
      expect(host.querySelector('pre.shiki')).not.toBeNull();

      // Appending tokens mid-stream must NOT flash back to unhighlighted <pre>.
      setSource('```ts\nconst a = 1;\n```\n\nIntro\n\nMore streamed words');
      await Promise.resolve();
      expect(host.querySelector('pre.shiki')).not.toBeNull();

      setStreaming(false);
      await new Promise((resolve) => setTimeout(resolve, 150));
      expect(host.querySelector('pre.shiki')).not.toBeNull();
      expect(host.textContent).toContain('More streamed words');
    } finally {
      dispose();
    }
  });
});

describe('RichMarkdown text selection', () => {
  test('renders every prose root with select-text so chat content can be dragged and copied', async () => {
    const host = document.createElement('div');
    const ctxValue = makeAppContextStub();
    const md = ['# Selection', '', 'Body **text**', '', '```ts', 'const a = 1;', '```'].join('\n');

    const dispose = render(
      () => (
        <AppContext.Provider value={ctxValue}>
          <RichMarkdown source={md} />
        </AppContext.Provider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 200));
      const proseBlocks = [...host.querySelectorAll<HTMLElement>('.canvas-chat-prose')];
      expect(proseBlocks.length).toBeGreaterThan(0);
      for (const prose of proseBlocks) {
        expect(prose.classList.contains('select-text')).toBe(true);
        expect(prose.querySelector('.select-none')).toBeNull();
      }
      expect(host.querySelector('h1')?.textContent).toBe('Selection');
      expect(host.querySelector('pre code')?.textContent).toContain('const a = 1;');
    } finally {
      dispose();
    }
  });
});
