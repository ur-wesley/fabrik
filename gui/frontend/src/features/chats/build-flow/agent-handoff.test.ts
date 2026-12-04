import { describe, expect, it } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  extractAgentHandoffFromMarkdown,
  extractSuggestedActionsFromMarkdown,
} from '../../../components/agent-stream/suggested-actions';
import type { CanvasChatAgentId } from '../../../types/canvas';
import { latestTurnHandoff, useAgentHandoff } from './agent-handoff';

function textEvent(id: string, role: 'user' | 'assistant', body: string): AgentStreamEvent {
  return {
    id,
    kind: 'text',
    role,
    label: role === 'user' ? 'You' : 'Assistant',
    body,
  };
}

describe('extractAgentHandoffFromMarkdown', () => {
  it('parses and strips fenced handoff blocks cleanly', () => {
    const md = [
      'Let us turn this into a buildable plan.',
      '',
      '```handoff',
      '{"agent": "architect", "reason": "Drafting a buildable plan for dark mode"}',
      '```',
      '',
      '```actions',
      '[{"label": "Draft the plan", "prompt": "/plan dark mode"}]',
      '```',
    ].join('\n');

    expect(extractAgentHandoffFromMarkdown(md)).toEqual({
      agent: 'architect',
      reason: 'Drafting a buildable plan for dark mode',
    });

    const extracted = extractSuggestedActionsFromMarkdown(md);
    expect(extracted.handoff).toEqual({
      agent: 'architect',
      reason: 'Drafting a buildable plan for dark mode',
    });
    expect(extracted.cleanedMarkdown).toBe('Let us turn this into a buildable plan.');
    expect(extracted.actions).toHaveLength(1);
  });

  it('ignores unknown agent ids and partial JSON mid-stream', () => {
    expect(extractAgentHandoffFromMarkdown('```handoff\n{"agent": "unknown"}\n```')).toBeNull();
    expect(extractAgentHandoffFromMarkdown('```handoff\n{"agent": "arch')).toBeNull();
  });
});

describe('latestTurnHandoff', () => {
  it('finds handoff in the latest assistant turn and ignores previous turns', () => {
    const events: AgentStreamEvent[] = [
      textEvent('u1', 'user', 'Compare Redis vs SQLite'),
      textEvent(
        'a1',
        'assistant',
        'Good trade-off question.\n```handoff\n{"agent":"discuss"}\n```',
      ),
      textEvent('u2', 'user', 'Actually just explain how config works'),
      textEvent('a2', 'assistant', 'Config lives in canvas_config.'),
    ];
    expect(latestTurnHandoff(events)).toBeNull();

    const active = [
      ...events,
      textEvent(
        'a3',
        'assistant',
        'Ready to plan.\n```handoff\n{"agent":"architect","reason":"Plan dark mode"}\n```',
      ),
    ];
    expect(latestTurnHandoff(active)).toEqual({
      eventId: 'a3',
      directive: { agent: 'architect', reason: 'Plan dark mode' },
    });
  });
});

describe('useAgentHandoff', () => {
  it('triggers only on live turn end and never on history load or duplicate events', () => {
    const calls: Array<{ agent: CanvasChatAgentId; reason?: string }> = [];
    const h = createRoot((dispose) => {
      const [sessionId] = createSignal<string | null>('s1');
      const [sending, setSending] = createSignal(false);
      const [agent, setAgent] = createSignal<CanvasChatAgentId>('general');
      const [events, setEvents] = createSignal<readonly AgentStreamEvent[]>([
        textEvent('u1', 'user', 'Plan dark mode'),
        textEvent(
          'a1',
          'assistant',
          'Switching to Architect.\n```handoff\n{"agent":"architect","reason":"Drafting plan"}\n```',
        ),
      ]);

      useAgentHandoff({
        sessionId,
        sending,
        events,
        agent,
        handoff: (next, reason) => {
          calls.push({ agent: next, reason });
          setAgent(next);
        },
      });
      return { setSending, setEvents, dispose };
    });

    // History load with sending=false must not fire.
    expect(calls).toHaveLength(0);

    // Live turn completes -> fires once.
    h.setSending(true);
    h.setEvents([
      textEvent('u2', 'user', 'Let us draft the spec'),
      textEvent(
        'a2',
        'assistant',
        'Handing off.\n```handoff\n{"agent":"architect","reason":"Drafting plan"}\n```',
      ),
    ]);
    h.setSending(false);
    expect(calls).toEqual([{ agent: 'architect', reason: 'Drafting plan' }]);

    // Another turn ending on the same agent does not re-fire.
    h.setSending(true);
    h.setSending(false);
    expect(calls).toHaveLength(1);
    h.dispose();
  });
});
