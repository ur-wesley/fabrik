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

function startupActivity(id: string, label: string): StreamWorkStep {
  return {
    id,
    stepKind: 'activity',
    label,
    body: '',
    preview: '',
    inputSummary: '',
    outputBody: '',
    status: 'done',
    children: [],
  };
}

/** A running subagent row (the roster auto-expands while anything runs). */
function runningSubagentStep(id: string, agent: string, startupLabel: string): StreamWorkStep {
  return {
    id,
    stepKind: 'subagent',
    label: 'subagent_run',
    body: '',
    preview: '',
    inputSummary: '',
    outputBody: '',
    status: 'running',
    agent,
    taskId: `sub:${agent}:1`,
    children: [startupActivity(`${id}-startup`, startupLabel)],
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
      const exploreGlyph = host.querySelector<SVGElement>('[data-agent-glyph="explore"]');
      expect(exploreGlyph).not.toBeNull();
      expect(exploreGlyph?.classList.contains('text-accent')).toBe(true);
      expect(exploreGlyph?.classList.contains('text-purple')).toBe(false);
      const unknown = host.querySelector<HTMLElement>('[aria-label="Subagent"]');
      expect(unknown).not.toBeNull();
      expect(unknown?.querySelector('[data-agent-glyph]')).toBeNull();
      expect(host.querySelector('.i-mdi-robot-outline')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('a cross-provider subagent takes the target provider avatar', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SubagentRosterCard
          steps={[runningSubagentStep('b', 'builder', 'opencode · opencode-go/glm-5')]}
          provider="claude"
        />
      ),
      host,
    );
    try {
      expect(host.querySelector('[title="OpenCode"]')).not.toBeNull();
      expect(host.querySelector('[title="Claude Code"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('SubagentRosterCard cross-provider badge', () => {
  test('labels a subagent running on another provider', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SubagentRosterCard
          steps={[runningSubagentStep('b', 'builder', 'opencode · opencode-go/glm-5')]}
          provider="claude"
          streaming={true}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('OpenCode');
      expect(host.textContent).toContain('@builder');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('stays silent when the subagent runs on the chat provider', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SubagentRosterCard
          steps={[runningSubagentStep('b', 'builder', 'claude · claude-sonnet-4')]}
          provider="claude"
          streaming={true}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('@builder');
      expect(host.textContent).not.toContain('OpenCode');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders a pulsing status dot in the header while a subagent is running', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <SubagentRosterCard
          steps={[runningSubagentStep('b', 'builder', 'claude · claude-sonnet-4')]}
          provider="claude"
          streaming={true}
        />
      ),
      host,
    );
    try {
      const header = host.querySelector('button');
      expect(header?.querySelector('.animate-pulse')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
