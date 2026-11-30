import { afterEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { TrackerControlsBar, type EnqueueKind } from './tracker-controls-bar';
import type { TrackerStatusFilter } from './tracker-model';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof TrackerControlsBar>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('TrackerControlsBar', () => {
  test('uses uniform control heights, segmented status filter, and triggers callbacks', () => {
    const events: string[] = [];
    const [statusFilter, setStatusFilter] = createSignal<TrackerStatusFilter>('all');
    const [worktreeMode, setWorktreeMode] = createSignal(false);
    const [enqueueKind] = createSignal<EnqueueKind>('build');

    const root = mount(() => (
      <TrackerControlsBar
        statusFilter={statusFilter()}
        sequentialCount={5}
        queuedCount={2}
        runningCount={0}
        finishedCount={1}
        paused={false}
        busy={false}
        provider="opencode"
        providerOptions={[{ value: 'opencode', label: 'OpenCode' }]}
        model="gpt-5"
        modelOptions={[{ value: 'gpt-5', label: 'GPT-5' }]}
        orchestrator="orchestrator"
        allowedSubagents={['explore', 'builder', 'tester', 'reviewer']}
        subagentModels={{}}
        fastSubagentModel=""
        allProvidersDisabled={false}
        enqueueKind={enqueueKind()}
        worktreeMode={worktreeMode()}
        dependsOnId=""
        dependsOnOptions={[{ value: '', label: 'None' }]}
        onStatusFilterChange={(next) => {
          events.push(`status:${next}`);
          setStatusFilter(next);
        }}
        onProviderChange={() => undefined}
        onModelChange={() => undefined}
        onOrchestrationChange={() => undefined}
        onEnqueueKindChange={() => undefined}
        onToggleWorktreeMode={() => {
          events.push('worktree');
          setWorktreeMode((prev) => !prev);
        }}
        onDependsOnChange={() => undefined}
        onRunQueue={() => events.push('run')}
        onPauseQueue={() => events.push('pause')}
        onEnqueue={(kind) => events.push(`enqueue:${kind}`)}
        onClearFinished={() => events.push('clear')}
      />
    ));

    const statusGroup = root.querySelector('[aria-label="Queue status filter"]');
    expect(statusGroup).not.toBeNull();
    const failedOption = Array.from(
      statusGroup?.querySelectorAll<HTMLElement>('div.rounded-control') ?? [],
    ).find((el) => el.textContent === 'Failed');
    expect(failedOption).toBeDefined();
    failedOption?.click();
    expect(events).toContain('status:issues');

    const configToolbar = root.querySelector('[role="toolbar"][aria-label="Build configuration"]');
    const actionsToolbar = root.querySelector('[role="toolbar"][aria-label="Queue actions"]');
    expect(configToolbar).not.toBeNull();
    expect(actionsToolbar).not.toBeNull();
    expect(configToolbar?.classList.contains('divide-x')).toBe(true);
    expect(configToolbar?.classList.contains('border')).toBe(true);

    const modelBtn = configToolbar?.querySelector('button[aria-label="Select model"]');
    const kindSelect = configToolbar?.querySelector('button[aria-label="Queue job kind"]');
    const orchestratorBtn = configToolbar?.querySelector(
      'button[aria-label="Select build orchestrator and subagents"]',
    );
    const worktreeBtn = Array.from(configToolbar?.querySelectorAll('button') ?? []).find((b) =>
      b.textContent?.includes('Worktree'),
    );

    expect(modelBtn?.classList.contains('h-control-md')).toBe(true);
    expect(modelBtn?.classList.contains('rounded-none')).toBe(true);
    expect(modelBtn?.classList.contains('border-0')).toBe(true);
    expect(kindSelect?.classList.contains('h-control-md')).toBe(true);
    expect(kindSelect?.classList.contains('rounded-none')).toBe(true);
    expect(kindSelect?.classList.contains('border-0')).toBe(true);
    expect(orchestratorBtn?.classList.contains('h-control-md')).toBe(true);
    expect(orchestratorBtn?.classList.contains('rounded-none')).toBe(true);
    expect(orchestratorBtn?.classList.contains('border-0')).toBe(true);
    expect(worktreeBtn?.classList.contains('h-control-md')).toBe(true);
    expect(worktreeBtn?.classList.contains('rounded-none')).toBe(true);
    expect(worktreeBtn?.classList.contains('border-0')).toBe(true);
    expect(worktreeBtn?.getAttribute('aria-pressed')).toBe('false');

    (worktreeBtn as HTMLButtonElement | undefined)?.click();
    expect(events).toContain('worktree');
    expect(worktreeBtn?.getAttribute('aria-pressed')).toBe('true');

    const executionGroup = actionsToolbar?.querySelector(
      '[role="group"][aria-label="Queue execution"]',
    );
    expect(executionGroup?.classList.contains('divide-x')).toBe(true);

    const actionButtons = Array.from(actionsToolbar?.querySelectorAll('button') ?? []);
    for (const btn of actionButtons) {
      expect(btn.classList.contains('h-control-md')).toBe(true);
    }

    actionButtons.find((b) => b.textContent?.includes('Run Queue'))?.click();
    actionButtons.find((b) => b.textContent?.includes('Enqueue'))?.click();
    actionButtons.find((b) => b.textContent?.includes('Clear'))?.click();

    expect(events).toEqual(['status:issues', 'worktree', 'run', 'enqueue:build', 'clear']);
  });
});
