import { beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { Issue } from '../../types/issue';
import { COLLAPSED_LANES_KEY } from './task-list-model';
import { TaskList, type TaskListProps } from './task-list';
import type { TaskLane } from './task-model';
import type { TaskTableActions } from './task-menu-model';

const ACTIONS: TaskTableActions = {
  onClaim: () => {},
  onUnclaim: () => {},
  onEnqueue: () => {},
  onOpenRoot: () => {},
  onTransition: () => {},
  onClose: () => {},
};

function issue(overrides: Partial<Issue> & { readonly id: string }): Issue {
  return {
    title: `Title ${overrides.id}`,
    status: 'open',
    priority: 2,
    kind: 'task',
    ...overrides,
  };
}

const A = issue({ id: 'A', status: 'open', priority: 1 });
const B = issue({ id: 'B', status: 'open', priority: 2 });
const C = issue({ id: 'C', status: 'closed', priority: 3 });

const LANES: Readonly<Record<string, TaskLane>> = { A: 'ready', B: 'backlog', C: 'done' };

function mount(overrides: Partial<TaskListProps> = {}): {
  host: HTMLDivElement;
  dispose: () => void;
  selected: string[];
} {
  const selected: string[] = [];
  const host = document.createElement('div');
  document.body.appendChild(host);
  const props: TaskListProps = {
    issues: [A, B, C],
    laneOf: (i) => LANES[i.id] ?? 'backlog',
    hasBoard: true,
    selectedId: null,
    onSelect: (id) => selected.push(id),
    onHighlight: () => {},
    onSetPriority: () => {},
    actions: ACTIONS,
    ...overrides,
  };
  const dispose = render(() => <TaskList {...props} />, host);
  return { host, dispose, selected };
}

function tick(ms = 0): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function openQuickAdd(host: HTMLElement, label: string): void {
  const button = host.querySelector(`[aria-label="Add to ${label}"]`);
  if (!(button instanceof HTMLElement)) throw new Error(`Add to ${label} button missing`);
  button.click();
}

function quickInput(host: HTMLElement, label: string): HTMLInputElement {
  const input = host.querySelector(`[aria-label="Quick add to ${label}"]`);
  if (!(input instanceof HTMLInputElement)) throw new Error('quick-create input missing');
  return input;
}

/** Submits the quick-create form the way pressing Enter in its input does. */
function submitQuick(input: HTMLInputElement): void {
  const form = input.closest('form');
  if (form === null) throw new Error('quick-create form missing');
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
}

describe('TaskList', () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.innerHTML = '';
  });

  test('renders one header per non-empty lane with counts', () => {
    const { host, dispose } = mount();
    try {
      const lanes = Array.from(host.querySelectorAll('[data-lane]')).map((el) =>
        el.getAttribute('data-lane'),
      );
      expect(lanes).toEqual(['backlog', 'ready', 'done']);
      const backlog = host.querySelector('[data-lane="backlog"]');
      expect(backlog?.textContent ?? '').toContain('1');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('collapsing a group hides its rows and persists', () => {
    const { host, dispose } = mount();
    try {
      expect(host.querySelector('#task-row-B')).not.toBeNull();
      const toggle = host.querySelector('[data-lane="backlog"] button') as HTMLButtonElement;
      expect(toggle).not.toBeNull();
      toggle.click();
      expect(host.querySelector('#task-row-B')).toBeNull();
      expect(localStorage.getItem(COLLAPSED_LANES_KEY) ?? '').toContain('backlog');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('row shows initials and labels, omits avatar when unassigned', () => {
    const labelled = issue({
      id: 'L',
      status: 'open',
      priority: 2,
      assignee: 'Wes Urb',
      labels: ['ui'],
    });
    const { host, dispose } = mount({ issues: [labelled, B], laneOf: () => 'backlog' });
    try {
      const row = host.querySelector('#task-row-L') as HTMLElement;
      expect(row.textContent ?? '').toContain('WU');
      expect(row.textContent ?? '').toContain('ui');
      expect(row.querySelector('[data-avatar]')).not.toBeNull();
      const plain = host.querySelector('#task-row-B') as HTMLElement;
      expect(plain.querySelector('[data-avatar]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('P0 renders urgent icon, P4 renders zero filled bars', () => {
    const p0 = issue({ id: 'P0', priority: 0 });
    const p4 = issue({ id: 'P4', priority: 4 });
    const { host, dispose } = mount({ issues: [p0, p4], laneOf: () => 'backlog' });
    try {
      const p0Bars = host.querySelector('#task-row-P0 [data-priority-bars]') as HTMLElement;
      expect(p0Bars.querySelector('.i-mdi-alert-box')).not.toBeNull();
      const p4Bars = host.querySelector('#task-row-P4 [data-priority-bars]') as HTMLElement;
      const filled = Array.from(p4Bars.querySelectorAll('span')).filter((el) =>
        el.classList.contains('bg-fg/70'),
      );
      expect(filled.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('empty list leaves recovery to the parent', () => {
    const { host, dispose } = mount({ issues: [] });
    try {
      expect(host.textContent ?? '').not.toContain('No tasks match');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('quick-create ignores Enter while a create is in flight', async () => {
    let calls = 0;
    const pending: Array<() => void> = [];
    const { host, dispose } = mount({
      onQuickCreate: () => {
        calls += 1;
        return new Promise<void>((resolve) => {
          pending.push(resolve);
        });
      },
    });
    try {
      openQuickAdd(host, 'Backlog');
      const input = quickInput(host, 'Backlog');
      input.value = 'New task';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      submitQuick(input);
      submitQuick(input);
      expect(calls).toBe(1);
      for (const resolve of pending) resolve();
      await tick();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('quick-create input takes focus when opened', async () => {
    const { host, dispose } = mount({ onQuickCreate: async () => {} });
    try {
      openQuickAdd(host, 'Backlog');
      await tick();
      expect(document.activeElement).toBe(quickInput(host, 'Backlog'));
    } finally {
      dispose();
      host.remove();
    }
  });

  test('collapsing a lane closes its open quick-create draft', async () => {
    const { host, dispose } = mount({ onQuickCreate: async () => {} });
    try {
      openQuickAdd(host, 'Backlog');
      expect(host.querySelector('[aria-label="Quick add to Backlog"]')).not.toBeNull();
      const toggle = host.querySelector('[data-lane="backlog"] button');
      if (!(toggle instanceof HTMLElement)) throw new Error('lane toggle missing');
      toggle.click();
      toggle.click();
      await tick();
      expect(host.querySelector('[aria-label="Quick add to Backlog"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('clicking a row selects it', () => {
    const { host, dispose, selected } = mount();
    try {
      (host.querySelector('#task-row-B') as HTMLElement).click();
      expect(selected).toEqual(['B']);
    } finally {
      dispose();
      host.remove();
    }
  });
});
