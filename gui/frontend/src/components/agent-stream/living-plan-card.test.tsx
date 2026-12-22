import { afterEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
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

function finishCollapseAnimation(host: HTMLElement): void {
  const body = host.querySelector('[data-testid="living-plan-body"]');
  if (body !== null && body.hasAttribute('data-closed')) {
    const ev = new Event('animationend');
    Object.defineProperty(ev, 'animationName', { value: '' });
    body.dispatchEvent(ev);
  }
}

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

  test('minimizes and expands in uncontrolled mode', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <LivingPlanCard plan={PLAN} onBuildInNewChat={() => {}} />, host);
    try {
      const toggle = host.querySelector('[data-testid="living-plan-toggle"]');
      expect(toggle).not.toBeNull();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Create feature card');
      expect(host.textContent ?? '').toContain('Build in new chat');

      (toggle as HTMLButtonElement).click();

      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      const closingBody = host.querySelector('[data-testid="living-plan-body"]');
      expect(closingBody === null || closingBody.hasAttribute('data-closed')).toBe(true);
      finishCollapseAnimation(host);

      expect(host.querySelector('[data-testid="living-plan-body"]')).toBeNull();
      expect(host.textContent ?? '').toContain('Draft plan');
      expect(host.textContent ?? '').toContain('0/2 done');
      expect(host.textContent ?? '').not.toContain('Create feature card');
      expect(host.textContent ?? '').not.toContain('Every task needs a test');
      expect(host.textContent ?? '').not.toContain('Build in new chat');

      (toggle as HTMLButtonElement).click();

      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Create feature card');
      expect(host.textContent ?? '').toContain('Every task needs a test');
      expect(host.textContent ?? '').toContain('Build in new chat');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders minimized initially when defaultMinimized is true and expands on click', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <LivingPlanCard plan={PLAN} defaultMinimized />, host);
    try {
      const toggle = host.querySelector('[data-testid="living-plan-toggle"]');
      expect(toggle).not.toBeNull();
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent ?? '').toContain('Draft plan');
      expect(host.textContent ?? '').not.toContain('Create feature card');

      (toggle as HTMLButtonElement).click();

      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Create feature card');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('syncs collapse state with controlled minimized and onMinimizedChange props', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const events: boolean[] = [];
    const [min, setMin] = createSignal(false);
    const dispose = render(
      () => (
        <LivingPlanCard
          plan={PLAN}
          minimized={min()}
          onMinimizedChange={(next) => {
            events.push(next);
            setMin(next);
          }}
        />
      ),
      host,
    );
    try {
      const toggle = host.querySelector('[data-testid="living-plan-toggle"]');
      expect(toggle).not.toBeNull();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Create feature card');

      (toggle as HTMLButtonElement).click();

      expect(events).toEqual([true]);
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      const closingBody = host.querySelector('[data-testid="living-plan-body"]');
      expect(closingBody === null || closingBody.hasAttribute('data-closed')).toBe(true);
      finishCollapseAnimation(host);

      expect(host.querySelector('[data-testid="living-plan-body"]')).toBeNull();
      expect(host.textContent ?? '').not.toContain('Create feature card');

      (toggle as HTMLButtonElement).click();

      expect(events).toEqual([true, false]);
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Create feature card');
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

  test('livingPlanFromMarkdownBody ignores bold prose, plain bullets, rules, and single-step lists', () => {
    expect(
      livingPlanFromMarkdownBody(
        '**Done**: Subagents 1 and 2 completed; Subagent 3 launched.\n**Next**: Wait for Subagent 3 to finish.',
      ),
    ).toBeNull();
    expect(livingPlanFromMarkdownBody('- note one\n- note two')).toBeNull();
    expect(livingPlanFromMarkdownBody('---\n***\n___')).toBeNull();
    expect(livingPlanFromMarkdownBody('1. Solo step')).toBeNull();
    const checkboxes = livingPlanFromMarkdownBody('- [ ] Step one\n- [x] Step two');
    expect(checkboxes?.tasks.map((task) => task.title)).toEqual(['Step one', 'Step two']);
  });

  test('renders and invokes onDismiss outside the collapsible toggle', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let dismissed = 0;
    const dispose = render(
      () => (
        <LivingPlanCard
          plan={PLAN}
          onDismiss={() => {
            dismissed += 1;
          }}
        />
      ),
      host,
    );
    try {
      const toggle = host.querySelector<HTMLButtonElement>('[data-testid="living-plan-toggle"]');
      const dismissBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss plan"]');
      expect(toggle).not.toBeNull();
      expect(dismissBtn).not.toBeNull();
      expect(toggle?.contains(dismissBtn)).toBe(false);
      dismissBtn?.click();
      expect(dismissed).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});

test('handoff selects the most recent Markdown plan without exporting unrelated replies', () => {
  const events: AgentStreamEvent[] = [
    'First answer',
    '1. Old plan\n2. Old test',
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
