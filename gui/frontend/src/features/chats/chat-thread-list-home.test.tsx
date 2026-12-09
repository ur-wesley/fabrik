import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasACPSession } from '../../types/canvas';
import { ChatThreadList, type ChatThreadListProps } from './chat-thread-list';
import type { ChatThreadItem } from './chats-types';

function session(id: string, title: string, boardId: string): CanvasACPSession {
  return {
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
  };
}

const homeThread: ChatThreadItem = {
  session: session('s-home', 'Home Thread Alpha', 'b-scratch'),
  boardId: 'b-scratch',
  boardTitle: 'Scratch',
  projectId: 'p-scratch',
  projectTitle: 'Scratch',
  thoughtId: null,
  thoughtTitle: '',
  thoughtKind: 'thread',
  isHome: true,
};

const projectThread: ChatThreadItem = {
  session: session('s-project', 'Project Thread Beta', 'b-main'),
  boardId: 'b-main',
  boardTitle: 'Main',
  projectId: 'p-fabrik',
  projectTitle: 'Fabrik',
  thoughtId: null,
  thoughtTitle: '',
  thoughtKind: 'thread',
  isHome: false,
};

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

function homeSection(host: HTMLElement): HTMLElement | null {
  return host.querySelector<HTMLElement>('section[aria-label="Home"]');
}

describe('ChatThreadList Home section', () => {
  test('renders the Home section after the project threads and lists the Home thread', () => {
    const { host, dispose } = mount(listProps({ threads: [homeThread, projectThread] }));
    try {
      const home = homeSection(host);
      const project = host.querySelector<HTMLElement>('section[aria-label="Main"]');
      expect(home).not.toBeNull();
      expect(project).not.toBeNull();
      expect(home?.textContent).toContain('Home');
      expect(home?.textContent).toContain('Home Thread Alpha');
      expect(home?.textContent).not.toContain('Project Thread Beta');
      expect(project?.textContent).toContain('Project Thread Beta');
      expect(project?.textContent).not.toContain('Home Thread Alpha');
      // Home (no-project) threads sit below the project threads, after a divider.
      const order = project?.compareDocumentPosition(home as Node);
      expect((order ?? 0) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    } finally {
      dispose();
    }
  });

  test('the + button calls onNewHomeThread', () => {
    let calls = 0;
    const { host, dispose } = mount(
      listProps({
        threads: [homeThread, projectThread],
        onNewHomeThread: () => {
          calls += 1;
        },
      }),
    );
    try {
      const button = host.querySelector<HTMLButtonElement>('button[aria-label="New Home chat"]');
      expect(button).not.toBeNull();
      button?.click();
      expect(calls).toBe(1);
    } finally {
      dispose();
    }
  });

  test('shows the matching-empty Home text when the search hides every Home thread', () => {
    const { host, dispose } = mount(listProps({ threads: [projectThread], searchQuery: 'Beta' }));
    try {
      expect(homeSection(host)?.textContent).toContain('No matching Home chats');
      expect(homeSection(host)?.textContent).not.toContain('No Home chats yet');
      expect(homeSection(host)?.textContent).not.toContain('Home Thread Alpha');
    } finally {
      dispose();
    }
  });

  test('shows the scoped empty Project section instead of "No active threads" when Home chats exist', () => {
    const { host, dispose } = mount(listProps({ threads: [homeThread] }));
    try {
      const project = host.querySelector<HTMLElement>('section[aria-label="Project"]');
      expect(homeSection(host)?.textContent).toContain('Home Thread Alpha');
      expect(project).not.toBeNull();
      expect(project?.textContent).toContain('No project threads yet');
      expect(host.querySelector('button[aria-label="New project thread"]')).not.toBeNull();
      expect(host.textContent).not.toContain('No active threads');
    } finally {
      dispose();
    }
  });

  test('shows "No active threads" when neither project nor Home threads exist', () => {
    const { host, dispose } = mount(listProps({ threads: [] }));
    try {
      expect(host.textContent).toContain('No active threads');
      expect(homeSection(host)?.textContent).toContain('No Home chats yet');
    } finally {
      dispose();
    }
  });

  test('shows matching/archived empty Project text when Home chats match', () => {
    const filtered = mount(listProps({ threads: [homeThread], searchQuery: 'Alpha' }));
    try {
      expect(filtered.host.textContent).toContain('No matching project threads');
    } finally {
      filtered.dispose();
    }

    const archived = mount(listProps({ threads: [homeThread], viewFilter: 'archived' }));
    try {
      expect(archived.host.textContent).toContain('No archived project threads');
    } finally {
      archived.dispose();
    }
  });

  test('shows the empty Home text and the + button when there are no Home threads', () => {
    const { host, dispose } = mount(listProps({ threads: [projectThread] }));
    try {
      expect(homeSection(host)?.textContent).toContain('No Home chats yet');
      expect(host.querySelector('button[aria-label="New Home chat"]')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  test('floats needs-input threads into the Active group and deduplicates below', () => {
    const activeThread: ChatThreadItem = {
      ...projectThread,
      session: { ...projectThread.session, build_status: 'needs_input' },
    };
    const { host, dispose } = mount(listProps({ threads: [activeThread, projectThread] }));
    try {
      const active = host.querySelector<HTMLElement>('section[aria-label="Active"]');
      expect(active).not.toBeNull();
      expect(active?.textContent).toContain('Project Thread Beta');
      expect(active?.textContent).toContain('Needs input');
    } finally {
      dispose();
    }
  });

  test('renders worktree branch, diff stats and build status in the row meta line', () => {
    const buildThread: ChatThreadItem = {
      ...projectThread,
      session: {
        ...projectThread.session,
        thread_kind: 'build',
        build_status: 'review',
        worktree_branch: 'fabrik/chat-my-change-a1b2',
      },
    };
    const { host, dispose } = mount(
      listProps({
        threads: [buildThread],
        diffStatsBySessionId: {
          [buildThread.session.id]: {
            session_id: buildThread.session.id,
            files_changed: 2,
            additions: 84,
            deletions: 12,
            dirty: true,
          },
        },
      }),
    );
    try {
      expect(host.textContent).toContain('my-change');
      expect(host.textContent).toContain('+84');
      expect(host.textContent).toContain('-12');
      expect(host.textContent).toContain('Review');
      expect(host.textContent).toContain('Build');
    } finally {
      dispose();
    }
  });

  test('shows the builds empty text for the builds filter', () => {
    const { host, dispose } = mount(listProps({ threads: [], viewFilter: 'builds' }));
    try {
      expect(host.textContent).toContain('No build threads yet');
    } finally {
      dispose();
    }
  });
});
