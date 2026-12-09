import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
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
});
