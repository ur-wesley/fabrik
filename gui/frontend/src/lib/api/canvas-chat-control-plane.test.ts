import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { api } from './index';
import { ChatService } from './services.gen';

const spies: { mockRestore: () => void }[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
});

/** Breaks the backend so the call falls back to the inert mock, like remote/test mode. */
function breakBackend(method: keyof typeof ChatService): void {
  spies.push(spyOn(ChatService, method).mockRejectedValue(new Error('no backend in unit test')));
}

describe('canvas chat control-plane api', () => {
  test('toggles auto-continue and reports worktree state', async () => {
    breakBackend('SetAutoContinue');
    const auto = await api.setChatAutoContinue('cb-1', 'cas-1', true);
    expect(auto.isOk()).toBe(true);

    breakBackend('CreateWorktree');
    const created = await api.createChatWorktree('cb-1', 'cas-1', 'thread');
    expect(created.isOk()).toBe(true);
    if (created.isOk()) {
      expect(created.value.branch).toContain('thread');
    }

    breakBackend('GetWorktreeStatus');
    const status = await api.getChatWorktreeStatus('cb-1', 'cas-1');
    expect(status.isOk()).toBe(true);
    if (status.isOk()) {
      expect(typeof status.value.dirty).toBe('boolean');
    }

    breakBackend('RemoveWorktree');
    expect((await api.removeChatWorktree('cb-1', 'cas-1', false)).isOk()).toBe(true);
  });

  test('ships commits, pushes, PRs and merges through the mock', async () => {
    breakBackend('ShipCapabilities');
    const caps = await api.getChatShipCapabilities('cb-1', 'cas-1');
    expect(caps.isOk()).toBe(true);

    breakBackend('ShipCommit');
    const commit = await api.shipChatCommit('cb-1', 'cas-1', 'ship it', true);
    expect(commit.isOk()).toBe(true);
    if (commit.isOk()) {
      expect(commit.value.commit_sha).toBe('mock-sha');
    }

    breakBackend('ShipPush');
    const push = await api.shipChatPush('cb-1', 'cas-1', true);
    expect(push.isOk()).toBe(true);

    breakBackend('ShipCreatePR');
    const pr = await api.shipChatCreatePR({
      boardID: 'cb-1',
      sessionID: 'cas-1',
      title: 'Ship thread work',
      body: '',
      base: 'main',
      draft: false,
    });
    expect(pr.isOk()).toBe(true);
    if (pr.isOk()) {
      expect(pr.value.url).not.toBe('');
    }

    breakBackend('ShipMergeWorktree');
    const merge = await api.shipChatMergeWorktree('cb-1', 'cas-1', true);
    expect(merge.isOk()).toBe(true);
  });

  test('spawns, lists, reads and cancels delegates', async () => {
    breakBackend('StartDelegate');
    const started = await api.startChatDelegate({
      board_id: 'cb-1',
      parent_session_id: 'cas-1',
      task: 'write tests',
      agent: 'build',
    });
    expect(started.isOk()).toBe(true);
    if (started.isOk()) {
      expect(started.value.parent_session_id).toBe('cas-1');
      expect(started.value.status).toBe('running');
    }

    breakBackend('ListDelegates');
    const listed = await api.listChatDelegates('cb-1', 'cas-1');
    expect(listed.isOk()).toBe(true);

    breakBackend('GetDelegate');
    const fetched = await api.getChatDelegate('cb-1', 'task-1');
    expect(fetched.isOk()).toBe(true);

    breakBackend('ReadDelegateTranscript');
    const transcript = await api.readChatDelegateTranscript('cb-1', 'task-1', 10);
    expect(transcript.isOk()).toBe(true);

    breakBackend('CancelDelegate');
    expect((await api.cancelChatDelegate('cb-1', 'task-1')).isOk()).toBe(true);
  });

  test('lists and replies to forwarded prompts', async () => {
    breakBackend('ListForwardedPrompts');
    const listed = await api.listChatForwardedPrompts('cb-1', 'cas-1');
    expect(listed.isOk()).toBe(true);

    breakBackend('ReplyForwardedQuestion');
    expect((await api.replyChatForwardedQuestion('cb-1', 'cas-1', 'q-1', [['yes']])).isOk()).toBe(
      true,
    );

    breakBackend('ReplyForwardedPermission');
    expect((await api.replyChatForwardedPermission('cb-1', 'cas-1', 'p-1', 'once')).isOk()).toBe(
      true,
    );
  });
});
