import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { Events } from '@wailsio/runtime';
import { api } from '../../lib/api';
import { CANVAS_EVENT_CHAT_CONTINUATION } from '../../types/canvas';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { ForwardedPrompt } from '../../types/canvas';
import { ChatCockpitStrip, toForwardedAnswers } from './chat-cockpit-strip';

function patchEvent(): AgentStreamEvent {
  return {
    id: 'patch-1',
    kind: 'patch',
    label: 'Create feature card',
    body: 'feature: Demo',
    rawPatchJSON: '{"op":"create"}',
    patchOp: 'create',
  };
}

function forwardedQuestion(): ForwardedPrompt {
  return {
    board_id: 'board-1',
    origin_session_id: 'session-1',
    source_kind: 'delegate',
    source_id: 'ab12cd34ef56',
    kind: 'question',
    request_id: 'req-1',
    created_at: '2026-12-06T10:00:00Z',
    question: {
      id: 'q-1',
      title: 'Which scope should the child build?',
      fields: [{ key: 'scope', type: 'string', title: 'Scope', required: true }],
    },
  };
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function finishCollapseAnimation(host: HTMLElement): void {
  const body = host.querySelector('[data-testid="living-plan-body"]');
  if (body !== null && body.hasAttribute('data-closed')) {
    const ev = new Event('animationend');
    Object.defineProperty(ev, 'animationName', { value: '' });
    body.dispatchEvent(ev);
  }
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('ChatCockpitStrip', () => {
  test('renders the draft plan card and forwards build callbacks', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId="session-1"
          events={[patchEvent()]}
          appliedPatchIds={new Set()}
          onBuildInNewChat={() => {
            calls.push('build-new');
          }}
          onBuildHere={() => {
            calls.push('build-here');
          }}
          onSyncToCanvas={() => {
            calls.push('canvas');
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      expect(host.querySelector('[data-testid="living-plan-card"]')).not.toBeNull();
      expect(host.textContent ?? '').toContain('Create feature card');
      const buttons = [...host.querySelectorAll('button')];
      const byLabel = (label: string): HTMLButtonElement => {
        const found = buttons.find((button) => (button.textContent ?? '').includes(label));
        expect(found).not.toBeUndefined();
        return found as HTMLButtonElement;
      };
      byLabel('Build in new chat').click();
      byLabel('Build here').click();
      byLabel('Sync to Canvas').click();
      expect(calls).toEqual(['build-new', 'build-here', 'canvas']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders forwarded prompts with a source badge and dismisses via reply', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const listSpy = spyOn(api, 'listChatForwardedPrompts').mockImplementation(() =>
      okAsync([forwardedQuestion()]),
    );
    const replyCalls: { requestId: string; answers: (string[] | null)[] | null }[] = [];
    const replySpy = spyOn(api, 'replyChatForwardedQuestion').mockImplementation(
      (_bid, _sid, requestId, answers) => {
        replyCalls.push({ requestId, answers });
        return okAsync(undefined);
      },
    );
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId="session-1"
          events={[]}
          appliedPatchIds={new Set()}
        />
      ),
      host,
    );
    try {
      await flush();
      expect(host.textContent ?? '').toContain('Subagent ab12cd34');
      expect(host.textContent ?? '').toContain('Which scope should the child build?');
      const dismiss = [...host.querySelectorAll('button')].find((button) =>
        (button.textContent ?? '').includes('Dismiss'),
      );
      expect(dismiss).not.toBeUndefined();
      (dismiss as HTMLButtonElement).click();
      await flush();
      expect(replyCalls).toEqual([{ requestId: 'req-1', answers: null }]);
      expect(host.textContent ?? '').not.toContain('Subagent ab12cd34');
    } finally {
      dispose();
      host.remove();
      listSpy.mockRestore();
      replySpy.mockRestore();
    }
  });

  test('toForwardedAnswers maps record answers to ordered field arrays', () => {
    expect(
      toForwardedAnswers([{ key: 'scope' }, { key: 'tags' }, { key: 'missing' }], {
        scope: 'board',
        tags: ['a', 'b'],
      }),
    ).toEqual([['board'], ['a', 'b'], null]);
  });

  test('shows a Continue strip on the circuit-breaker event and resumes on click', async () => {
    const handlers = new Map<string, (payload: { data: unknown }) => void>();
    const eventsSpy = spyOn(Events, 'On').mockImplementation(((
      name: string,
      cb: (payload: { data: unknown }) => void,
    ) => {
      handlers.set(name, cb);
      return () => {
        handlers.delete(name);
      };
    }) as never);
    const resumeCalls: string[] = [];
    const resumeSpy = spyOn(api, 'canvasChatResumeAutoContinue').mockImplementation(
      (sid: string) => {
        resumeCalls.push(sid);
        return okAsync(undefined);
      },
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId="session-1"
          events={[]}
          appliedPatchIds={new Set()}
        />
      ),
      host,
    );
    try {
      await flush();
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).toBeNull();
      handlers.get(CANVAS_EVENT_CHAT_CONTINUATION)?.({
        data: { session_id: 'session-9', paused_reason: 'circuit_breaker' },
      });
      await flush();
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).toBeNull();
      handlers.get(CANVAS_EVENT_CHAT_CONTINUATION)?.({
        data: { session_id: 'session-1', paused_reason: 'circuit_breaker' },
      });
      await flush();
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).not.toBeNull();
      const cont = [...host.querySelectorAll('button')].find((button) =>
        (button.textContent ?? '').includes('Continue'),
      );
      expect(cont).not.toBeUndefined();
      (cont as HTMLButtonElement).click();
      await flush();
      expect(resumeCalls).toEqual(['session-1']);
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      eventsSpy.mockRestore();
      resumeSpy.mockRestore();
    }
  });

  test('keeps the Continue strip and toasts when resume fails', async () => {
    const handlers = new Map<string, (payload: { data: unknown }) => void>();
    const eventsSpy = spyOn(Events, 'On').mockImplementation(((
      name: string,
      cb: (payload: { data: unknown }) => void,
    ) => {
      handlers.set(name, cb);
      return () => {
        handlers.delete(name);
      };
    }) as never);
    const resumeSpy = spyOn(api, 'canvasChatResumeAutoContinue').mockImplementation(() =>
      errAsync(new Error('backend offline')),
    );
    const toastSpy = spyOn(toast, 'error').mockImplementation(() => '');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId="session-1"
          events={[]}
          appliedPatchIds={new Set()}
        />
      ),
      host,
    );
    try {
      await flush();
      handlers.get(CANVAS_EVENT_CHAT_CONTINUATION)?.({
        data: { session_id: 'session-1', paused_reason: 'circuit_breaker' },
      });
      await flush();
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).not.toBeNull();
      const cont = [...host.querySelectorAll('button')].find((button) =>
        (button.textContent ?? '').includes('Continue'),
      );
      expect(cont).not.toBeUndefined();
      (cont as HTMLButtonElement).click();
      await flush();
      expect(resumeSpy).toHaveBeenCalledTimes(1);
      expect(toastSpy).toHaveBeenCalledTimes(1);
      expect(host.querySelector('[data-testid="auto-continue-resume"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
      eventsSpy.mockRestore();
      resumeSpy.mockRestore();
      toastSpy.mockRestore();
    }
  });

  test('allows expanding, minimizing, and dismissing the Plan from chat card in architect mode', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const listSpy = spyOn(api, 'listChatForwardedPrompts').mockImplementation(() => okAsync([]));
    const planEvent: AgentStreamEvent = {
      id: 'md-1',
      kind: 'text',
      role: 'assistant',
      label: 'Assistant',
      body: '1. Audit layout\n2. Add toggle',
    };
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId="session-1"
          agent="architect"
          events={[planEvent]}
          appliedPatchIds={new Set()}
        />
      ),
      host,
    );
    try {
      await flush();
      // Markdown-derived "Plan from chat" starts minimized so it stays out of the way.
      const toggle = host.querySelector('[data-testid="living-plan-toggle"]');
      expect(toggle).not.toBeNull();
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent ?? '').toContain('Plan from chat');
      expect(host.textContent ?? '').toContain('0/2 done');
      expect(host.textContent ?? '').not.toContain('Audit layout');

      (toggle as HTMLButtonElement).click();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Audit layout');

      (toggle as HTMLButtonElement).click();
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      const closingBody = host.querySelector('[data-testid="living-plan-body"]');
      expect(closingBody === null || closingBody.hasAttribute('data-closed')).toBe(true);
      finishCollapseAnimation(host);

      expect(host.querySelector('[data-testid="living-plan-body"]')).toBeNull();
      expect(host.textContent ?? '').not.toContain('Audit layout');

      const dismiss = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss plan"]');
      expect(dismiss).not.toBeNull();
      dismiss?.click();
      expect(host.querySelector('[data-testid="living-plan-card"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      listSpy.mockRestore();
    }
  });

  test('isolates minimized plan state per session and persists across agent switches', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const listSpy = spyOn(api, 'listChatForwardedPrompts').mockImplementation(() => okAsync([]));
    const planEvent: AgentStreamEvent = {
      id: 'md-1',
      kind: 'text',
      role: 'assistant',
      label: 'Assistant',
      body: '1. Audit layout\n2. Add toggle',
    };
    const [sessionId, setSessionId] = createSignal('session-1');
    const [agent, setAgent] = createSignal('architect');
    const dispose = render(
      () => (
        <ChatCockpitStrip
          boardId="board-1"
          sessionId={sessionId()}
          agent={agent()}
          events={[planEvent]}
          appliedPatchIds={new Set()}
        />
      ),
      host,
    );
    try {
      await flush();
      const getToggle = (): HTMLButtonElement => {
        const el = host.querySelector('[data-testid="living-plan-toggle"]');
        expect(el).not.toBeNull();
        return el as HTMLButtonElement;
      };

      // Starts minimized; expand session-1 explicitly.
      expect(getToggle().getAttribute('aria-expanded')).toBe('false');
      getToggle().click();
      expect(getToggle().getAttribute('aria-expanded')).toBe('true');

      setAgent('discuss');
      await flush();
      expect(host.querySelector('[data-testid="living-plan-card"]')).toBeNull();

      setAgent('architect');
      await flush();
      expect(getToggle().getAttribute('aria-expanded')).toBe('true');

      // session-2 still defaults to minimized.
      setSessionId('session-2');
      await flush();
      expect(getToggle().getAttribute('aria-expanded')).toBe('false');

      // session-1 keeps its explicit expanded override.
      setSessionId('session-1');
      await flush();
      expect(getToggle().getAttribute('aria-expanded')).toBe('true');
    } finally {
      dispose();
      host.remove();
      listSpy.mockRestore();
    }
  });
});
