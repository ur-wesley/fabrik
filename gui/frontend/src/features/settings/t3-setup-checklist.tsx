import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import type { T3EngineStatusView } from './t3-engine-card-helpers';

export interface T3SetupChecklistAction {
  readonly label: string;
  readonly onClick: () => void;
  readonly disabled?: boolean;
  readonly busy?: boolean;
  readonly testId?: string;
}

export interface T3SetupChecklistProps {
  readonly status?: T3EngineStatusView | null;
  readonly loading?: boolean;
  readonly providerReadyCount?: number;
  readonly hasReadyProvider?: boolean;
  readonly mcpWired?: boolean;
  readonly repoPath?: string;
  readonly runtimeAction?: T3SetupChecklistAction;
  readonly providerAction?: T3SetupChecklistAction;
  readonly mcpAction?: T3SetupChecklistAction;
  readonly class?: string;
}

type ChecklistStepState = 'ready' | 'attention' | 'pending';

interface ChecklistStep {
  readonly testId: string;
  readonly title: string;
  readonly detail: string;
  readonly state: ChecklistStepState;
  readonly errorTone?: boolean;
  readonly action?: T3SetupChecklistAction;
}

function stepIconClass(state: ChecklistStepState, errorTone?: boolean): string {
  if (state === 'ready') {
    return 'i-mdi-check-circle text-success';
  }
  if (state === 'attention') {
    return errorTone === true
      ? 'i-mdi-alert-circle text-danger'
      : 'i-mdi-alert-circle text-warning';
  }
  return 'i-mdi-circle-outline text-muted';
}

function resolveRuntimeStep(
  status: T3EngineStatusView | null | undefined,
  loading: boolean,
  action: T3SetupChecklistAction | undefined,
): ChecklistStep {
  const state = status?.state ?? null;
  if (state === 'running') {
    return {
      testId: 't3-setup-step-runtime',
      title: 'T3 Code runtime',
      detail: 'Installed and running',
      state: 'ready',
      action,
    };
  }
  if (state === 'not_installed') {
    return {
      testId: 't3-setup-step-runtime',
      title: 'T3 Code runtime',
      detail: 'Not installed on this machine',
      state: 'attention',
      action,
    };
  }
  if (state === 'stopped') {
    return {
      testId: 't3-setup-step-runtime',
      title: 'T3 Code runtime',
      detail: 'Engine is stopped',
      state: 'attention',
      action,
    };
  }
  if (state === 'error') {
    const err = (status?.lastError ?? '').trim();
    return {
      testId: 't3-setup-step-runtime',
      title: 'T3 Code runtime',
      detail: err !== '' ? err : 'Engine reported an error',
      state: 'attention',
      errorTone: true,
      action,
    };
  }
  const detail = state === 'starting' ? 'Starting runtime…' : 'Status unknown';
  return {
    testId: 't3-setup-step-runtime',
    title: 'T3 Code runtime',
    detail: loading && state === null ? 'Checking runtime…' : detail,
    state: 'pending',
    action,
  };
}

function resolveProviderStep(
  hasReadyProvider: boolean | undefined,
  providerReadyCount: number | undefined,
  action: T3SetupChecklistAction | undefined,
): ChecklistStep {
  if (hasReadyProvider === true || (providerReadyCount !== undefined && providerReadyCount > 0)) {
    const detail =
      providerReadyCount !== undefined && providerReadyCount > 0
        ? `${providerReadyCount} provider${providerReadyCount === 1 ? '' : 's'} ready`
        : 'At least one provider ready';
    return {
      testId: 't3-setup-step-provider',
      title: 'AI provider ready',
      detail,
      state: 'ready',
      action,
    };
  }
  if (hasReadyProvider === false || providerReadyCount === 0) {
    return {
      testId: 't3-setup-step-provider',
      title: 'AI provider ready',
      detail: 'Enable and authenticate an AI provider',
      state: 'attention',
      action,
    };
  }
  return {
    testId: 't3-setup-step-provider',
    title: 'AI provider ready',
    detail: 'Checking configured providers…',
    state: 'pending',
    action,
  };
}

function resolveMcpStep(
  mcpWired: boolean | undefined,
  status: T3EngineStatusView | null | undefined,
  repoPath: string,
  action: T3SetupChecklistAction | undefined,
): ChecklistStep {
  const wired = mcpWired ?? status?.mcpWired;
  if (wired === true) {
    return {
      testId: 't3-setup-step-mcp',
      title: 'Fabrik MCP wired',
      detail: 'Fabrik MCP tools available',
      state: 'ready',
      action,
    };
  }
  if (wired === false) {
    const noRepo = repoPath.trim() === '' && mcpWired === undefined;
    return {
      testId: 't3-setup-step-mcp',
      title: 'Fabrik MCP wired',
      detail: noRepo ? 'Select a repository to wire Fabrik MCP' : 'Not wired for active repository',
      state: 'attention',
      action,
    };
  }
  return {
    testId: 't3-setup-step-mcp',
    title: 'Fabrik MCP wired',
    detail: 'Checking MCP wiring…',
    state: 'pending',
    action,
  };
}

/**
 * Compact 3-step readiness checklist for T3 Code setup. Collapses to a single
 * green strip when runtime, provider, and Fabrik MCP checks all pass.
 */
export function T3SetupChecklist(props: T3SetupChecklistProps): JSX.Element {
  const [local] = splitProps(props, [
    'status',
    'loading',
    'providerReadyCount',
    'hasReadyProvider',
    'mcpWired',
    'repoPath',
    'runtimeAction',
    'providerAction',
    'mcpAction',
    'class',
  ]);

  const steps = createMemo<readonly ChecklistStep[]>(() => [
    resolveRuntimeStep(local.status, local.loading === true, local.runtimeAction),
    resolveProviderStep(local.hasReadyProvider, local.providerReadyCount, local.providerAction),
    resolveMcpStep(local.mcpWired, local.status, local.repoPath ?? '', local.mcpAction),
  ]);

  const allReady = createMemo<boolean>(() => steps().every((step) => step.state === 'ready'));

  return (
    <Show
      when={!allReady()}
      fallback={
        <div
          data-testid="t3-setup-checklist-ready"
          class={cn(
            'flex items-center gap-2 border-b border-line bg-success/10 px-4 py-2 text-meta font-medium text-success',
            local.class,
          )}
        >
          <span class="i-mdi-check-circle size-4 shrink-0" aria-hidden="true" />
          <span>Ready for T3 Code</span>
        </div>
      }
    >
      <div
        data-testid="t3-setup-checklist"
        class={cn('divide-y divide-line border-b border-line', local.class)}
      >
        <For each={steps()}>
          {(step) => (
            <div
              class="flex items-center justify-between gap-3 px-4 py-2"
              data-testid={step.testId}
            >
              <div class="flex min-w-0 items-center gap-2.5">
                <span
                  class={cn('size-4 shrink-0', stepIconClass(step.state, step.errorTone))}
                  aria-hidden="true"
                />
                <div class="min-w-0">
                  <span class="text-body-strong text-fg">{step.title}</span>
                  <span class="ml-2 text-meta text-muted">{step.detail}</span>
                </div>
              </div>
              <Show when={step.action !== undefined && step.state !== 'ready'}>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  disabled={step.action?.disabled}
                  onClick={() => step.action?.onClick()}
                  data-testid={step.action?.testId}
                >
                  <Show when={step.action?.busy === true}>
                    <Spinner size="xs" />
                  </Show>
                  <span>{step.action?.label}</span>
                </Button>
              </Show>
            </div>
          )}
        </For>
      </div>
    </Show>
  );
}
