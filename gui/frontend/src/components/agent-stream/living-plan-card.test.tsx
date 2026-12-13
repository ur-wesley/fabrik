import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { AgentStreamEvent } from './agent-stream-console';
import {
  planMarkdownFromEvents,
  livingPlanFromMarkdownBody,
  livingPlanFromPatchEvents,
  LivingPlanCard,
  type LivingPlan,
} from './living-plan-card';

function patchEvent(
  id: string,
  label: string,
  body = '',
  raw = '{"op":"create"}',
): AgentStreamEvent {
  return { id, kind: 'patch', label, body, rawPatchJSON: raw, patchOp: 'create' };
}

const PLAN: LivingPlan = {
  title: 'Draft plan · 2 proposed changes',
  summary: 'Shape the feature before building.',
  acceptanceHint: 'Every task needs a test before it counts as done.',
  tasks: [
    { id: 't-1', title: 'Create feature card', status: 'pending', dependsOn: ['ct-root'] },
    {
      id: 't-2',
      title: 'Split into tasks',
      status: 'in_progress',
      acceptance: 'Tasks link back to the feature',
    },
  ],
};

afterEach(() => {
  document.body.innerHTML = '';
});

describe('LivingPlanCard', () => {
  test('renders the title, task list, dependency pills and acceptance hint', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <LivingPlanCard plan={PLAN} />, host);
    try {
      expect(host.querySelector('[data-testid="living-plan-card"]')).not.toBeNull();
      expect(host.textContent ?? '').toContain('Draft plan');
      expect(host.textContent ?? '').toContain('Create feature card');
      expect(host.textContent ?? '').toContain('Split into tasks');
      expect(host.textContent ?? '').toContain('Pending');
      expect(host.textContent ?? '').toContain('In progress');
      expect(host.textContent ?? '').toContain('ct-root');
      expect(host.textContent ?? '').toContain('Every task needs a test');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('invokes the build, build-here and sync callbacks', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    const dispose = render(
      () => (
        <LivingPlanCard
          plan={PLAN}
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
      const buttons = [...host.querySelectorAll('button')];
      const byLabel = (label: string): HTMLButtonElement => {
        const found = buttons.find((button) => (button.textContent ?? '').includes(label));
        if (found === undefined) {
          throw new Error(`Missing button: ${label}`);
        }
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

  test('livingPlanFromPatchEvents maps pending patches to ordered tasks', () => {
    const events: AgentStreamEvent[] = [
      { id: 'u-1', kind: 'text', label: 'You', body: 'please plan', role: 'user' },
      patchEvent('p-1', 'Create feature card', 'feature: Demo'),
      patchEvent(
        'p-2',
        'Split into tasks',
        '',
        '{"op":"split","payload":{"depends_on":["thought-1","thought-2"]}}',
      ),
    ];
    const plan = livingPlanFromPatchEvents(events);
    expect(plan).not.toBeNull();
    expect(plan?.tasks.map((task) => task.title)).toEqual([
      'Create feature card',
      'Split into tasks',
    ]);
    expect(plan?.tasks[0]?.acceptance).toBe('feature: Demo');
    expect(plan?.tasks[1]?.dependsOn).toEqual(['thought-1', 'thought-2']);
    expect(
      livingPlanFromPatchEvents([{ id: 'x', kind: 'text', label: 'Hi', body: 'hi' }]),
    ).toBeNull();
  });

  test('livingPlanFromMarkdownBody parses a fenced plan block', () => {
    const plan = livingPlanFromMarkdownBody(
      '## Auth plan\n```plan\n1. Add login route in src/routes.ts\n2. Wire session cookie + tests\n- [ ] Verify lint and build gates\n```',
    );
    expect(plan).not.toBeNull();
    expect(plan?.title).toBe('Auth plan');
    expect(plan?.tasks.map((task) => task.title)).toEqual([
      'Add login route in src/routes.ts',
      'Wire session cookie + tests',
      'Verify lint and build gates',
    ]);
  });

  test('livingPlanFromMarkdownBody parses a numbered checklist without a fence', () => {
    const plan = livingPlanFromMarkdownBody('1. Inspect graph\n2. Draft tasks\n3. Verify gates');
    expect(plan?.tasks).toHaveLength(3);
  });

  test('livingPlanFromMarkdownBody returns null for prose without steps', () => {
    expect(livingPlanFromMarkdownBody('Just a thought, no steps here.')).toBeNull();
    expect(livingPlanFromMarkdownBody('')).toBeNull();
  });
});

test('handoff selects the most recent Markdown plan without exporting unrelated replies', () => {
  const events: AgentStreamEvent[] = [
    'First answer',
    '1. Old plan',
    '## Revision\n1. Implement\n2. Test',
    'Acknowledged',
  ].map((body, i) => ({
    kind: 'text',
    role: 'assistant',
    id: String(i),
    label: 'Assistant',
    body,
  }));
  expect(planMarkdownFromEvents(events)).toEqual('## Revision\n1. Implement\n2. Test');
});
