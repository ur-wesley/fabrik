import { describe, expect, it } from 'bun:test';
import type { CanvasChatAgentId } from '../../types/canvas';
import { createBuildHereHandoff, type BuildHereOutcome } from './chat-build-handoff';

interface Probe {
  readonly run: (fromComposer: boolean) => Promise<BuildHereOutcome>;
  readonly sent: { readonly text: string; readonly fromComposer: boolean }[];
  readonly switched: CanvasChatAgentId[];
  readonly agent: () => CanvasChatAgentId;
  readonly setSessionId: (next: string) => void;
}

function probe(init: {
  readonly agent?: CanvasChatAgentId;
  readonly sessionId?: string | null;
  readonly onSwitch?: () => void;
  readonly getScope?: () => string;
  readonly sendGate?: () => Promise<void>;
}): Probe {
  let agent = init.agent ?? 'architect';
  let sessionId = init.sessionId === undefined ? 'session-1' : init.sessionId;
  const sent: { readonly text: string; readonly fromComposer: boolean }[] = [];
  const switched: CanvasChatAgentId[] = [];
  const run = createBuildHereHandoff({
    getSessionId: () => sessionId,
    getBoardId: () => 'board-1',
    getAgent: () => agent,
    getScope: init.getScope,
    switchAgent: async (next) => {
      switched.push(next);
      init.onSwitch?.();
      agent = next;
    },
    send: async (text, fromComposer) => {
      if (init.sendGate !== undefined) {
        await init.sendGate();
      }
      sent.push({ text, fromComposer });
    },
    prompt: 'Implement the approved plan above.',
  });
  return {
    run,
    sent,
    switched,
    agent: () => agent,
    setSessionId: (next) => {
      sessionId = next;
    },
  };
}

describe('explicit Build handoff', () => {
  it('does not send after the pane is disposed during an agent switch', async () => {
    const controller = new AbortController();
    const sent: string[] = [];
    const run = createBuildHereHandoff({
      getSessionId: () => 's1',
      getBoardId: () => 'b1',
      getAgent: () => 'build',
      switchAgent: async () => {
        controller.abort();
      },
      send: async (text) => {
        sent.push(text);
      },
      prompt: 'Implement the approved plan.',
    });
    expect(await run(false, controller.signal)).toBe('stale');
    expect(sent).toEqual([]);
  });

  it('switches to Build and sends the build prompt once', async () => {
    const p = probe({});
    expect(await p.run(true)).toBe('sent');
    expect(p.switched).toEqual(['build']);
    expect(p.sent).toEqual([{ text: 'Implement the approved plan above.', fromComposer: true }]);
  });

  it('runs one handoff at a time so a duplicate click cannot send twice', async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const p = probe({ sendGate: () => gate });
    const first = p.run(false);
    expect(await p.run(false)).toBe('busy');
    release();
    expect(await first).toBe('sent');
    expect(p.sent).toHaveLength(1);
  });

  it('keeps the turn unsent when the thread changed during the switch', async () => {
    const p = probe({ onSwitch: () => p.setSessionId('session-2') });
    expect(await p.run(false)).toBe('stale');
    expect(p.sent).toEqual([]);
  });

  it('cancels the handoff when a new reply supersedes the approved plan', async () => {
    let scope = 'reply 1';
    const p = probe({
      getScope: () => scope,
      onSwitch: () => {
        scope = 'reply 2';
      },
    });
    expect(await p.run(false)).toBe('stale');
    expect(p.sent).toEqual([]);
  });

  it('keeps the turn unsent when the switch failed and left the previous agent', async () => {
    const sent: string[] = [];
    const run = createBuildHereHandoff({
      getSessionId: () => 'session-1',
      getBoardId: () => 'board-1',
      getAgent: () => 'discuss',
      // Mirrors useChatPaneActions: a failed SetAgent restores the previous agent.
      switchAgent: async () => undefined,
      send: async (text) => {
        sent.push(text);
      },
      prompt: 'Implement the approved plan above.',
    });
    expect(await run(false)).toBe('stale');
    expect(sent).toEqual([]);
  });
});
