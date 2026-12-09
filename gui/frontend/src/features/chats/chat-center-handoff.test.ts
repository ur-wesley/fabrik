import { describe, expect, it } from 'bun:test';
import type { CanvasChatAgentId } from '../../types/canvas';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { createChatHandoff } from './chat-center-handoff';
import { slashSubmitDecision } from './slash-commands';

interface HandoffProbe {
  readonly handoff: ReturnType<typeof createChatHandoff>;
  readonly setAgentId: (next: CanvasChatAgentId) => void;
  readonly switched: CanvasChatAgentId[];
  readonly sent: string[];
  readonly steps: BuildFlowActionName[];
}

function probe(initial: CanvasChatAgentId): HandoffProbe {
  let current = initial;
  const switched: CanvasChatAgentId[] = [];
  const sent: string[] = [];
  const steps: BuildFlowActionName[] = [];
  const handoff = createChatHandoff({
    getAgent: () => current,
    setAgent: (next) => {
      current = next;
    },
    getSessionId: () => 'session-1',
    handleAgentChange: (next) => {
      switched.push(next);
      current = next;
      return Promise.resolve();
    },
    sendMessage: (prompt) => {
      sent.push(prompt);
      return Promise.resolve();
    },
    runBuildStep: (name) => {
      steps.push(name);
    },
  });
  return {
    handoff,
    setAgentId: (next) => {
      current = next;
    },
    switched,
    sent,
    steps,
  };
}

describe('createChatHandoff build stays on build', () => {
  it('keeps build on the legacy ship flow command', async () => {
    const q = probe('build');
    await q.handoff.runSlashDecision(slashSubmitDecision('/ship'), '/ship');
    expect(q.switched).toEqual([]);
    expect(q.steps).toEqual(['archive_tree']);
  });

  it('switches build to plan/discuss and sends text', async () => {
    for (const [text, agent] of [
      ['/plan dark mode toggle', 'architect'],
      ['/discuss caching trade-offs', 'discuss'],
      ['/build do this', 'build'],
    ] as const) {
      const p = probe('build');
      const decision = slashSubmitDecision(text);
      expect(decision.kind).toBe('agent');
      await p.handoff.runSlashDecision(decision, text);
      if (agent === 'build') {
        expect(p.switched).toEqual([]);
      } else {
        expect(p.switched).toEqual([agent]);
      }
      expect(p.sent).toEqual([text]);
    }
  });

  it('sends the inline verify turn on /verify', async () => {
    const p = probe('discuss');
    const decision = slashSubmitDecision('/verify');
    expect(decision.kind).toBe('agent');
    await p.handoff.runSlashDecision(decision, '/verify');
    expect(p.switched).toEqual(['build']);
    expect(p.sent).toEqual([
      'Run the project test, lint, and build gates, report results and any failures.',
    ]);
  });

  it('still switches on an explicit bare agent command like /discuss', async () => {
    const p = probe('build');
    const decision = slashSubmitDecision('/discuss');
    expect(decision).toEqual({ kind: 'agent', id: 'discuss', agent: 'discuss', message: null });
    await p.handoff.runSlashDecision(decision, '/discuss');
    expect(p.switched).toEqual(['discuss']);
    expect(p.sent).toEqual([]);
  });
});

describe('createChatHandoff specialist sessions still switch', () => {
  it('switches a discuss session on plan slash commands', async () => {
    const agent = probe('discuss');
    const decision = slashSubmitDecision('/plan dark mode toggle');
    await agent.handoff.runSlashDecision(decision, '/plan dark mode toggle');
    expect(agent.switched).toEqual(['architect']);
    expect(agent.sent).toEqual(['/plan dark mode toggle']);
  });
});
