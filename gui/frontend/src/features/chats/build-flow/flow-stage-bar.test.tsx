import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { FlowStageBar, type FlowStageBarProps } from './flow-stage-bar';
import {
  GATE_LABEL,
  type FlowView,
  type GateId,
  type GateStatus,
  type GateView,
  type GateVerdict,
} from './flow-gates';

function gate(id: GateId, status: GateStatus, extra: Partial<GateView> = {}): GateView {
  return {
    id,
    label: GATE_LABEL[id],
    status,
    policy: 'auto',
    overridden: false,
    resolution: null,
    verdict: null,
    ...extra,
  };
}

function makeView(gates: readonly GateView[], next: FlowView['next']): FlowView {
  const current = gates.find((g) => g.status === 'current')?.id ?? null;
  return { mode: 'guided', gates, current, next };
}

function verdictWith(extra: Partial<GateVerdict>): GateVerdict {
  return {
    gate: 'build',
    checks: [],
    verdict: 'auto',
    reversibility: '',
    confidence: 0.9,
    reasons: [],
    model: 'test-model',
    ...extra,
  };
}

function noopProps(view: FlowView, extra: Partial<FlowStageBarProps> = {}): FlowStageBarProps {
  return {
    view,
    pending: null,
    busy: false,
    onNext: () => {},
    onCancelAuto: () => {},
    onMode: () => {},
    onPolicy: () => {},
    onSkip: () => {},
    onMarkDone: () => {},
    onReopen: () => {},
    notes: [],
    onOpenCanvas: () => {},
    onOpenTracker: () => {},
    hasRoot: false,
    hasRuns: false,
    onHide: () => {},
    ...extra,
  };
}

function mount(props: FlowStageBarProps): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <FlowStageBar {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function buttonWithText(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((b) => b.textContent === text);
}

describe('FlowStageBar component', () => {
  test('marks the current gate with aria-current', () => {
    const view = makeView(
      [
        gate('shape', 'done'),
        gate('plan', 'current', { resolution: 'auto' }),
        gate('approve', 'pending'),
        gate('build', 'pending'),
        gate('verify', 'pending'),
        gate('ship', 'pending'),
      ],
      { action: 'split_tasks', label: 'Split into tasks' },
    );
    const { host, dispose } = mount(noopProps(view));
    try {
      expect(host.querySelector('[aria-current="step"]')?.textContent).toBe('Plan');
      const primary = buttonWithText(host, 'Split into tasks');
      expect(primary?.disabled).toBe(false);
    } finally {
      dispose();
    }
  });

  test('shows the skip icon on a skipped gate', () => {
    const view = makeView(
      [
        gate('shape', 'skipped'),
        gate('plan', 'current', { resolution: 'auto' }),
        gate('approve', 'pending'),
        gate('build', 'pending'),
        gate('verify', 'pending'),
        gate('ship', 'pending'),
      ],
      { action: 'split_tasks', label: 'Split into tasks' },
    );
    const { host, dispose } = mount(noopProps(view));
    try {
      const shapePill = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent === 'Shape',
      );
      expect(shapePill?.querySelector('.i-mdi-debug-step-over')).not.toBeNull();
      expect(shapePill?.className).toContain('italic');
    } finally {
      dispose();
    }
  });

  test('shows the countdown and Cancel calls onCancelAuto', () => {
    const view = makeView(
      [
        gate('shape', 'done'),
        gate('plan', 'done'),
        gate('approve', 'done'),
        gate('build', 'current', { resolution: 'auto' }),
        gate('verify', 'pending'),
        gate('ship', 'pending'),
      ],
      { action: 'build_subtree', label: 'Build it' },
    );
    let cancelled = 0;
    const { host, dispose } = mount(
      noopProps(view, {
        pending: { gate: 'build', resolution: 'auto', secondsLeft: 4 },
        onCancelAuto: () => {
          cancelled += 1;
        },
      }),
    );
    try {
      expect(host.textContent).toContain('Build in 4s');
      expect(buttonWithText(host, 'Build it')).toBeUndefined();
      const cancel = buttonWithText(host, 'Cancel');
      expect(cancel).toBeDefined();
      cancel?.click();
      expect(cancelled).toBe(1);
    } finally {
      dispose();
    }
  });

  test('a blocked gate disables the primary button and shows the blocking message', () => {
    const view = makeView(
      [
        gate('shape', 'done'),
        gate('plan', 'done'),
        gate('approve', 'done'),
        gate('build', 'current', {
          resolution: 'block',
          verdict: verdictWith({
            gate: 'build',
            verdict: 'block',
            checks: [
              {
                id: 'tests',
                ok: false,
                severity: 'block',
                message: 'Tests are red',
                fix_action: '',
              },
            ],
          }),
        }),
        gate('verify', 'pending'),
        gate('ship', 'pending'),
      ],
      { action: 'build_subtree', label: 'Build it' },
    );
    let nexts = 0;
    const { host, dispose } = mount(
      noopProps(view, {
        onNext: () => {
          nexts += 1;
        },
      }),
    );
    try {
      const primary = buttonWithText(host, 'Build it');
      expect(primary?.disabled).toBe(true);
      expect(host.textContent).toContain('Tests are red');
      primary?.click();
      expect(nexts).toBe(0);
    } finally {
      dispose();
    }
  });

  test('renders integer confidence as a percent and the reversibility label', () => {
    const view = makeView(
      [
        gate('shape', 'done'),
        gate('plan', 'done'),
        gate('approve', 'done'),
        gate('build', 'done'),
        gate('verify', 'current', {
          resolution: 'ask',
          verdict: verdictWith({ gate: 'verify', confidence: 86, reversibility: 'type1' }),
        }),
        gate('ship', 'pending'),
      ],
      { action: 'verify', label: 'Verify' },
    );
    const { host, dispose } = mount(noopProps(view, { whyOpen: true }));
    try {
      expect(host.textContent).toContain('confidence 86%');
      expect(host.textContent).not.toContain('8600%');
      expect(host.textContent).toContain('Type-1 (one-way)');
    } finally {
      dispose();
    }
  });

  test('opens the Why panel from the whyOpen prop', () => {
    const view = makeView(
      [
        gate('shape', 'done'),
        gate('plan', 'current', {
          resolution: 'auto',
          verdict: verdictWith({ gate: 'plan', reasons: ['Plan is small and reversible'] }),
        }),
        gate('approve', 'pending'),
        gate('build', 'pending'),
        gate('verify', 'pending'),
        gate('ship', 'pending'),
      ],
      { action: 'split_tasks', label: 'Split into tasks' },
    );
    const { host, dispose } = mount(noopProps(view, { whyOpen: true }));
    try {
      expect(host.textContent).toContain('Why Plan?');
      expect(host.textContent).toContain('Plan is small and reversible');
    } finally {
      dispose();
    }
  });

  test('shows Show on Canvas and Open Tracker only when the thread has a root and runs', () => {
    const view = makeView([gate('shape', 'current', { resolution: 'auto' })], null);
    const hidden = mount(noopProps(view));
    try {
      expect(hidden.host.querySelector('[aria-label="Show on Canvas"]')).toBeNull();
      expect(hidden.host.querySelector('[aria-label="Open Tracker"]')).toBeNull();
    } finally {
      hidden.dispose();
    }

    const shown = mount(noopProps(view, { hasRoot: true, hasRuns: true }));
    try {
      expect(shown.host.querySelector('[aria-label="Show on Canvas"]')).not.toBeNull();
      expect(shown.host.querySelector('[aria-label="Open Tracker"]')).not.toBeNull();
    } finally {
      shown.dispose();
    }
  });

  test('renders one Flow options overflow trigger and no standalone history button', () => {
    const view = makeView([gate('shape', 'current', { resolution: 'auto' })], null);
    const { host, dispose } = mount(noopProps(view, { notes: [] }));
    try {
      expect(host.querySelectorAll('button[aria-label="Flow options"]').length).toBe(1);
      expect(host.querySelector('[aria-label="Stage history"]')).toBeNull();
    } finally {
      dispose();
    }
  });
});
