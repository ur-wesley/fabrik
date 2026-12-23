import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { CanvasACPSession } from '../../types/canvas';
import { ChatThreadList, visibleHomeThreads, type ChatThreadListProps } from './chat-thread-list';
import type { ChatThreadItem } from './chats-types';

interface ThreadOpts {
  readonly parentId?: string;
  readonly threadKind?: string;
  readonly isHome?: boolean;
  readonly boardId?: string;
  readonly boardTitle?: string;
  readonly buildStatus?: string;
}

function thread(id: string, title: string, opts: ThreadOpts = {}): ChatThreadItem {
  const boardId = opts.boardId ?? 'b-main';
  return {
    session: {
      id,
      board_id: boardId,
      provider: 'opencode',
      model: 'mock-default',
      provider_session_id: '',
      scope_json: '[]',
      agent: 'canvas',
      access_mode: 'full',
      title,
      message_count: 0,
      queue_paused: false,
      replay_pending: false,
      auto_continue: true,
      auto_continue_count: 0,
      tokens_in: 0,
      tokens_out: 0,
      reasoning_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      cost_usd: 0,
      last_context_tokens: 0,
      last_input_tokens: 0,
      last_output_tokens: 0,
      last_reasoning_tokens: 0,
      last_cache_read_tokens: 0,
      last_cache_write_tokens: 0,
      tools_config_json: '{}',
      archived_at: '',
      created_at: '2026-11-29T10:00:00Z',
      last_message_at: '2026-11-29T10:00:00Z',
      ...(opts.parentId === undefined ? {} : { parent_session_id: opts.parentId }),
      ...(opts.threadKind === undefined ? {} : { thread_kind: opts.threadKind }),
      ...(opts.buildStatus === undefined ? {} : { build_status: opts.buildStatus }),
    } as CanvasACPSession,
    boardId,
    boardTitle: opts.boardTitle ?? 'Main',
    projectId: 'p-fabrik',
    projectTitle: 'Fabrik',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: opts.isHome ?? false,
  };
}

function listProps(
  overrides: Partial<ChatThreadListProps> & Pick<ChatThreadListProps, 'threads'>,
): ChatThreadListProps {
  return {
    pinnedIds: [],
    onTogglePin: () => {},
    nowMs: Date.parse('2026-11-29T12:00:00Z'),
    selectedSessionId: null,
    loading: false,
    archivedCount: 0,
    activeCount: overrides.threads.length,
    buildsCount: 0,
    diffStatsBySessionId: {},
    viewFilter: 'active',
    onViewFilterChange: () => {},
    searchQuery: '',
    onSearchChange: () => {},
    onArchive: () => {},
    onDelete: () => {},
    onRename: () => {},
    onClearArchived: () => {},
    onSelect: () => {},
    onNewThread: () => {},
    onNewHomeThread: () => {},
    onRefresh: () => {},
    ...overrides,
  };
}

function mount(props: ChatThreadListProps): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <ChatThreadList {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function findRow(host: HTMLElement, title: string): HTMLElement | null {
  return (
    Array.from(host.querySelectorAll<HTMLElement>('li')).find((row) =>
      row.textContent?.includes(title),
    ) ?? null
  );
}

function findToggle(host: HTMLElement, title: string): HTMLButtonElement | null {
  return findRow(host, title)?.querySelector<HTMLButtonElement>('button[aria-expanded]') ?? null;
}

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 0));
}

describe('ChatThreadList nested subagent rows', () => {
  test('renders subagents nested under their parent with indent, branch icon, badge and toggle', () => {
    const parent = thread('s-parent', 'Parent Chat');
    const child = thread('s-child', 'Child Agent', {
      parentId: 's-parent',
      threadKind: 'subagent',
    });
    const { host, dispose } = mount(listProps({ threads: [parent, child] }));
    try {
      const parentRow = findRow(host, 'Parent Chat');
      const childRow = findRow(host, 'Child Agent');
      expect(parentRow).not.toBeNull();
      expect(childRow).not.toBeNull();
      expect(parentRow?.className).not.toContain('ml-3');
      expect(childRow?.className).toContain('ml-3');
      expect(childRow?.className).toContain('border-l');
      expect(childRow?.querySelector('.i-mdi-subdirectory-arrow-right')).not.toBeNull();
      expect(childRow?.textContent).toContain('Subagent');
      const order = parentRow?.compareDocumentPosition(childRow as Node);
      expect((order ?? 0) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      const toggle = findToggle(host, 'Parent Chat');
      expect(toggle).not.toBeNull();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(toggle?.textContent).toContain('1');
    } finally {
      dispose();
    }
  });

  test('collapses and expands nested subagents without selecting the parent row', () => {
    let selections = 0;
    const parent = thread('s-parent', 'Parent Chat');
    const child = thread('s-child', 'Child Agent', {
      parentId: 's-parent',
      threadKind: 'subagent',
    });
    const { host, dispose } = mount(
      listProps({
        threads: [parent, child],
        onSelect: () => {
          selections += 1;
        },
      }),
    );
    try {
      expect(findRow(host, 'Child Agent')).not.toBeNull();
      findToggle(host, 'Parent Chat')?.click();
      expect(findRow(host, 'Child Agent')).toBeNull();
      expect(selections).toBe(0);
      const collapsedToggle = findToggle(host, 'Parent Chat');
      expect(collapsedToggle?.getAttribute('aria-expanded')).toBe('false');
      expect(collapsedToggle?.getAttribute('aria-label')).toContain('Expand');
      collapsedToggle?.click();
      expect(findRow(host, 'Child Agent')).not.toBeNull();
      expect(findToggle(host, 'Parent Chat')?.getAttribute('aria-expanded')).toBe('true');
      expect(selections).toBe(0);
    } finally {
      dispose();
    }
  });

  test('auto-expands a collapsed parent when its nested child becomes selected', async () => {
    const parent = thread('s-parent', 'Parent Chat');
    const child = thread('s-child', 'Child Agent', {
      parentId: 's-parent',
      threadKind: 'subagent',
    });
    const [selected, setSelected] = createSignal<string | null>(null);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatThreadList
          {...listProps({ threads: [parent, child] })}
          selectedSessionId={selected()}
        />
      ),
      host,
    );
    try {
      findToggle(host, 'Parent Chat')?.click();
      expect(findRow(host, 'Child Agent')).toBeNull();
      setSelected('s-child');
      await flushUi();
      expect(findRow(host, 'Child Agent')).not.toBeNull();
      expect(findToggle(host, 'Parent Chat')?.getAttribute('aria-expanded')).toBe('true');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('keyboard navigation steps through visible tree rows and skips collapsed children', async () => {
    const calls: string[] = [];
    const parent = thread('s-parent', 'Parent Chat');
    const child = thread('s-child', 'Child Agent', {
      parentId: 's-parent',
      threadKind: 'subagent',
    });
    const other = thread('s-other', 'Other Chat');
    const [selected, setSelected] = createSignal<string | null>('s-parent');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatThreadList
          {...listProps({
            threads: [parent, other, child],
            onSelect: (_boardId, sessionId) => {
              calls.push(sessionId);
              setSelected(sessionId);
            },
          })}
          selectedSessionId={selected()}
        />
      ),
      host,
    );
    const press = (key: string): void => {
      const target = findRow(host, 'Parent Chat') ?? host;
      target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    };
    try {
      press('ArrowDown');
      expect(calls.at(-1)).toBe('s-child');
      press('ArrowDown');
      expect(calls.at(-1)).toBe('s-other');
      press('ArrowUp');
      expect(calls.at(-1)).toBe('s-child');

      findToggle(host, 'Parent Chat')?.click();
      setSelected('s-parent');
      await flushUi();
      expect(findRow(host, 'Child Agent')).toBeNull();
      calls.length = 0;
      press('ArrowDown');
      expect(calls.at(-1)).toBe('s-other');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('pulls an idle parent into Active with an active subagent nested below it', () => {
    const parent = thread('s-parent', 'Parent Chat');
    const child = thread('s-child', 'Child Agent', {
      parentId: 's-parent',
      threadKind: 'subagent',
      buildStatus: 'needs_input',
    });
    const { host, dispose } = mount(listProps({ threads: [parent, child] }));
    try {
      const active = host.querySelector<HTMLElement>('section[aria-label="Active"]');
      expect(active).not.toBeNull();
      expect(active?.textContent).toContain('Parent Chat');
      expect(active?.textContent).toContain('Child Agent');
      const activeRows = Array.from(active?.querySelectorAll<HTMLElement>('li') ?? []);
      const parentRow = activeRows.find((row) => row.textContent?.includes('Parent Chat'));
      const childRow = activeRows.find((row) => row.textContent?.includes('Child Agent'));
      expect(parentRow).not.toBeUndefined();
      expect(childRow).not.toBeUndefined();
      expect(childRow?.className).toContain('ml-3');
      expect(childRow?.textContent).toContain('Subagent');
      for (const group of Array.from(
        host.querySelectorAll<HTMLElement>('section[aria-label="Main"]'),
      )) {
        expect(group.textContent).not.toContain('Parent Chat');
        expect(group.textContent).not.toContain('Child Agent');
      }
    } finally {
      dispose();
    }
  });
});

describe('visibleHomeThreads with nested subagents', () => {
  test('counts root Home threads and keeps nested children with visible roots', () => {
    const home0 = thread('home-0', 'Home 0', { isHome: true, boardId: 'b-home' });
    const child0 = thread('child-0', 'Subagent 0', {
      parentId: 'home-0',
      threadKind: 'subagent',
      boardId: 'b-home',
    });
    const child0b = thread('child-0b', 'Subagent 0b', {
      parentId: 'home-0',
      threadKind: 'subagent',
      boardId: 'b-home',
    });
    const home1 = thread('home-1', 'Home 1', { isHome: true, boardId: 'b-home' });
    const home2 = thread('home-2', 'Home 2', { isHome: true, boardId: 'b-home' });

    // Three root Home chats with five total rows: no preview truncation.
    const threeRoots = [home0, child0, child0b, home1, home2];
    expect(
      visibleHomeThreads(threeRoots, {
        expanded: false,
        searching: false,
        selectedSessionId: null,
      }).map((item) => item.session.id),
    ).toEqual(['home-0', 'child-0', 'child-0b', 'home-1', 'home-2']);

    const home3 = thread('home-3', 'Home 3', { isHome: true, boardId: 'b-home' });
    const fourRoots = [...threeRoots, home3];
    expect(
      visibleHomeThreads(fourRoots, {
        expanded: false,
        searching: false,
        selectedSessionId: null,
      }).map((item) => item.session.id),
    ).toEqual(['home-0', 'child-0', 'child-0b', 'home-1', 'home-2']);
    expect(
      visibleHomeThreads(fourRoots, {
        expanded: false,
        searching: false,
        selectedSessionId: 'home-3',
      }).map((item) => item.session.id),
    ).toEqual(['home-0', 'child-0', 'child-0b', 'home-1', 'home-2', 'home-3']);
  });

  test('renders a Home preview by root count and shows the hidden-root count', () => {
    const home0 = thread('home-0', 'Home 0', { isHome: true, boardId: 'b-home' });
    const child0 = thread('child-0', 'Subagent 0', {
      parentId: 'home-0',
      threadKind: 'subagent',
      boardId: 'b-home',
    });
    const home1 = thread('home-1', 'Home 1', { isHome: true, boardId: 'b-home' });
    const home2 = thread('home-2', 'Home 2', { isHome: true, boardId: 'b-home' });
    const home3 = thread('home-3', 'Home 3', { isHome: true, boardId: 'b-home' });
    const { host, dispose } = mount(listProps({ threads: [home0, child0, home1, home2, home3] }));
    try {
      const home = host.querySelector<HTMLElement>('section[aria-label="Home"]');
      expect(home?.textContent).toContain('Home 0');
      expect(home?.textContent).toContain('Subagent 0');
      expect(home?.textContent).toContain('Home 1');
      expect(home?.textContent).toContain('Home 2');
      expect(home?.textContent).not.toContain('Home 3');
      const toggleMore = Array.from(home?.querySelectorAll('button') ?? []).find((button) =>
        button.textContent?.includes('Show 1 more'),
      );
      expect(toggleMore).not.toBeUndefined();
      toggleMore?.click();
      expect(home?.textContent).toContain('Home 3');
      expect(home?.textContent).toContain('Subagent 0');
    } finally {
      dispose();
    }
  });
});
