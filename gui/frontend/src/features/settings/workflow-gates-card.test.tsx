import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { DEFAULT_WORKFLOW_PREFS, useWorkflowPrefs } from '../../stores/workflow-prefs';
import { WorkflowGatesCard } from './workflow-gates-card';

function input(host: HTMLElement, testId: string): HTMLInputElement {
  const el = host.querySelector<HTMLInputElement>(`[data-testid="${testId}"]`);
  if (el === null) {
    throw new Error(`missing input ${testId}`);
  }
  return el;
}

describe('WorkflowGatesCard', () => {
  afterEach(() => {
    useWorkflowPrefs().reset();
  });

  test('build flow bar control defaults to Auto and writes flowBar to the store', async () => {
    const store = useWorkflowPrefs();
    store.reset();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <WorkflowGatesCard />, host);

    try {
      expect(DEFAULT_WORKFLOW_PREFS.flowBar).toBe('auto');
      const trigger = host.querySelector<HTMLButtonElement>('[data-testid="workflow-flow-bar"]');
      expect(trigger).not.toBeNull();
      expect(trigger?.textContent).toContain('Auto');
      expect(host.textContent).toContain(
        'Auto shows the stage bar only once a chat has a plan, pending changes or runs.',
      );

      trigger?.dispatchEvent(new window.PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      trigger?.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
      const option = Array.from(document.querySelectorAll<HTMLElement>('[role="option"]')).find(
        (el) => el.textContent?.includes('Never'),
      );
      expect(option).toBeDefined();
      option?.click();
      expect(store.prefs().flowBar).toBe('never');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders current prefs, explainer, and writes edits back to the store', () => {
    const store = useWorkflowPrefs();
    store.reset();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <WorkflowGatesCard />, host);

    try {
      expect(host.querySelector('[data-testid="settings-workflow-gates"]')).not.toBeNull();
      expect(host.textContent).toContain(
        'Guided: the decision model advances reversible (Type-2) steps on its own and asks you for risky (Type-1) ones. Builds always ask unless Autopilot.',
      );
      expect(input(host, 'workflow-type2-threshold').value).toBe(
        String(DEFAULT_WORKFLOW_PREFS.type2Threshold),
      );
      expect(input(host, 'workflow-auto-build-limit').value).toBe(
        String(DEFAULT_WORKFLOW_PREFS.autoBuildMaxTasks),
      );
      expect(input(host, 'workflow-countdown').value).toBe(
        String(DEFAULT_WORKFLOW_PREFS.countdownSec),
      );

      const threshold = input(host, 'workflow-type2-threshold');
      threshold.value = '85';
      threshold.dispatchEvent(new window.Event('change', { bubbles: true }));
      expect(store.prefs().type2Threshold).toBe(85);

      const countdown = input(host, 'workflow-countdown');
      countdown.value = '999';
      countdown.dispatchEvent(new window.Event('change', { bubbles: true }));
      expect(store.prefs().countdownSec).toBe(30);
      expect(countdown.value).toBe('30');

      const autoBuild = input(host, 'workflow-auto-build-limit');
      autoBuild.value = '0';
      autoBuild.dispatchEvent(new window.Event('change', { bubbles: true }));
      expect(store.prefs().autoBuildMaxTasks).toBe(1);

      const reset = host.querySelector<HTMLButtonElement>('[data-testid="workflow-reset"]');
      expect(reset).not.toBeNull();
      reset?.click();
      expect(store.prefs()).toEqual(DEFAULT_WORKFLOW_PREFS);
    } finally {
      dispose();
      host.remove();
    }
  });
});
