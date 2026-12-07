import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import type { CanvasACPSession } from '../../types/canvas';
import { ChatThreadRow } from './chat-thread-row';
import type { ChatThreadItem } from './chats-types';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  dispose = undefined;
  host = undefined;
});

function makeItem(): ChatThreadItem {
  const session: CanvasACPSession = {
    id: 's-1',
    board_id: 'b-1',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: 'Thread Alpha',
    message_count: 2,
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
  return {
    session,
    boardId: 'b-1',
    boardTitle: 'Main',
    projectId: 'p-1',
    projectTitle: 'Fabrik',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: false,
  };
}

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

describe('ChatThreadRow context menu', () => {
  test('right-click dismisses hover preview and runs Pin, Stop, and destructive gate actions', async () => {
    const calls: string[] = [];
    const item = makeItem();
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <AppProvider>
          <ul>
            <ChatThreadRow
              item={item}
              activity={{
                sessions: { 's-1': { working: true, pendingPromptIds: [], error: null } },
              }}
              active={false}
              pinned={false}
              confirmingDelete={false}
              editing={false}
              renameDraft=""
              nowMs={Date.parse('2026-11-29T12:00:00Z')}
              canStop={true}
              onArmHover={() => calls.push('arm-hover')}
              onDismissHover={() => calls.push('dismiss-hover')}
              onSelect={(b, s) => calls.push(`select:${b}:${s}`)}
              onStop={(s) => calls.push(`stop:${s}`)}
              onTogglePin={(s) => calls.push(`pin:${s}`)}
              onStartRename={(it) => calls.push(`rename:${it.session.id}`)}
              onRenameDraftChange={() => {}}
              onCommitRename={() => {}}
              onCancelRename={() => {}}
              onArchive={(s, next) => calls.push(`archive:${s}:${next}`)}
              onArmDelete={(s) => calls.push(`arm-delete:${s}`)}
              onClearDelete={() => calls.push('clear-delete')}
              onConfirmDelete={(s) => calls.push(`confirm-delete:${s}`)}
            />
          </ul>
        </AppProvider>
      ),
      host,
    );

    const row = host.querySelector('li');
    expect(row).not.toBeNull();
    row?.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }),
    );
    await flushUi();

    expect(calls).toContain('dismiss-hover');
    const items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      'Open Thread',
      'Pin',
      'Rename',
      'Stop',
      'Archive',
      'Delete',
    ]);

    const deleteItem = items.find((el) => el.textContent?.trim() === 'Delete');
    expect(deleteItem).toBeDefined();
    deleteItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toContain('arm-delete:s-1');
    expect(calls).not.toContain('confirm-delete:s-1');
  });
});
