import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { AgentStreamEvent } from './agent-stream-console';
import { livingPlanFromPatchEvents, LivingPlanCard, type LivingPlan } from './living-plan-card';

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

  test('invokes the accept, build and mini-canvas callbacks', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    const dispose = render(
      () => (
        <LivingPlanCard
          plan={PLAN}
          onAcceptPlan={() => {
            calls.push('accept');
          }}
          onAcceptAndBuild={() => {
            calls.push('build');
          }}
          onFocusMiniCanvas={() => {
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
      byLabel('Accept Plan').click();
      byLabel('Accept & Build').click();
      byLabel('Focus on Mini-Canvas').click();
      expect(calls).toEqual(['accept', 'build', 'canvas']);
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
});
