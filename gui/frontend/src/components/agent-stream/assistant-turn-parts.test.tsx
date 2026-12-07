import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { AgentStreamConsole, type AgentStreamEvent } from './agent-stream-console';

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
