import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import type { CanvasThought } from '../../types/canvas';
import type { CanvasChatTab, CanvasSidePanelTabId } from './canvas-chat-tabs';
import { CanvasSidePanel } from './canvas-side-panel';
import type { BoardSwarmOverview } from './graph-swarm-links';

function pressCombo(
  keys: readonly {
    readonly key: string;
    readonly ctrlKey?: boolean;
    readonly shiftKey?: boolean;
  }[],
): void {
  for (const spec of keys) {
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: spec.key,
        ctrlKey: spec.ctrlKey ?? false,
        shiftKey: spec.shiftKey ?? false,
        bubbles: true,
        cancelable: true,
      }),
    );
  }
  for (let i = keys.length - 1; i >= 0; i--) {
    const spec = keys[i];
    if (spec !== undefined) {
      window.dispatchEvent(new KeyboardEvent('keyup', { key: spec.key, bubbles: true }));
    }
  }
}

describe('CanvasSidePanel tab hotkeys', () => {
  test('supports Ctrl+T, Ctrl+Tab, Ctrl+1..8, Ctrl+W, and Ctrl+Shift+T when focused', () => {
    const thought: CanvasThought = {
      id: 'th-1',
      board_id: 'b-1',
      kind: 'idea',
      title: 'Idea',
      body: '',
      file_refs_json: '[]',
      meta_json: '{}',
      issue_id: null,
      created_at: '',
      updated_at: '',
    };
    const [tabs, setTabs] = createSignal<readonly CanvasChatTab[]>([
      {
        tabId: 'c1',
        boardId: 'b-1',
        sessionId: null,
        title: 'Chat 1',
        scopeThoughtIds: [],
        initialAgent: 'canvas',
      },
      {
        tabId: 'c2',
        boardId: 'b-1',
        sessionId: null,
        title: 'Chat 2',
        scopeThoughtIds: [],
        initialAgent: 'canvas',
      },
    ]);
    let currentActive: CanvasSidePanelTabId = 'node';
    const [active, setActive] = createSignal<CanvasSidePanelTabId>('node');
    const selectTab = (next: CanvasSidePanelTabId): void => {
      currentActive = next;
      setActive(next);
    };
    const calls: string[] = [];

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <CanvasSidePanel
            boardId="b-1"
            repoPath=""
            selectedThought={thought}
            thoughtsById={new Map([[thought.id, thought]])}
            edges={[]}
            sessions={[]}
            chatTabs={tabs()}
            activeTabId={active()}
            splitOpen={false}
            onSelectTab={selectTab}
            onCloseTab={(id) => {
              calls.push(`close:${id}`);
              setTabs((prev) => prev.filter((t) => t.tabId !== id));
              selectTab('node');
            }}
            onReopenTab={() => calls.push('reopen')}
            onNewBoardChat={() => calls.push('new')}
            onOpenChatForThought={() => {}}
            onSessionCreated={() => {}}
            onAutoTitle={() => {}}
            onPopOutChat={() => {}}
            onSplitOpenChange={() => {}}
            onCloseNode={() => calls.push('closeNode')}
            onCloseAll={() => {}}
            onSelectThought={() => {}}
            onSpinDiscuss={() => {}}
            onConvertKind={() => {}}
            onMaterialize={() => {}}
            onEnqueue={() => {}}
            onDeleteThought={() => {}}
            onUpdateThought={() => {}}
            onDeleteEdge={() => {}}
            onBoardMutated={() => {}}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      const panel = host.querySelector<HTMLElement>('[data-tab-scope="canvas-side-panel"]');
      expect(panel).not.toBeNull();
      panel?.focus();

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      expect(currentActive).toBe('c1');

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: '8', ctrlKey: true },
      ]);
      expect(currentActive).toBe('c2');

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 't', ctrlKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'T', ctrlKey: true, shiftKey: true },
      ]);
      expect(calls).toEqual(['new', 'close:c2', 'reopen']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows the Swarm tab with active worker badge and renders the Swarm panel', () => {
    const thought: CanvasThought = {
      id: 'th-1',
      board_id: 'b-1',
      kind: 'task',
      title: 'Task',
      body: '',
      file_refs_json: '[]',
      meta_json: '{}',
      issue_id: null,
      created_at: '',
      updated_at: '',
    };
    const overview: BoardSwarmOverview = {
      activeWorkersCount: 2,
      queuedCount: 1,
      failedCount: 0,
      activeSquadsCount: 1,
      runs: [],
      delegates: [],
    };
    const [active, setActive] = createSignal<CanvasSidePanelTabId>('node');
    let selectedTab: CanvasSidePanelTabId = 'node';
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <CanvasSidePanel
            boardId="b-1"
            repoPath=""
            selectedThought={thought}
            thoughtsById={new Map([[thought.id, thought]])}
            edges={[]}
            sessions={[]}
            chatTabs={[]}
            activeTabId={active()}
            splitOpen={false}
            boardSwarmOverview={overview}
            onSelectTab={(next) => {
              selectedTab = next;
              setActive(next);
            }}
            onCloseTab={() => {}}
            onNewBoardChat={() => {}}
            onOpenChatForThought={() => {}}
            onSessionCreated={() => {}}
            onAutoTitle={() => {}}
            onPopOutChat={() => {}}
            onSplitOpenChange={() => {}}
            onCloseNode={() => {}}
            onCloseAll={() => {}}
            onSelectThought={() => {}}
            onSpinDiscuss={() => {}}
            onConvertKind={() => {}}
            onMaterialize={() => {}}
            onEnqueue={() => {}}
            onDeleteThought={() => {}}
            onUpdateThought={() => {}}
            onDeleteEdge={() => {}}
            onBoardMutated={() => {}}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      const tab = host.querySelector<HTMLElement>('[data-testid="canvas-swarm-tab"]');
      expect(tab).not.toBeNull();
      expect(tab?.textContent ?? '').toContain('Swarm');
      expect(tab?.textContent ?? '').toContain('2');
      tab?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(selectedTab).toBe('swarm');
      const panel = host.querySelector('[data-testid="canvas-swarm-panel"]');
      expect(panel).not.toBeNull();
      expect(panel?.textContent ?? '').toContain('2 active');
      expect(panel?.textContent ?? '').toContain('1 queued');
      expect(panel?.textContent ?? '').toContain('1 squads');
    } finally {
      dispose();
      host.remove();
    }
  });
});
