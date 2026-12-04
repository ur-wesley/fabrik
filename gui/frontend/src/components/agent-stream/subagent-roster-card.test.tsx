import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { StreamWorkStep } from './stream-coalescer';
import { SubagentRosterCard } from './subagent-roster-card';

function subagentStep(id: string, agent: string): StreamWorkStep {
  return {
    id,
    stepKind: 'subagent',
    label: `Task ${id}`,
    body: '',
    preview: '',
    inputSummary: '',
    outputBody: '',
    status: 'done',
    agent,
    children: [],
  };
}

describe('SubagentRosterCard avatars', () => {
  test('known agents render their glyph and unknown agents keep the provider icon', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SubagentRosterCard
          steps={[subagentStep('a', 'subagent.explore'), subagentStep('b', 'mystery-agent')]}
        />
      ),
      host,
    );
    try {
      expect(host.querySelector('[data-agent-glyph="explore"]')).not.toBeNull();
      const unknown = host.querySelector<HTMLElement>('[aria-label="Subagent"]');
      expect(unknown).not.toBeNull();
      expect(unknown?.querySelector('[data-agent-glyph]')).toBeNull();
      expect(host.querySelector('.i-mdi-robot-outline')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
