import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { AgentStreamConsole, type AgentStreamEvent } from './agent-stream-console';
import { buildChatOutline } from './chat-outline';

function mockRect(top: number, height: number): DOMRect {
  return {
    top,
    bottom: top + height,
    height,
    left: 0,
    right: 600,
    width: 600,
    x: 0,
    y: top,
    toJSON: () => ({}),
  } as DOMRect;
}

function makeUserEvents(count: number, prefix = 'evt'): AgentStreamEvent[] {
  return Array.from({ length: count }, (_, i) => ({
    id: `${prefix}-${i}`,
    kind: 'text' as const,
    label: 'You',
    body: `Message ${i}`,
    role: 'user' as const,
    timestamp: '2026-11-24T16:20:00Z',
  }));
}

interface CapturedResizeObserver {
  readonly callback: ResizeObserverCallback;
  readonly targets: Element[];
}

function installResizeObserverMock(): {
  readonly observers: CapturedResizeObserver[];
  readonly restore: () => void;
} {
  const original = globalThis.ResizeObserver;
  const observers: CapturedResizeObserver[] = [];
  globalThis.ResizeObserver = class MockResizeObserver {
    private readonly targets: Element[] = [];

    constructor(callback: ResizeObserverCallback) {
      observers.push({ callback, targets: this.targets });
    }

    observe(target: Element): void {
      this.targets.push(target);
    }

    unobserve(): void {}

    disconnect(): void {}
  } as unknown as typeof ResizeObserver;
  return {
    observers,
    restore: () => {
      globalThis.ResizeObserver = original;
    },
  };
}

function fireResizeObserver(observer: CapturedResizeObserver): void {
  observer.callback([], {} as ResizeObserver);
}

function spacerHeight(host: HTMLElement): number {
  const spacer = host.querySelector<HTMLElement>('[data-virtual-spacer="top"]');
  if (spacer === null) return -1;
  return Number.parseFloat(spacer.style.height);
}

/** Text a sighted user reads: screen-reader-only live regions repeat it, so they are dropped. */
function visibleText(host: HTMLElement): string {
  const clone = host.cloneNode(true) as HTMLElement;
  for (const node of clone.querySelectorAll('.sr-only')) {
    node.remove();
  }
  return clone.textContent ?? '';
}

function scrollerOf(host: HTMLElement): HTMLDivElement | null {
  return host.querySelector<HTMLDivElement>('[aria-label="Agent stream"]');
}

function setScrollGeometry(
  scroller: HTMLDivElement,
  geometry: { readonly scrollHeight: number; readonly clientHeight: number },
): void {
  Object.defineProperty(scroller, 'scrollHeight', {
    configurable: true,
    get: () => geometry.scrollHeight,
  });
  Object.defineProperty(scroller, 'clientHeight', {
    configurable: true,
    get: () => geometry.clientHeight,
  });
}

const ACTIVE_TOOL_EVENTS: readonly AgentStreamEvent[] = [
  {
    id: 'user-1',
    kind: 'text',
    label: 'You',
    body: 'Inspect the repository status',
    role: 'user',
    timestamp: '2026-11-24T16:20:00Z',
  },
  {
    id: 'tool-1',
    kind: 'tool_start',
    tool: 'shell',
    label: 'shell',
    body: 'git status --short',
    status: 'running',
    taskId: 'task-1',
    role: 'assistant',
    timestamp: '2026-11-24T16:20:01Z',
  },
];

describe('AgentStreamConsole live working view', () => {
  test('renders inline working steps in chat mode without a duplicated bottom activity box', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={ACTIVE_TOOL_EVENTS}
            streaming={true}
            centeredLayout={true}
            modelLabel="claude-sonnet"
          />
        </AppProvider>
      ),
      host,
    );
    try {
      // The work log folds into one live line; its steps stay hidden until expanded.
      const fold = host.querySelector<HTMLElement>('[aria-expanded]');
      expect(fold?.textContent).toContain('Working for');
      expect(fold?.textContent).toContain('shell');
      expect(fold?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent).not.toContain('git status --short');
      expect(host.querySelector('[data-testid="turn-live-indicator"]')).toBeNull();
      expect(host.querySelectorAll('.animate-spin').length).toBe(0);
      expect(host.querySelector('[data-testid="live-activity-bar"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders a lone Starting agent activity as a single flat row, not a duplicated nested row', () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'user-1',
        kind: 'text',
        label: 'You',
        body: 'Kick off the run',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'start-1',
        kind: 'activity',
        label: 'Starting agent',
        status: 'running',
        body: '',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
    ];

    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events}
            streaming={true}
            centeredLayout={true}
            modelLabel="grok-4.7-high"
          />
        </AppProvider>
      ),
      host,
    );
    try {
      // The fold label names the running activity; the collapsed row stays unrendered.
      expect(visibleText(host).split('Starting agent').length - 1).toBe(1);
      // bare placeholder group renders no collapsible step list
      expect(host.querySelectorAll('.stream-collapsible-content').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders the Antigravity session marker at most once while the turn runs', () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'user-1',
        kind: 'text',
        label: 'You',
        body: 'Kick off the run',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'start-agent-1',
        kind: 'activity',
        label: 'Starting agent',
        status: 'running',
        body: '',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
      {
        id: 'session-1',
        kind: 'activity',
        label: 'Antigravity session',
        status: 'start',
        body: '',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:02Z',
      },
    ];

    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events}
            streaming={true}
            centeredLayout={true}
            modelLabel="antigravity"
          />
        </AppProvider>
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text.split('Antigravity session').length - 1).toBeLessThanOrEqual(1);
      expect(host.querySelectorAll('.stream-collapsible-content').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders multi-part streaming turn with zero spinners, collapsed completed groups, and concise code summaries', () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'u-multi',
        kind: 'text',
        label: 'You',
        body: 'Inspect canvas board',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'th-done',
        kind: 'thinking',
        label: 'reasoning',
        body: 'Evaluating board access and reading state.',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
      {
        id: 'txt-0',
        kind: 'text',
        label: 'Assistant',
        body: 'Scoping the minimap request now.',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
      {
        id: 'ex-start',
        kind: 'tool_start',
        tool: 'Execute',
        label: 'Execute',
        taskId: 'exec-1',
        status: 'running',
        body: '{"code":"return await tools.fabrik.canvas_state({board_id: \\"cb-211596fd\\"});"}',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:02Z',
      },
      {
        id: 'ex-end',
        kind: 'tool_end',
        tool: 'Execute',
        label: 'Execute',
        taskId: 'exec-1',
        status: 'completed',
        body: '{"code":"return await tools.fabrik.canvas_state({board_id: \\"cb-211596fd\\"});"}',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:03Z',
      },
      {
        id: 'txt-1',
        kind: 'text',
        label: 'Assistant live',
        body: 'Pulling board state now.',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:04Z',
      },
      {
        id: 'ex-active',
        kind: 'tool_start',
        tool: 'shell',
        label: 'shell',
        taskId: 'shell-2',
        status: 'running',
        body: '{"command":"rg -n minimap gui/frontend"}',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:05Z',
      },
    ];

    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events}
            streaming={true}
            centeredLayout={true}
            modelLabel="claude-sonnet"
          />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.querySelectorAll('.animate-spin').length).toBe(0);
      expect(host.querySelector('[data-testid="turn-live-indicator"]')).toBeNull();
      // Work between replies gets its own fold, in order: fold, reply, fold, reply, fold.
      const folds = [...host.querySelectorAll<HTMLElement>('[aria-expanded]')];
      expect(folds.length).toBe(3);
      expect(folds.every((f) => f.getAttribute('aria-expanded') === 'false')).toBe(true);
      const text = host.textContent ?? '';
      expect(text.indexOf('Scoping the minimap request now.')).toBeLessThan(
        text.indexOf('Worked for 1s'),
      );
      expect(text.indexOf('Worked for 1s')).toBeLessThan(text.indexOf('Pulling board state now.'));
      expect(text.indexOf('Pulling board state now.')).toBeLessThan(text.indexOf('Working for'));

      // Earlier runs settle once a reply follows; only the trailing run stays live.
      expect(folds[1]?.textContent).toContain('Worked for 1s');
      expect(folds[2]?.textContent).toContain('Working for');

      // Steps stay folded; opening the middle fold reveals only its own steps.
      expect(host.textContent).not.toContain('fabrik.canvas_state(cb-211596fd)');
      folds[1]?.click();
      expect(host.textContent).toContain('fabrik.canvas_state(cb-211596fd)');
      expect(host.textContent).not.toContain('{"code":');
      expect(folds[1]?.getAttribute('aria-expanded')).toBe('true');
      expect(folds[0]?.getAttribute('aria-expanded')).toBe('false');
      expect(folds[2]?.getAttribute('aria-expanded')).toBe('false');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders working steps in terminal agent mode without a duplicated bottom activity box', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={ACTIVE_TOOL_EVENTS} streaming={true} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      // Terminal rows share StreamStepGroupView, so a running group also starts collapsed here.
      expect(host.textContent).toContain('shell');
      expect(host.textContent).not.toContain('git status --short');
      expect(host.querySelector('[data-testid="live-activity-bar"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('stamps outline heading anchors matching buildChatOutline and jumps to anchors', async () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'u-1',
        kind: 'text',
        label: 'You',
        body: 'Outline this plan',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'a-1',
        kind: 'text',
        label: 'Assistant',
        body: '# Architecture\nDetails\n## Verification\nChecks',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:05Z',
      },
    ];
    const outline = buildChatOutline(events, false);
    const host = document.createElement('div');
    document.body.appendChild(host);
    let jumpFn: ((anchorId: string) => void) | undefined;
    const activeIds: Array<string | null> = [];

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events}
            centeredLayout={true}
            onJumpAnchorReady={(fn) => {
              jumpFn = fn;
            }}
            onActiveOutlineChange={(id) => {
              activeIds.push(id);
            }}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      await Promise.resolve();
      const expectedAnchors = outline[0]?.headings.map((h) => h.anchorId) ?? [];
      const renderedAnchors = [...host.querySelectorAll<HTMLElement>('[data-outline-anchor]')].map(
        (el) => el.getAttribute('data-outline-anchor'),
      );
      expect(renderedAnchors).toEqual(expectedAnchors);
      expect(expectedAnchors).toEqual(['a-1:h:0', 'a-1:h:1']);

      const headingEl = host.querySelector<HTMLElement>('[data-outline-anchor="a-1:h:1"]');
      let scrolledHeading = false;
      if (headingEl !== null) {
        headingEl.scrollIntoView = () => {
          scrolledHeading = true;
        };
      }
      const turnEl = host.querySelector<HTMLElement>('[data-turn-anchor="u-1"]');
      let scrolledTurn = false;
      if (turnEl !== null) {
        turnEl.scrollIntoView = () => {
          scrolledTurn = true;
        };
      }

      jumpFn?.('a-1:h:1');
      jumpFn?.('u-1');
      expect(scrolledHeading).toBe(true);
      expect(scrolledTurn).toBe(true);
      expect(activeIds).toContain('a-1:h:1');
      expect(activeIds).toContain('u-1');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('preserves historical turn DOM nodes across streaming token updates', () => {
    const initial: readonly AgentStreamEvent[] = [
      {
        id: 'u-1',
        kind: 'text',
        label: 'You',
        body: 'First question',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'a-1',
        kind: 'text',
        label: 'Assistant',
        body: 'First answer',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:02Z',
      },
      {
        id: 'u-2',
        kind: 'text',
        label: 'You',
        body: 'Second question',
        role: 'user',
        timestamp: '2026-11-24T16:20:05Z',
      },
      {
        id: 'a-2',
        kind: 'text',
        label: 'Assistant live',
        body: 'Streaming start',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:06Z',
      },
    ];
    const [events, setEvents] = createSignal(initial);
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={events()} streaming={true} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      const firstTurnNode = host.querySelector<HTMLElement>('[data-turn-anchor="a-1"]');
      expect(firstTurnNode).not.toBeNull();

      setEvents([
        ...initial.slice(0, 3),
        {
          id: 'a-2',
          kind: 'text',
          label: 'Assistant live',
          body: 'Streaming start — more tokens arriving',
          role: 'assistant',
          timestamp: '2026-11-24T16:20:07Z',
        },
      ]);

      const firstTurnNodeAfter = host.querySelector<HTMLElement>('[data-turn-anchor="a-1"]');
      expect(firstTurnNodeAfter).toBe(firstTurnNode);
      expect(host.textContent).toContain('more tokens arriving');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('stops tail-follow on upward wheel and restores pin on Jump to bottom click', () => {
    const initialWheelEvents: readonly AgentStreamEvent[] = [
      {
        id: 'u-wheel',
        kind: 'text',
        label: 'You',
        body: 'Stream output',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'a-wheel',
        kind: 'text',
        label: 'Assistant live',
        body: 'Chunk 1',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
    ];
    const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>(initialWheelEvents);
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={events()} streaming={true} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      const scroller = host.querySelector<HTMLDivElement>('[aria-label="Agent stream"]');
      expect(scroller).not.toBeNull();
      if (scroller === null) {
        return;
      }

      let currentHeight = 1000;
      Object.defineProperty(scroller, 'scrollHeight', {
        configurable: true,
        get: () => currentHeight,
      });
      Object.defineProperty(scroller, 'clientHeight', {
        configurable: true,
        get: () => 400,
      });
      scroller.scrollTop = 600;

      const wheelEvent = new window.WheelEvent('wheel', { deltaY: -40, bubbles: true });
      scroller.dispatchEvent(wheelEvent);
      scroller.scrollTop = 520;
      scroller.dispatchEvent(new window.Event('scroll'));

      // New streaming chunk grows scrollHeight; unpinned scrollTop must not be yanked.
      currentHeight = 1300;
      const firstEvent = initialWheelEvents[0];
      if (firstEvent === undefined) {
        return;
      }
      setEvents([
        firstEvent,
        {
          id: 'a-wheel',
          kind: 'text',
          label: 'Assistant live',
          body: 'Chunk 1\n\nChunk 2',
          role: 'assistant',
          timestamp: '2026-11-24T16:20:02Z',
        },
      ]);
      expect(scroller.scrollTop).toBe(520);

      const jumpBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Jump to bottom"]');
      expect(jumpBtn).not.toBeNull();
      jumpBtn?.click();
      expect(host.querySelector('button[aria-label="Jump to bottom"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('sets turn indicator to latest turn on open even when last assistant turn fills viewport, and updates on scroll and chat switch', async () => {
    const threeTurns: readonly AgentStreamEvent[] = [
      {
        id: 'u-1',
        kind: 'text',
        label: 'You',
        body: 'Turn one prompt',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
      {
        id: 'a-1',
        kind: 'text',
        label: 'Assistant',
        body: 'Turn one answer',
        role: 'assistant',
        timestamp: '2026-11-24T16:20:01Z',
      },
      {
        id: 'u-2',
        kind: 'text',
        label: 'You',
        body: 'Turn two prompt',
        role: 'user',
        timestamp: '2026-11-24T16:21:00Z',
      },
      {
        id: 'a-2',
        kind: 'text',
        label: 'Assistant',
        body: 'Turn two long answer',
        role: 'assistant',
        timestamp: '2026-11-24T16:21:01Z',
      },
      {
        id: 'u-3',
        kind: 'text',
        label: 'You',
        body: 'Turn three prompt',
        role: 'user',
        timestamp: '2026-11-24T16:22:00Z',
      },
      {
        id: 'a-3',
        kind: 'text',
        label: 'Assistant',
        body: 'Turn three very tall answer',
        role: 'assistant',
        timestamp: '2026-11-24T16:22:01Z',
      },
    ];
    const twoTurns: readonly AgentStreamEvent[] = threeTurns.slice(0, 4).map((ev) => ({
      ...ev,
      id: `chat2-${ev.id}`,
    }));

    const [scrollKey, setScrollKey] = createSignal('chat-1');
    const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>(threeTurns);

    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            scrollKey={scrollKey()}
            events={events()}
            centeredLayout={true}
            showTurnRail={true}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      const scroller = host.querySelector<HTMLDivElement>('[aria-label="Agent stream"]');
      expect(scroller).not.toBeNull();
      if (scroller === null) {
        return;
      }

      // Simulate a 400px viewport over a 2000px thread scrolled to bottom (scrollTop = 1600):
      // Turn 1: [0..400], Turn 2: [400..1100], Turn 3 user: [1100..1160] (offscreen above),
      // Turn 3 assistant: [1160..2000] (fills viewport [0..400] at scrollTop=1600).
      Object.defineProperty(scroller, 'scrollHeight', { configurable: true, get: () => 2000 });
      Object.defineProperty(scroller, 'clientHeight', { configurable: true, get: () => 400 });
      scroller.getBoundingClientRect = () => mockRect(0, 400);

      const layoutBounds: Record<string, [number, number]> = {
        'u-1': [0, 80],
        'a-1': [80, 320],
        'u-2': [400, 80],
        'a-2': [480, 620],
        'u-3': [1100, 60],
        'a-3': [1160, 840],
        'chat2-u-1': [0, 80],
        'chat2-a-1': [80, 320],
        'chat2-u-2': [400, 80],
        'chat2-a-2': [480, 620],
      };

      const attachLayoutRects = (): void => {
        for (const node of host.querySelectorAll<HTMLElement>('[data-turn-anchor]')) {
          const id = node.getAttribute('data-turn-anchor') ?? '';
          const bounds = layoutBounds[id];
          if (bounds !== undefined) {
            node.getBoundingClientRect = () => mockRect(bounds[0] - scroller.scrollTop, bounds[1]);
          }
        }
      };

      // Initially opened at bottom (scrollTop=1600, u-3 is above viewport at -500).
      attachLayoutRects();
      scroller.scrollTop = 1600;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(host.textContent).toContain('3 of 3 turns');
      expect(host.querySelector('[data-turn-dot="3"]')?.getAttribute('aria-current')).toBe('true');

      // Scroll up into Turn 2's tall assistant reply (u-2 is at -200, offscreen above).
      scroller.scrollTop = 600;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(host.textContent).toContain('2 of 3 turns');
      expect(host.querySelector('[data-turn-dot="2"]')?.getAttribute('aria-current')).toBe('true');

      // Scroll up to Turn 1.
      scroller.scrollTop = 0;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(host.textContent).toContain('1 of 3 turns');
      expect(host.querySelector('[data-turn-dot="1"]')?.getAttribute('aria-current')).toBe('true');

      // Switch to another chat with 2 turns — must snap to bottom and show 2 of 2 turns.
      Object.defineProperty(scroller, 'scrollHeight', { configurable: true, get: () => 1100 });
      setScrollKey('chat-2');
      setEvents(twoTurns);
      attachLayoutRects();
      scroller.scrollTop = 700;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(host.textContent).toContain('2 of 2 turns');
      expect(host.querySelector('[data-turn-dot="2"]')?.getAttribute('aria-current')).toBe('true');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('virtualizes long event lists above threshold with spacer elements', () => {
    const manyEvents: AgentStreamEvent[] = [];
    for (let i = 0; i < 160; i += 1) {
      manyEvents.push({
        id: `evt-${i}`,
        kind: 'text',
        label: i % 2 === 0 ? 'You' : 'Agent',
        body: `Message ${i}`,
        role: i % 2 === 0 ? 'user' : 'assistant',
        timestamp: '2026-11-24T16:20:00Z',
      });
    }
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={manyEvents} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      const renderedTurns = host.querySelectorAll('[data-turn-anchor]');
      expect(renderedTurns.length).toBeGreaterThan(0);
      expect(renderedTurns.length).toBeLessThan(manyEvents.length / 2);
      expect(host.querySelector('[data-virtual-spacer="top"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders inline Starting row below trailing user bubble while streaming has zero assistant events', async () => {
    const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>([
      {
        id: 'u-pending',
        kind: 'text',
        label: 'You',
        body: 'Start checking the repo',
        role: 'user',
        timestamp: '2026-12-01T19:00:00Z',
      },
    ]);
    const [streaming, setStreaming] = createSignal(true);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events()}
            streaming={streaming()}
            centeredLayout={true}
            modelLabel="composer-2.5"
          />
        </AppProvider>
      ),
      host,
    );
    try {
      const startingRow = host.querySelector('[data-testid="turn-starting-row"]');
      expect(startingRow).not.toBeNull();
      expect(startingRow?.textContent).toContain('Starting');
      expect(startingRow?.textContent).toContain('composer-2.5');

      // Once an assistant event arrives, the real assistant turn replaces the pending Starting row.
      setEvents((prev) => [
        ...prev,
        {
          id: 'live-start-1',
          kind: 'activity',
          label: 'Starting agent',
          status: 'running',
          body: '',
          role: 'assistant',
          timestamp: '2026-12-01T19:00:01Z',
        },
      ]);
      await Promise.resolve();
      expect(host.querySelector('[data-testid="turn-starting-row"]')).toBeNull();

      // If streaming stops with no assistant events, the Starting row disappears as well.
      setEvents([
        {
          id: 'u-pending',
          kind: 'text',
          label: 'You',
          body: 'Start checking the repo',
          role: 'user',
          timestamp: '2026-12-01T19:00:00Z',
        },
      ]);
      setStreaming(false);
      await Promise.resolve();
      expect(host.querySelector('[data-testid="turn-starting-row"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders a long model label in full, wrapped instead of truncated, in centered turns and the starting row', async () => {
    const modelLabel = 'opencode-go/muse-ember-1.1-flash';
    const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>([
      {
        id: 'u-long-model',
        kind: 'text',
        label: 'You',
        body: 'Start checking the repo',
        role: 'user',
        timestamp: '2026-12-01T19:00:00Z',
      },
    ]);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole
            events={events()}
            streaming={true}
            centeredLayout={true}
            modelLabel={modelLabel}
          />
        </AppProvider>
      ),
      host,
    );
    const expectFullLabel = (label: Element | null): void => {
      expect(label).not.toBeNull();
      expect(label?.textContent).toBe(modelLabel);
      expect(label?.className).not.toContain('truncate');
      expect(label?.className).not.toContain('max-w-48');
    };
    try {
      // Pending starting row: the whole model name is rendered and may wrap.
      expectFullLabel(
        host.querySelector(
          '[data-testid="turn-starting-row"] [data-testid="assistant-model-label"]',
        ),
      );

      // The settled centered assistant turn header keeps the full name too.
      setEvents((prev) => [
        ...prev,
        {
          id: 'a-long-model',
          kind: 'text',
          label: 'Assistant',
          body: 'Working on it.',
          role: 'assistant',
          timestamp: '2026-12-01T19:00:01Z',
        },
      ]);
      await Promise.resolve();
      expect(host.querySelector('[data-testid="turn-starting-row"]')).toBeNull();
      expectFullLabel(host.querySelector('[data-testid="assistant-model-label"]'));
    } finally {
      dispose();
      host.remove();
    }
  });

  test('terminal virtualized list recomputes its slice after row heights are measured', async () => {
    const resize = installResizeObserverMock();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={makeUserEvents(160)} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      const scroller = scrollerOf(host);
      expect(scroller).not.toBeNull();
      if (scroller === null) return;
      setScrollGeometry(scroller, { scrollHeight: 16000, clientHeight: 400 });

      const before = spacerHeight(host);
      expect(before).toBeGreaterThan(0);

      // Shrink every rendered row below the 96px default; the virtualizer must
      // pick up the measured heights and recompute the window.
      for (const row of host.querySelectorAll<HTMLElement>('[data-turn-anchor]')) {
        row.getBoundingClientRect = () => mockRect(0, 50);
      }
      for (const observer of resize.observers) {
        if (observer.targets.some((target) => target.hasAttribute('data-turn-anchor'))) {
          fireResizeObserver(observer);
        }
      }
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(spacerHeight(host)).toBeLessThan(before);
    } finally {
      dispose();
      host.remove();
      resize.restore();
    }
  });

  test('terminal virtual top spacer subtracts the flex gap to avoid double spacing', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={makeUserEvents(160)} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      const scroller = scrollerOf(host);
      expect(scroller).not.toBeNull();
      if (scroller === null) return;
      setScrollGeometry(scroller, { scrollHeight: 20000, clientHeight: 400 });

      // Unpin and land at scrollTop 5000. With 160 rows at the 96px default and
      // an 8px flex gap, item 43 starts at 4472px; the top spacer renders that
      // offset minus one gap: 4464px.
      scroller.dispatchEvent(new window.WheelEvent('wheel', { deltaY: -40, bubbles: true }));
      scroller.scrollTop = 5000;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(spacerHeight(host)).toBe(4464);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('does not show Jump to bottom when content resizes while unpinned', async () => {
    const resize = installResizeObserverMock();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={makeUserEvents(4)} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      const scroller = scrollerOf(host);
      expect(scroller).not.toBeNull();
      if (scroller === null) return;
      let scrollHeight = 1000;
      Object.defineProperty(scroller, 'scrollHeight', {
        configurable: true,
        get: () => scrollHeight,
      });
      Object.defineProperty(scroller, 'clientHeight', { configurable: true, get: () => 400 });
      scroller.getBoundingClientRect = () => mockRect(0, 400);

      scroller.dispatchEvent(new window.WheelEvent('wheel', { deltaY: -40, bubbles: true }));
      scroller.scrollTop = 300;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(host.querySelector('button[aria-label="Jump to bottom"]')).toBeNull();

      // Virtualizer height adjustments grow the content while the user is
      // reading. That must not be treated as new content below.
      scrollHeight = 1400;
      const contentHost = scroller.firstElementChild;
      const contentObserver = resize.observers.find((observer) =>
        observer.targets.includes(contentHost ?? scroller),
      );
      expect(contentObserver).toBeDefined();
      if (contentObserver !== undefined) {
        fireResizeObserver(contentObserver);
      }
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(host.querySelector('button[aria-label="Jump to bottom"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      resize.restore();
    }
  });

  test('syncs virtual metrics when the scroll key switches so the slice matches the snapped bottom', async () => {
    const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>(makeUserEvents(160));
    const [scrollKey, setScrollKey] = createSignal('chat-1');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={events()} scrollKey={scrollKey()} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      const scroller = scrollerOf(host);
      expect(scroller).not.toBeNull();
      if (scroller === null) return;

      let scrollHeight = 20000;
      Object.defineProperty(scroller, 'scrollHeight', {
        configurable: true,
        get: () => scrollHeight,
      });
      Object.defineProperty(scroller, 'clientHeight', { configurable: true, get: () => 400 });

      scroller.dispatchEvent(new window.WheelEvent('wheel', { deltaY: -40, bubbles: true }));
      scroller.scrollTop = 5000;
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 20));

      // A 20-row thread totals 20 * 96 + 19 * 8 = 2072px; snapped bottom is 1672px.
      scrollHeight = 2072;
      setEvents(makeUserEvents(20, 'chat2-evt'));
      setScrollKey('chat-2');
      await new Promise((resolve) => setTimeout(resolve, 30));

      const afterSwitch = spacerHeight(host);
      expect(afterSwitch).toBeGreaterThanOrEqual(0);

      // Metrics were synced with the snap; a redundant scroll event must not move the slice.
      scroller.dispatchEvent(new window.Event('scroll'));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(spacerHeight(host)).toBe(afterSwitch);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders slash badges and used-agent badges for user slash messages', async () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'u-slash',
        kind: 'text',
        label: 'You',
        body: '/plan dark mode',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
    ];
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={events} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 50));
      const slashBadge = host.querySelector('.fabrik-slash-badge[data-slash-command="plan"]');
      expect(slashBadge).not.toBeNull();
      const badgeStrip = host.querySelector('[data-testid="user-turn-agent-badges"]');
      expect(badgeStrip).not.toBeNull();
      expect(badgeStrip?.textContent).toContain('Plan');
      expect(badgeStrip?.querySelector('[data-agent-glyph="architect"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders used-agent badges for user @mention messages', async () => {
    const events: readonly AgentStreamEvent[] = [
      {
        id: 'u-mention',
        kind: 'text',
        label: 'You',
        body: '@explore check the repo layout',
        role: 'user',
        timestamp: '2026-11-24T16:20:00Z',
      },
    ];
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={events} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 50));
      const badgeStrip = host.querySelector('[data-testid="user-turn-agent-badges"]');
      expect(badgeStrip).not.toBeNull();
      expect(badgeStrip?.querySelector('[data-agent-glyph="explore"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});

/**
 * Mirrors the browser cascade for `user-select`: text is selectable when a
 * `select-text` ancestor is reached before any `select-none` one. The app shell
 * puts `select-none` on `<body>`, so every chat surface has to opt back in.
 */
function isTextSelectable(start: Element | null): boolean {
  let node: Element | null = start;
  while (node !== null) {
    if (node.classList.contains('select-text')) {
      return true;
    }
    if (node.classList.contains('select-none')) {
      return false;
    }
    node = node.parentElement;
  }
  return false;
}

/** Node holding exactly `text` inside rendered prose, i.e. what a user drags over. */
function proseTextHost(root: ParentNode, text: string): HTMLElement | null {
  for (const prose of root.querySelectorAll<HTMLElement>('.canvas-chat-prose')) {
    for (const el of prose.querySelectorAll<HTMLElement>('p, li, pre, code, h1, h2, h3')) {
      if ((el.textContent ?? '').trim() === text) {
        return el;
      }
    }
  }
  return null;
}

const SELECTION_EVENTS: readonly AgentStreamEvent[] = [
  {
    id: 'sel-user',
    kind: 'text',
    label: 'You',
    body: 'Inspect the repository status',
    role: 'user',
    timestamp: '2026-11-24T16:20:00Z',
  },
  {
    id: 'sel-tool',
    kind: 'tool_start',
    tool: 'shell',
    label: 'shell',
    body: 'git status --short',
    status: 'completed',
    taskId: 'sel-task',
    role: 'assistant',
    timestamp: '2026-11-24T16:20:01Z',
  },
  {
    id: 'sel-error',
    kind: 'error',
    label: 'Tool failed',
    body: 'exit status 1',
    role: 'assistant',
    timestamp: '2026-11-24T16:20:02Z',
  },
  {
    id: 'sel-reply',
    kind: 'text',
    label: 'Assistant',
    body: 'Scoped the change to the stream rows.',
    role: 'assistant',
    timestamp: '2026-11-24T16:20:03Z',
  },
];

async function flushSelectionUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 40));
}

describe('AgentStreamConsole text selection', () => {
  test('centered chat turns render message and response prose as selectable text', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={SELECTION_EVENTS} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      await flushSelectionUi();
      const userText = proseTextHost(host, 'Inspect the repository status');
      const replyText = proseTextHost(host, 'Scoped the change to the stream rows.');
      expect(userText).not.toBeNull();
      expect(replyText).not.toBeNull();
      expect(isTextSelectable(userText)).toBe(true);
      expect(isTextSelectable(replyText)).toBe(true);

      const scroller = scrollerOf(host);
      expect(scroller?.classList.contains('select-text')).toBe(true);
      const proseBlocks = [...host.querySelectorAll<HTMLElement>('.canvas-chat-prose')];
      expect(proseBlocks.length).toBeGreaterThan(0);
      for (const prose of proseBlocks) {
        expect(prose.classList.contains('select-text')).toBe(true);
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('terminal rows keep tool output and error bodies selectable', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={SELECTION_EVENTS} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      await flushSelectionUi();
      const errorBody = host.querySelector<HTMLElement>('pre');
      expect(errorBody?.textContent?.trim()).toBe('exit status 1');
      expect(errorBody?.classList.contains('select-text')).toBe(true);
      expect(isTextSelectable(errorBody)).toBe(true);
      expect(isTextSelectable(proseTextHost(host, 'Inspect the repository status'))).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('chat controls stay non-selectable so drags copy content, not chrome', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={SELECTION_EVENTS} variant="terminal" />
        </AppProvider>
      ),
      host,
    );
    try {
      await flushSelectionUi();
      const copyButton = host.querySelector<HTMLElement>('button[aria-label="Copy message"]');
      expect(copyButton).not.toBeNull();
      expect(copyButton?.classList.contains('select-none')).toBe(true);
      expect(isTextSelectable(copyButton)).toBe(false);
      const badge = host.querySelector<HTMLElement>('.select-none.tabular-nums');
      expect(isTextSelectable(badge)).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('pointerdown inside message text neither prevents default nor clears the selection', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={SELECTION_EVENTS} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      await flushSelectionUi();
      const paragraph = proseTextHost(host, 'Inspect the repository status');
      expect(paragraph).not.toBeNull();
      const selection = { toString: () => 'Inspect the repository status' } as Selection;
      const originalGetSelection = window.getSelection;
      window.getSelection = () => selection;
      try {
        const event = new PointerEvent('pointerdown', {
          bubbles: true,
          cancelable: true,
          button: 0,
        });
        paragraph?.dispatchEvent(event);
        expect(event.defaultPrevented).toBe(false);
        expect(window.getSelection()).toBe(selection);
      } finally {
        window.getSelection = originalGetSelection;
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('copies a live drag selection from a chat turn through the context menu', async () => {
    const copied: string[] = [];
    const originalClipboard = navigator.clipboard;
    const originalGetSelection = window.getSelection;
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        writeText: async (text: string) => {
          copied.push(text);
        },
      },
      configurable: true,
    });
    window.getSelection = () =>
      ({ toString: () => 'Scoped the change to the stream rows.' }) as Selection;

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <AgentStreamConsole events={SELECTION_EVENTS} centeredLayout={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      await flushSelectionUi();
      const reply = proseTextHost(host, 'Scoped the change to the stream rows.');
      expect(reply).not.toBeNull();
      reply?.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 12,
          clientY: 12,
        }),
      );
      await flushSelectionUi();
      const items = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')];
      expect(items.map((el) => el.textContent?.trim())).toEqual(['Copy Selection']);
      items[0]?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await flushSelectionUi();
      expect(copied).toEqual(['Scoped the change to the stream rows.']);
    } finally {
      dispose();
      host.remove();
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
      window.getSelection = originalGetSelection;
      Object.defineProperty(navigator, 'clipboard', {
        value: originalClipboard,
        configurable: true,
      });
    }
  });
});
