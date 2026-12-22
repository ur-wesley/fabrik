import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { toStreamEvents } from '../../features/chats/canvas-chat-text';
import { canvasChatHTMLRendersApi } from '../../lib/api/canvas-chat-html-renders';
import type { CanvasChatHTMLRender } from '../../types/canvas';
import { AgentStreamConsole, type AgentStreamEvent } from './agent-stream-console';
import type { TurnActions } from './turn-actions';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  document.body.innerHTML = '';
});

const SHELL_START: AgentStreamEvent = {
  id: 'tool-1',
  kind: 'tool_start',
  tool: 'shell',
  label: 'shell',
  body: 'git status --short',
  status: 'running',
  taskId: 'task-1',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:01Z',
};

const SHELL_DONE: AgentStreamEvent = {
  id: 'tool-2',
  kind: 'tool_end',
  tool: 'shell',
  label: 'shell',
  body: 'git status --short',
  status: 'completed',
  taskId: 'task-1',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:15Z',
};

// A trailing reply gives the turn its end time; a turn that ends on tool work alone has none.
const REPLY: AgentStreamEvent = {
  id: 'txt-1',
  kind: 'text',
  label: 'Assistant',
  body: 'Status checked.',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:15Z',
};

const SHELL_FAILED: AgentStreamEvent = {
  ...SHELL_DONE,
  id: 'tool-3',
  status: 'failed',
};

interface MountedConsole {
  readonly host: HTMLElement;
  readonly setEvents: (next: readonly AgentStreamEvent[]) => void;
  readonly setStreaming: (next: boolean) => void;
  readonly dispose: () => void;
}

/** Mounts the console with reactive events and streaming, so one tree can go live -> done. */
function mountConsole(
  initialEvents: readonly AgentStreamEvent[],
  streaming: boolean,
  sessionId?: string,
  turnActions?: TurnActions,
): MountedConsole {
  const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>(initialEvents);
  const [isStreaming, setStreaming] = createSignal(streaming);
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <AgentStreamConsole
          events={events()}
          streaming={isStreaming()}
          centeredLayout={true}
          modelLabel="claude-sonnet"
          sessionId={sessionId}
          turnActions={turnActions}
        />
      </AppProvider>
    ),
    host,
  );
  return {
    host,
    setEvents,
    setStreaming,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

/** Text a sighted user reads: screen-reader-only live regions repeat it, so they are dropped. */
function visibleText(host: HTMLElement): string {
  const clone = host.cloneNode(true) as HTMLElement;
  for (const node of clone.querySelectorAll('.sr-only')) {
    node.remove();
  }
  return clone.textContent ?? '';
}

function foldTrigger(host: HTMLElement): HTMLElement {
  const trigger = host.querySelector<HTMLElement>('[aria-expanded]');
  if (trigger === null) {
    throw new Error('work fold trigger not rendered');
  }
  return trigger;
}

/** Every expandable trigger in document order; collapsed folds have no nested ones. */
function foldTriggers(host: HTMLElement): HTMLElement[] {
  return [...host.querySelectorAll<HTMLElement>('[aria-expanded]')];
}

function documentOrder(host: HTMLElement): HTMLElement[] {
  return [...host.querySelectorAll<HTMLElement>('*')];
}

/** The innermost element holding a snippet, so its position marks where the text renders. */
function elementWith(host: HTMLElement, needle: string): HTMLElement {
  const order = documentOrder(host);
  for (let index = order.length - 1; index >= 0; index -= 1) {
    const candidate = order[index];
    if (candidate !== undefined && (candidate.textContent ?? '').includes(needle)) {
      return candidate;
    }
  }
  throw new Error(`no element contains ${needle}`);
}

/** Asserts document order, which is what a reader scrolls through. */
function expectBefore(host: HTMLElement, first: HTMLElement, second: HTMLElement): void {
  const order = documentOrder(host);
  expect(order.indexOf(first)).toBeLessThan(order.indexOf(second));
}

const TOOL_A_START: AgentStreamEvent = {
  id: 'tool-a-start',
  kind: 'tool_start',
  tool: 'shell',
  label: 'shell',
  body: 'git status --short',
  status: 'running',
  taskId: 'task-a',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:00Z',
};

const TOOL_A_DONE: AgentStreamEvent = {
  ...TOOL_A_START,
  id: 'tool-a-end',
  kind: 'tool_end',
  status: 'completed',
  timestamp: '2026-11-24T16:20:14Z',
};

const TOOL_B_START: AgentStreamEvent = {
  ...TOOL_A_START,
  id: 'tool-b-start',
  taskId: 'task-b',
  body: 'bun test',
  timestamp: '2026-11-24T16:20:20Z',
};

const TOOL_B_DONE: AgentStreamEvent = {
  ...TOOL_B_START,
  id: 'tool-b-end',
  kind: 'tool_end',
  status: 'completed',
  timestamp: '2026-11-24T16:20:26Z',
};

const TEXT_ONE: AgentStreamEvent = {
  id: 'txt-a',
  kind: 'text',
  label: 'Assistant',
  body: 'First reply.',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:15Z',
};

const TEXT_TWO: AgentStreamEvent = {
  id: 'txt-b',
  kind: 'text',
  label: 'Assistant',
  body: 'Second reply.',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:27Z',
};

describe('AssistantTurnParts interleaved work folds', () => {
  test('work and text render in the order the provider produced them, one fold per run', () => {
    const mounted = mountConsole(
      [TOOL_A_START, TOOL_A_DONE, TEXT_ONE, TOOL_B_START, TOOL_B_DONE, TEXT_TWO],
      false,
    );
    try {
      const folds = foldTriggers(mounted.host);
      expect(folds.length).toBe(2);
      const firstFold = folds[0];
      const secondFold = folds[1];
      if (firstFold === undefined || secondFold === undefined) {
        throw new Error('expected two work folds');
      }
      expect(firstFold.textContent).toContain('Worked for 14s');
      expect(secondFold.textContent).toContain('Worked for 6s');

      const firstText = elementWith(mounted.host, 'First reply.');
      const secondText = elementWith(mounted.host, 'Second reply.');
      expectBefore(mounted.host, firstFold, firstText);
      expectBefore(mounted.host, firstText, secondFold);
      expectBefore(mounted.host, secondFold, secondText);
    } finally {
      mounted.dispose();
    }
  });

  test('an output block settles the fold before it while the trailing fold keeps working', () => {
    const mounted = mountConsole([TOOL_A_START, TOOL_A_DONE, TEXT_ONE, TOOL_B_START], true);
    try {
      const folds = foldTriggers(mounted.host);
      expect(folds.length).toBe(2);
      expect(folds[0]?.textContent).toContain('Worked for 14s');
      expect(folds[0]?.textContent).not.toContain('Working');
      expect(folds[1]?.textContent).toContain('Working for');
      expect(folds[1]?.textContent).not.toContain('Worked');
      expect(visibleText(mounted.host)).toContain('First reply.');
    } finally {
      mounted.dispose();
    }
  });

  test('expanding one fold leaves the other collapsed', () => {
    const mounted = mountConsole([TOOL_A_START, TOOL_A_DONE, TEXT_ONE, TOOL_B_START], true);
    try {
      const [foldA, foldB] = foldTriggers(mounted.host);
      if (foldA === undefined || foldB === undefined) {
        throw new Error('expected two work folds');
      }
      foldA.click();
      expect(foldA.getAttribute('aria-expanded')).toBe('true');
      expect(foldB.getAttribute('aria-expanded')).toBe('false');
      expect(visibleText(mounted.host)).toContain('git status --short');
      expect(visibleText(mounted.host)).not.toContain('bun test');

      foldB.click();
      expect(foldB.getAttribute('aria-expanded')).toBe('true');
      expect(foldA.getAttribute('aria-expanded')).toBe('true');
    } finally {
      mounted.dispose();
    }
  });

  test('fold nodes stay mounted across live updates and the live to done transition', () => {
    const mounted = mountConsole([TOOL_A_START], true);
    try {
      const firstFold = foldTriggers(mounted.host)[0];
      if (firstFold === undefined) {
        throw new Error('expected a live work fold');
      }
      expect(firstFold.textContent).toContain('Working for');

      mounted.setEvents([TOOL_A_START, TOOL_A_DONE, TEXT_ONE, TOOL_B_START]);
      const liveFolds = foldTriggers(mounted.host);
      expect(liveFolds.length).toBe(2);
      expect(liveFolds[0]).toBe(firstFold);
      expect(liveFolds[0]?.textContent).toContain('Worked for 14s');
      expect(liveFolds[1]?.textContent).toContain('Working for');

      mounted.setStreaming(false);
      mounted.setEvents([TOOL_A_START, TOOL_A_DONE, TEXT_ONE, TOOL_B_START, TOOL_B_DONE, TEXT_TWO]);
      const doneFolds = foldTriggers(mounted.host);
      expect(doneFolds.length).toBe(2);
      expect(doneFolds[0]).toBe(firstFold);
      expect(doneFolds[1]).toBe(liveFolds[1]);
      expect(doneFolds[0]?.textContent).toContain('Worked for 14s');
      expect(doneFolds[1]?.textContent).toContain('Worked for 6s');
    } finally {
      mounted.dispose();
    }
  });

  test('a live turn still streaming after an output block ticks, and the line goes when done', () => {
    const mounted = mountConsole([TOOL_A_START, TOOL_A_DONE, TEXT_ONE], true);
    try {
      const liveFolds = foldTriggers(mounted.host);
      expect(liveFolds.length).toBe(2);
      expect(liveFolds[0]?.textContent).toContain('Worked for 14s');
      const timer = liveFolds[1];
      expect(timer?.textContent).toContain('Working for');
      timer?.click();
      expect(timer?.getAttribute('aria-expanded')).toBe('false');

      mounted.setStreaming(false);
      const doneFolds = foldTriggers(mounted.host);
      expect(doneFolds.length).toBe(1);
      expect(doneFolds[0]?.textContent).toContain('Worked for 14s');
      expect(mounted.host.textContent).not.toContain('Working for');
      expect(visibleText(mounted.host)).toContain('First reply.');
    } finally {
      mounted.dispose();
    }
  });
});

describe('AssistantTurnParts work fold', () => {
  test('a live turn starts collapsed to one line with the latest activity, and expands on click', () => {
    const mounted = mountConsole([SHELL_START], true);
    try {
      const trigger = foldTrigger(mounted.host);
      expect(trigger.getAttribute('aria-expanded')).toBe('false');
      expect(trigger.textContent).toContain('Working for');
      expect(trigger.textContent).toContain('shell');
      expect(mounted.host.textContent).not.toContain('git status --short');
      expect(mounted.host.querySelector('[data-testid="turn-live-indicator"]')).toBeNull();

      // The screen-reader region carries the activity but not the ticking seconds.
      const live = mounted.host.querySelector<HTMLElement>('.sr-only[role="status"]');
      expect(live?.getAttribute('aria-live')).toBe('polite');
      expect(live?.textContent).toBe('Working · shell');

      trigger.click();
      expect(foldTrigger(mounted.host).getAttribute('aria-expanded')).toBe('true');
      expect(mounted.host.textContent).toContain('git status --short');
    } finally {
      mounted.dispose();
    }
  });

  test('completion relabels the same fold in place and keeps it collapsed', () => {
    const mounted = mountConsole([SHELL_START], true);
    try {
      const before = foldTrigger(mounted.host);
      expect(before.textContent).toContain('Working for');

      mounted.setEvents([SHELL_START, SHELL_DONE, REPLY]);
      mounted.setStreaming(false);

      const after = foldTrigger(mounted.host);
      expect(after).toBe(before);
      expect(after.textContent).toContain('Worked for 14s');
      expect(after.textContent).not.toContain('Working');
      expect(after.getAttribute('aria-expanded')).toBe('false');
      expect(mounted.host.textContent).not.toContain('git status --short');
      expect(visibleText(mounted.host)).toContain('Status checked.');
    } finally {
      mounted.dispose();
    }
  });

  test('a fold the user expanded while live stays expanded after completion', () => {
    const mounted = mountConsole([SHELL_START], true);
    try {
      foldTrigger(mounted.host).click();
      expect(foldTrigger(mounted.host).getAttribute('aria-expanded')).toBe('true');

      mounted.setEvents([SHELL_START, SHELL_DONE, REPLY]);
      mounted.setStreaming(false);

      expect(foldTrigger(mounted.host).getAttribute('aria-expanded')).toBe('true');
      expect(foldTrigger(mounted.host).textContent).toContain('Worked for');
      expect(mounted.host.textContent).toContain('git status --short');
    } finally {
      mounted.dispose();
    }
  });

  test('a failed step keeps the fold collapsed, shows a failure count, and expands on click', () => {
    const live = mountConsole([SHELL_FAILED], true);
    try {
      expect(foldTrigger(live.host).getAttribute('aria-expanded')).toBe('false');
      expect(foldTrigger(live.host).textContent).toContain('1 failed');
      expect(visibleText(live.host)).not.toContain('git status --short');
      foldTrigger(live.host).click();
      expect(foldTrigger(live.host).getAttribute('aria-expanded')).toBe('true');
      expect(visibleText(live.host)).toContain('git status --short');
    } finally {
      live.dispose();
    }

    const done = mountConsole([SHELL_START, SHELL_FAILED], false);
    try {
      expect(foldTrigger(done.host).getAttribute('aria-expanded')).toBe('false');
      expect(foldTrigger(done.host).textContent).toContain('1 failed');
      foldTrigger(done.host).click();
      expect(foldTrigger(done.host).getAttribute('aria-expanded')).toBe('true');
      expect(visibleText(done.host)).toContain('git status --short');
    } finally {
      done.dispose();
    }
  });

  test('a live collapsed fold surfaces running script and subagent badges without spinners', () => {
    const runningSubagent: AgentStreamEvent = {
      id: 'sub-1',
      taskId: 'sub-1',
      kind: 'tool_start',
      tool: 'subagent_run',
      agent: 'builder',
      label: 'Build UI card',
      body: '',
      status: 'running',
      role: 'assistant',
      timestamp: '2026-11-24T16:20:02Z',
    };
    const mounted = mountConsole([SHELL_START, runningSubagent], true);
    try {
      const trigger = foldTrigger(mounted.host);
      expect(trigger.getAttribute('aria-expanded')).toBe('false');
      expect(trigger.textContent).toContain('1 script');
      expect(trigger.textContent).toContain('1 subagent');
      expect(mounted.host.querySelectorAll('.animate-spin').length).toBe(0);
    } finally {
      mounted.dispose();
    }
  });

  test('a live text-only turn shows a non-expandable timer line, which disappears when done', () => {
    const streamingText: AgentStreamEvent = {
      id: 'txt-live',
      kind: 'text',
      label: 'Assistant',
      body: 'Let me check that.',
      role: 'assistant',
      timestamp: '2026-11-24T16:20:00Z',
    };
    const mounted = mountConsole([streamingText], true);
    try {
      const live = foldTrigger(mounted.host);
      expect(live.textContent).toContain('Working for');
      live.click();
      expect(foldTrigger(mounted.host).getAttribute('aria-expanded')).toBe('false');
      expect(visibleText(mounted.host)).toContain('Let me check that.');

      mounted.setStreaming(false);

      expect(mounted.host.querySelector('[aria-expanded]')).toBeNull();
      expect(mounted.host.textContent).not.toContain('Worked for');
      expect(mounted.host.textContent).not.toContain('Working for');
      expect(visibleText(mounted.host)).toContain('Let me check that.');
    } finally {
      mounted.dispose();
    }
  });

  test('a turn that ends on tool work reports its duration from the merged end event', () => {
    const start: AgentStreamEvent = { ...SHELL_START, timestamp: '2026-11-24T16:20:00Z' };
    const end: AgentStreamEvent = { ...SHELL_DONE, timestamp: '2026-11-24T16:20:14Z' };
    const mounted = mountConsole([start, end], false);
    try {
      expect(foldTrigger(mounted.host).textContent).toContain('Worked for 14s');
    } finally {
      mounted.dispose();
    }
  });

  test('an error step stays collapsed with a failure count, and its text shows on expand', () => {
    const error: AgentStreamEvent = {
      id: 'err-1',
      kind: 'error',
      label: 'Error',
      body: 'Provider request failed: rate limited',
      role: 'assistant',
      timestamp: '2026-11-24T16:20:03Z',
    };
    const mounted = mountConsole([SHELL_START, error], true);
    try {
      // The error becomes a failed step inside the fold: collapsed, with only the count visible.
      expect(foldTrigger(mounted.host).getAttribute('aria-expanded')).toBe('false');
      expect(foldTrigger(mounted.host).textContent).toContain('1 failed');
      expect(visibleText(mounted.host)).not.toContain('Provider request failed: rate limited');
      foldTrigger(mounted.host).click();
      expect(visibleText(mounted.host)).toContain('Provider request failed: rate limited');
    } finally {
      mounted.dispose();
    }
  });
});

const RENDER_REF = { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 } as const;

// What the backend records now: the tool input summary is the title, never the document.
const RENDER_START: AgentStreamEvent = {
  id: 'render-start',
  kind: 'tool_start',
  tool: 'fabrik_chat_render_html',
  label: 'Issue status mix',
  body: 'Issue status mix',
  status: 'running',
  taskId: 'task-render',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:01Z',
};

const RENDER_DONE: AgentStreamEvent = {
  ...RENDER_START,
  id: 'render-end',
  kind: 'tool_end',
  status: 'completed',
  body: '',
  timestamp: '2026-11-24T16:20:02Z',
};

const RENDER_EVENT: AgentStreamEvent = {
  id: 'render-part',
  kind: 'html_render',
  label: 'Issue status mix',
  body: '',
  htmlRender: RENDER_REF,
  role: 'assistant',
  timestamp: '2026-11-24T16:20:02Z',
};

const RENDER_REPLY: AgentStreamEvent = {
  id: 'render-text',
  kind: 'text',
  label: 'Assistant',
  body: 'Here is the status mix.',
  role: 'assistant',
  timestamp: '2026-11-24T16:20:03Z',
};

function renderFixture(overrides: Partial<CanvasChatHTMLRender> = {}): CanvasChatHTMLRender {
  return {
    id: 'hr_0123456789ab',
    session_id: 'cas-render',
    turn_id: '',
    title: 'Issue status mix',
    html: '<p>chart</p>',
    created_at: '2026-12-14T10:00:00Z',
    height: 280,
    ...overrides,
  };
}

function spyOnHtmlRenderRead(titles: Readonly<Record<string, string>> = {}): {
  readonly calls: string[];
} {
  const calls: string[] = [];
  const spy = spyOn(canvasChatHTMLRendersApi, 'chatReadHtmlRender').mockImplementation(
    (sessionId, renderId) => {
      calls.push(`${sessionId}:${renderId}`);
      return okAsync(
        renderFixture({
          session_id: sessionId,
          id: renderId,
          title: titles[renderId] ?? 'Issue status mix',
        }),
      );
    },
  );
  spies.push(spy);
  return { calls };
}

async function waitForFrame(host: HTMLElement, timeoutMs = 3000): Promise<HTMLIFrameElement> {
  const started = Date.now();
  for (;;) {
    const frame = host.querySelector<HTMLIFrameElement>('iframe');
    if (frame !== null) {
      return frame;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the inline frame');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

async function waitForText(host: HTMLElement, text: string, timeoutMs = 3000): Promise<void> {
  const started = Date.now();
  for (;;) {
    if ((host.textContent ?? '').includes(text)) {
      return;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error(`Timed out waiting for text: ${text}`);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

/** A turn hydrated from stored `activity_json`, exactly as a reload reads it. */
const PERSISTED_ACTIVITY = JSON.stringify([
  {
    kind: 'tool_start',
    tool: 'fabrik_chat_render_html',
    title: 'Issue status mix',
    status: 'running',
    detail: 'Issue status mix',
    ts: Date.parse('2026-12-14T10:00:01.000Z'),
  },
  {
    kind: 'tool_end',
    tool: 'fabrik_chat_render_html',
    title: 'Issue status mix',
    status: 'completed',
    detail: '',
    ts: Date.parse('2026-12-14T10:00:02.000Z'),
  },
  {
    kind: 'html_render',
    html_render: RENDER_REF,
    ts: Date.parse('2026-12-14T10:00:02.000Z'),
  },
]);

function hydratedEvents(): readonly AgentStreamEvent[] {
  return toStreamEvents(
    {
      id: 'ccm-render',
      session_id: 'cas-render',
      role: 'assistant',
      body: 'Here is the status mix.',
      patch_json: null,
      activity_json: PERSISTED_ACTIVITY,
      attachments_json: null,
      created_at: '2026-12-14T10:00:00Z',
    },
    0,
  );
}

describe('AssistantTurnParts inline HTML renders', () => {
  test('renders frames from persisted html_render activity, above the final reply', async () => {
    const read = spyOnHtmlRenderRead();
    const mounted = mountConsole(hydratedEvents(), false, 'cas-render');
    try {
      const frame = await waitForFrame(mounted.host);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expectBefore(mounted.host, frame, elementWith(mounted.host, 'Here is the status mix.'));
      expect(read.calls).toEqual(['cas-render:hr_0123456789ab']);
    } finally {
      mounted.dispose();
    }
  });

  test('live html_render event mounts the frame mid-turn, before the reply arrives', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole([RENDER_START, RENDER_DONE], true, 'cas-render');
    try {
      expect(mounted.host.querySelector('iframe')).toBeNull();

      mounted.setEvents([RENDER_START, RENDER_DONE, RENDER_EVENT]);
      const frame = await waitForFrame(mounted.host);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');

      mounted.setEvents([RENDER_START, RENDER_DONE, RENDER_EVENT, RENDER_REPLY]);
      mounted.setStreaming(false);
      const reply = elementWith(mounted.host, 'Here is the status mix.');
      expectBefore(mounted.host, mounted.host.querySelector('iframe') ?? frame, reply);
      expect(mounted.host.querySelectorAll('iframe')).toHaveLength(1);
    } finally {
      mounted.dispose();
    }
  });

  test('the render tool step shows a title note instead of its input', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole(
      [RENDER_START, RENDER_DONE, RENDER_EVENT, RENDER_REPLY],
      false,
      'cas-render',
    );
    try {
      await waitForFrame(mounted.host);
      foldTrigger(mounted.host).click();
      const expanded = visibleText(mounted.host);
      expect(expanded).toContain('Rendered');
      expect(expanded).toContain('Issue status mix');
      expect(expanded).not.toContain('fabrik_html_render');
    } finally {
      mounted.dispose();
    }
  });

  test('a step that still carries the document never prints it', async () => {
    spyOnHtmlRenderRead();
    const rawHtml = '<style>body{margin:0}</style><p>chart</p>';
    const mounted = mountConsole(
      [
        { ...RENDER_START, body: rawHtml },
        { ...RENDER_DONE, body: rawHtml },
        RENDER_EVENT,
        RENDER_REPLY,
      ],
      false,
      'cas-render',
    );
    try {
      await waitForFrame(mounted.host);
      foldTrigger(mounted.host).click();
      expect(visibleText(mounted.host)).toContain('Rendered');
      expect(visibleText(mounted.host)).not.toContain('<style>');
      expect(visibleText(mounted.host)).not.toContain('margin:0');
    } finally {
      mounted.dispose();
    }
  });

  test('a turn with no reply text still shows its page at the end of the turn', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole(
      [RENDER_START, RENDER_DONE, RENDER_EVENT],
      false,
      'cas-render-end',
    );
    try {
      const frame = await waitForFrame(mounted.host);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expect(mounted.host.querySelector('[aria-expanded]')).not.toBeNull();
    } finally {
      mounted.dispose();
    }
  });

  test('two pages of one turn render in order', async () => {
    const second = { id: 'hr_987654321abc', title: 'Second page', height: 400 };
    spyOnHtmlRenderRead({ hr_987654321abc: 'Second page' });
    const mounted = mountConsole(
      [
        RENDER_START,
        RENDER_DONE,
        RENDER_EVENT,
        { ...RENDER_START, id: 'render2-start', taskId: 'task-render-2', label: 'Second page' },
        { ...RENDER_DONE, id: 'render2-end', taskId: 'task-render-2', label: 'Second page' },
        { ...RENDER_EVENT, id: 'render2-part', label: 'Second page', htmlRender: second },
        RENDER_REPLY,
      ],
      false,
      'cas-render',
    );
    try {
      const started = Date.now();
      while (mounted.host.querySelectorAll('iframe').length < 2) {
        if (Date.now() - started > 3000) {
          throw new Error('Timed out waiting for both frames');
        }
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
      const titles = [...mounted.host.querySelectorAll('iframe')].map((frame) =>
        frame.getAttribute('title'),
      );
      expect(titles).toEqual(['Issue status mix', 'Second page']);
    } finally {
      mounted.dispose();
    }
  });

  test('a console without a session keeps the page out of the turn', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole([RENDER_START, RENDER_DONE, RENDER_EVENT, RENDER_REPLY], false);
    try {
      await new Promise((resolve) => setTimeout(resolve, 30));
      expect(mounted.host.querySelector('iframe')).toBeNull();
    } finally {
      mounted.dispose();
    }
  });
});

describe('AssistantTurnParts footer action alignment', () => {
  const FOOTER_SPACING = ['h-auto', 'gap-1.5', 'px-1.5', 'py-1', 'text-meta'] as const;

  test('Copy shares Retry and Fork spacing with no vertical margin offset', () => {
    const actions: TurnActions = {
      onEdit: () => {},
      onRewind: () => {},
      onRetry: () => {},
      onFork: () => {},
    };
    const userEvent: AgentStreamEvent = {
      id: 'user-align',
      kind: 'text',
      label: 'You',
      body: 'Check status.',
      role: 'user',
      messageId: 'm-align',
      timestamp: '2026-11-24T16:20:00Z',
    };
    const mounted = mountConsole([userEvent, REPLY], false, undefined, actions);
    try {
      const copy = mounted.host.querySelector<HTMLButtonElement>(
        'button[aria-label="Copy response"]',
      );
      if (copy === null) {
        throw new Error('Copy footer button not rendered');
      }
      let footer: HTMLElement | null = copy.parentElement;
      while (footer !== null && footer.querySelector('button[aria-label="Retry turn"]') === null) {
        footer = footer.parentElement;
      }
      if (footer === null) {
        throw new Error('Assistant footer action row not found');
      }
      const retry = footer.querySelector<HTMLButtonElement>('button[aria-label="Retry turn"]');
      const fork = footer.querySelector<HTMLButtonElement>('button[aria-label="Fork from here"]');
      if (retry === null || fork === null) {
        throw new Error('Retry or Fork footer button not rendered');
      }

      for (const button of [copy, retry, fork]) {
        const tokens = (button.getAttribute('class') ?? '').split(/\s+/);
        for (const spacing of FOOTER_SPACING) {
          expect(tokens).toContain(spacing);
        }
      }

      const copyTokens = (copy.getAttribute('class') ?? '').split(/\s+/);
      expect(copyTokens).not.toContain('mt-2');
      expect(copyTokens.filter((token): boolean => /^-?m[tyb]-/u.test(token))).toEqual([]);
      expect(copy.getAttribute('class')).toBe(retry.getAttribute('class'));
      expect(fork.getAttribute('class')).toBe(retry.getAttribute('class'));
    } finally {
      mounted.dispose();
    }
  });
});

describe('AssistantTurnParts inline HTML render churn', () => {
  test('a streamed delta keeps the mounted frame instead of reloading it', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole(
      [RENDER_START, RENDER_DONE, RENDER_EVENT, { ...RENDER_REPLY }],
      false,
      'cas-render',
    );
    try {
      const frame = await waitForFrame(mounted.host);
      mounted.setEvents([
        RENDER_START,
        RENDER_DONE,
        RENDER_EVENT,
        { ...RENDER_REPLY, body: 'Here is the status mix, per status.' },
      ]);
      expect(mounted.host.querySelector('iframe')).toBe(frame);
    } finally {
      mounted.dispose();
    }
  });

  test('keeps the same iframe node when reply text arrives mid-turn', async () => {
    spyOnHtmlRenderRead();
    const mounted = mountConsole(
      [RENDER_START, RENDER_DONE, RENDER_EVENT],
      true,
      'cas-render-slot',
    );
    try {
      const frame = await waitForFrame(mounted.host);
      mounted.setEvents([RENDER_START, RENDER_DONE, RENDER_EVENT, RENDER_REPLY]);
      mounted.setStreaming(false);
      await waitForText(mounted.host, 'Here is the status mix.');
      const reply = elementWith(mounted.host, 'Here is the status mix.');
      const frames = mounted.host.querySelectorAll('iframe');
      expect(frames).toHaveLength(1);
      expect(frames[0]).toBe(frame);
      expectBefore(mounted.host, frame, reply);
    } finally {
      mounted.dispose();
    }
  });
});
