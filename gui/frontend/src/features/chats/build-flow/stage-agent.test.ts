import { describe, expect, it } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import type { CanvasChatAgentId } from '../../../types/canvas';
import type { BuildStage } from './build-flow-model';
import { BUILD_STAGE_ORDER } from './build-flow-model';
import {
  STAGE_AGENT,
  STAGE_PLACEHOLDER,
  stageAgentHandoff,
  turnEnded,
  useStageAgent,
} from './stage-agent';

describe('turnEnded', () => {
  it('fires only when sending goes from true to false', () => {
    expect(turnEnded(true, false)).toBe(true);
    expect(turnEnded(false, true)).toBe(false);
    expect(turnEnded(true, true)).toBe(false);
    expect(turnEnded(false, false)).toBe(false);
  });
});

describe('stageAgentHandoff', () => {
  it('hands each stage to its owner on a transition', () => {
    expect(stageAgentHandoff('shape', 'approve', 'canvas')).toBe('architect');
    expect(stageAgentHandoff('approve', 'build', 'architect')).toBe('dispatch');
    expect(stageAgentHandoff('build', 'verify', 'dispatch')).toBeNull();
    expect(stageAgentHandoff('ship', 'done', 'dispatch')).toBe('general');
  });

  it('never switches without a real transition', () => {
    expect(stageAgentHandoff(null, 'build', 'canvas')).toBeNull();
    expect(stageAgentHandoff('plan', 'plan', 'canvas')).toBeNull();
  });

  it('covers every stage with an agent and a placeholder', () => {
    for (const stage of [...BUILD_STAGE_ORDER, 'done' as const]) {
      expect(STAGE_AGENT[stage]).toBeDefined();
      expect(STAGE_PLACEHOLDER[stage].length).toBeGreaterThan(0);
    }
  });
});

interface Harness {
  readonly setSession: (id: string | null) => void;
  readonly setStage: (stage: BuildStage) => void;
  readonly setLoading: (loading: boolean) => void;
  readonly setSending: (sending: boolean) => void;
  readonly handoffs: Array<readonly [CanvasChatAgentId, BuildStage]>;
  readonly dispose: () => void;
}

function harness(): Harness {
  return createRoot((dispose) => {
    const [session, setSession] = createSignal<string | null>(null);
    const [stage, setStage] = createSignal<BuildStage>('shape');
    const [loading, setLoading] = createSignal(false);
    const [sending, setSending] = createSignal(false);
    const [agent, setAgent] = createSignal<CanvasChatAgentId>('canvas');
    const handoffs: Array<readonly [CanvasChatAgentId, BuildStage]> = [];
    useStageAgent({
      sessionId: session,
      stage,
      loading,
      sending,
      agent,
      handoff: (next, at) => {
        handoffs.push([next, at]);
        setAgent(next);
      },
    });
    return { setSession, setStage, setLoading, setSending, handoffs, dispose };
  });
}

function openThread(h: Harness, id: string, stage: BuildStage): void {
  h.setSession(id);
  h.setLoading(true);
  h.setStage(stage);
  h.setLoading(false);
}

describe('useStageAgent', () => {
  it('does not switch when a thread is opened, only on later transitions', () => {
    const h = harness();
    openThread(h, 'cas-1', 'build');
    expect(h.handoffs).toEqual([]);
    h.setStage('verify');
    expect(h.handoffs).toEqual([['dispatch', 'verify']]);
    h.dispose();
  });

  it('waits for the turn to finish before handing over', () => {
    const h = harness();
    openThread(h, 'cas-1', 'shape');
    h.setSending(true);
    h.setStage('approve');
    expect(h.handoffs).toEqual([]);
    h.setSending(false);
    expect(h.handoffs).toEqual([['architect', 'approve']]);
    h.dispose();
  });

  it('resets the baseline when the session changes', () => {
    const h = harness();
    openThread(h, 'cas-1', 'shape');
    openThread(h, 'cas-2', 'build');
    expect(h.handoffs).toEqual([]);
    h.dispose();
  });
});
