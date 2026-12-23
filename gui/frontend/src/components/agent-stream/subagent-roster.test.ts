import { describe, expect, it } from 'bun:test';
import type { StreamWorkStep } from './stream-coalescer';
import {
  formatElapsed,
  partitionSubagentSteps,
  rosterCounts,
  rosterRowSummary,
  rosterSubtitle,
  rosterTitle,
  subagentCrossProviderBadge,
  subagentProviderIcon,
  subagentProviderLabel,
  subagentStepProvider,
} from './subagent-roster';

function toolStep(id: string, label = id): StreamWorkStep {
  return {
    id,
    stepKind: 'tool',
    label,
    body: '',
    preview: '',
    inputSummary: '',
    outputBody: '',
    tool: 'read',
    status: 'done',
    children: [],
  };
}

function subStep(id: string, overrides: Partial<StreamWorkStep> = {}): StreamWorkStep {
  return {
    id,
    stepKind: 'subagent',
    label: `Task ${id}`,
    body: '',
    preview: '',
    inputSummary: '',
    outputBody: '',
    agent: 'builder',
    status: 'done',
    children: [],
    ...overrides,
  };
}

function activityStep(id: string, label: string): StreamWorkStep {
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

describe('partitionSubagentSteps', () => {
  it('returns every step as a plain step when there are no subagents', () => {
    const steps = [toolStep('a'), toolStep('b')];
    const items = partitionSubagentSteps(steps);
    expect(items.map((item) => item.kind)).toEqual(['step', 'step']);
  });

  it('folds all subagent steps into one roster at the first subagent index', () => {
    const t1 = toolStep('t1');
    const s1 = subStep('s1');
    const t2 = toolStep('t2');
    const s2 = subStep('s2');
    const items = partitionSubagentSteps([t1, s1, t2, s2]);
    expect(items.map((item) => item.kind)).toEqual(['step', 'roster', 'step']);
    const roster = items[1];
    expect(roster?.kind).toBe('roster');
    if (roster?.kind === 'roster') {
      expect(roster.steps.map((s) => s.id)).toEqual(['s1', 's2']);
    }
    expect(items[0]).toEqual({ kind: 'step', step: t1 });
    expect(items[2]).toEqual({ kind: 'step', step: t2 });
  });
});

describe('rosterCounts and rosterSubtitle', () => {
  it('counts running, done and error rows', () => {
    const counts = rosterCounts([
      subStep('a', { status: 'running' }),
      subStep('b', { status: 'done' }),
      subStep('c', { status: 'failed' }),
    ]);
    expect(counts).toEqual({ running: 1, done: 1, error: 1, total: 3 });
  });

  it('renders "1 working · 1 done"', () => {
    expect(rosterSubtitle({ running: 1, done: 1, error: 0, total: 2 })).toBe('1 working · 1 done');
  });

  it('omits zero parts: "2 done"', () => {
    expect(rosterSubtitle({ running: 0, done: 2, error: 0, total: 2 })).toBe('2 done');
  });

  it('renders "1 working · 1 failed"', () => {
    expect(rosterSubtitle({ running: 1, done: 0, error: 1, total: 2 })).toBe(
      '1 working · 1 failed',
    );
  });
});

describe('rosterTitle', () => {
  it('pluralises the subagent count', () => {
    expect(rosterTitle(1)).toBe('1 subagent');
    expect(rosterTitle(2)).toBe('2 subagents');
  });
});

describe('rosterRowSummary', () => {
  it('running: uses the label of the last child step', () => {
    const step = subStep('r', {
      status: 'running',
      children: [toolStep('c1', 'Find radius tokens'), toolStep('c2', 'Run failing tests')],
    });
    expect(rosterRowSummary(step)).toBe('Running Run failing tests');
  });

  it('running: shows exec command and avoids duplicated Running prefix', () => {
    const execStep = subStep('r-exec', {
      status: 'running',
      children: [
        {
          ...toolStep('c1', 'shell'),
          exec: { command: 'bun test', running: true },
        },
      ],
    });
    expect(rosterRowSummary(execStep)).toBe('Running $ bun test');

    const alreadyRunning = subStep('r-dup', {
      status: 'running',
      children: [toolStep('c2', 'Running check suite')],
    });
    expect(rosterRowSummary(alreadyRunning)).toBe('Running check suite');
  });

  it('running: falls back to inputSummary, then a generic label', () => {
    expect(rosterRowSummary(subStep('r', { status: 'running', inputSummary: 'do x' }))).toBe(
      'Running do x',
    );
    expect(rosterRowSummary(subStep('r', { status: 'running' }))).toBe('Running…');
  });

  it('done: uses the first non-empty line of the output', () => {
    const step = subStep('d', {
      status: 'done',
      outputBody: '\n\nPuppertino is removed.\nMore detail below.',
    });
    expect(rosterRowSummary(step)).toBe('Puppertino is removed.');
  });

  it('error: uses the first non-empty line of output or body, else "Failed"', () => {
    expect(rosterRowSummary(subStep('e', { status: 'error', outputBody: 'boom\nstack' }))).toBe(
      'boom',
    );
    expect(rosterRowSummary(subStep('e', { status: 'error', body: '\nexploded' }))).toBe(
      'exploded',
    );
    expect(rosterRowSummary(subStep('e', { status: 'error' }))).toBe('Failed');
  });
});

describe('formatElapsed', () => {
  it('formats seconds under a minute', () => {
    expect(formatElapsed(5000)).toBe('5s');
  });

  it('formats minutes and seconds', () => {
    expect(formatElapsed(190000)).toBe('3m 10s');
  });
});

describe('subagentProviderIcon / subagentProviderLabel', () => {
  it('falls back to the robot glyph and "Subagent" when no provider is known', () => {
    expect(subagentProviderIcon(undefined)).toBe('i-mdi-robot-outline');
    expect(subagentProviderIcon('   ')).toBe('i-mdi-robot-outline');
    expect(subagentProviderLabel(undefined)).toBe('Subagent');
    expect(subagentProviderLabel('')).toBe('Subagent');
  });

  it('maps known ACP providers to their brand glyph and label', () => {
    expect(subagentProviderIcon('cursor')).toBe('i-simple-icons-cursor');
    expect(subagentProviderLabel('cursor')).toBe('Cursor');
    expect(subagentProviderIcon('claude')).toBe('i-simple-icons-claude');
    expect(subagentProviderLabel('claude')).toBe('Claude Code');
    expect(subagentProviderIcon('antigravity')).toBe('i-bxl-google-antigravity');
    expect(subagentProviderIcon('opencode')).toBe('i-simple-icons-opencode');
    expect(subagentProviderLabel('opencode')).toBe('OpenCode');
  });

  it('maps unknown dynamic providers to the robot glyph and title-cased label', () => {
    expect(subagentProviderIcon('something-else')).toBe('i-mdi-robot-outline');
    expect(subagentProviderLabel('something-else')).toBe('Something Else');
    expect(subagentProviderIcon('codex')).toBe('i-simple-icons-openai');
    expect(subagentProviderLabel('codex')).toBe('Codex');
  });
});

describe('subagentStepProvider', () => {
  it('detects a cross-provider target from the agent spec', () => {
    expect(subagentStepProvider(subStep('a', { agent: 'cursor:composer-1' }), 'claude')).toBe(
      'cursor',
    );
    expect(
      subagentStepProvider(subStep('a', { agent: 'opencode:opencode-go/glm-5' }), 'claude'),
    ).toBe('opencode');
  });

  it('detects a cross-provider target from the step label', () => {
    expect(
      subagentStepProvider(
        subStep('a', { label: 'Subagent opencode:opencode-go/glm-5' }),
        'claude',
      ),
    ).toBe('opencode');
    expect(
      subagentStepProvider(subStep('a', { label: 'opencode · opencode-go/glm-5' }), 'claude'),
    ).toBe('opencode');
  });

  it('detects a cross-provider target from the startup activity child', () => {
    const step = subStep('a', {
      children: [
        activityStep('startup', 'opencode · opencode-go/glm-5'),
        toolStep('c1', 'Find radius tokens'),
      ],
    });
    expect(subagentStepProvider(step, 'claude')).toBe('opencode');
  });

  it('falls back to the parent provider when the step signals none', () => {
    expect(subagentStepProvider(subStep('a'), 'claude')).toBe('claude');
    expect(subagentStepProvider(subStep('a'), undefined)).toBeUndefined();
    expect(subagentStepProvider(subStep('a'), '   ')).toBeUndefined();
  });

  it('ignores labels that merely start with a provider name', () => {
    expect(subagentStepProvider(subStep('a', { label: 'Claude Code session' }), 'claude')).toBe(
      'claude',
    );
    expect(subagentStepProvider(subStep('a', { label: 'Cursor settings panel' }), 'claude')).toBe(
      'claude',
    );
  });
});

describe('subagentCrossProviderBadge', () => {
  it('labels a subagent that runs on another provider', () => {
    const startup = subStep('a', {
      children: [activityStep('startup', 'opencode · opencode-go/glm-5')],
    });
    expect(subagentCrossProviderBadge(startup, 'claude')).toBe('OpenCode');
    expect(subagentCrossProviderBadge(subStep('b', { agent: 'cursor:composer-1' }), 'claude')).toBe(
      'Cursor',
    );
  });

  it('stays silent for the same provider or an unknown parent provider', () => {
    expect(
      subagentCrossProviderBadge(subStep('a', { agent: 'claude:claude-sonnet-4' }), 'claude'),
    ).toBeUndefined();
    expect(subagentCrossProviderBadge(subStep('b'), 'claude')).toBeUndefined();
    expect(
      subagentCrossProviderBadge(subStep('c', { agent: 'cursor:composer-1' })),
    ).toBeUndefined();
  });
});
