import { createEffect, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { extractActionTarget } from '../../lib/launcher';
import { cn, trackSignals } from '../../lib/utils';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import type { QuickReachStack, QuickReachStackAction } from '../../types/quick-reach';
import { QuickReachIcon } from '../quick-reach/quick-reach-icon';
import { QuickReachStackIcon } from '../quick-reach/quick-reach-stack-icon';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';
import { WorkspaceLauncherActionForm } from './workspace-launcher-action-form';

export interface WorkspaceLauncherActionsTabProps {
  readonly stacks: readonly QuickReachStack[];
  readonly selectedStackId: string;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly repoPath: string | null;
  readonly onSelectStack: (id: string) => void;
  readonly onInspectActionLogs?: (actionId: string) => void;
}

export function WorkspaceLauncherActionsTab(props: WorkspaceLauncherActionsTabProps): JSX.Element {
  const [local] = splitProps(props, [
    'stacks',
    'selectedStackId',
    'activeProjectKey',
    'activeProjectLabel',
    'repoPath',
    'onSelectStack',
    'onInspectActionLogs',
  ]);
  const store = useQuickReachStore();

  const [newStackName, setNewStackName] = createSignal('');
  const [newStackScoped, setNewStackScoped] = createSignal(false);
  const [editingAction, setEditingAction] = createSignal<QuickReachStackAction | null>(null);

  createEffect(() => {
    setNewStackScoped(local.activeProjectKey !== '');
  });

  const stackScopeOptions = (stackProjectKey: string): { value: string; label: string }[] => {
    const opts: { value: string; label: string }[] = [{ value: '', label: 'Global' }];
    if (local.activeProjectKey !== '') {
      opts.push({
        value: local.activeProjectKey,
        label: `Project: ${local.activeProjectLabel}`,
      });
    } else if (stackProjectKey.trim() !== '') {
      opts.push({ value: stackProjectKey, label: 'Project-scoped' });
    }
    return opts;
  };

  const selectedStack = (): QuickReachStack | undefined =>
    local.stacks.find((s) => s.id === local.selectedStackId);

  const stackActions = (): QuickReachStackAction[] =>
    store.state
      .actions()
      .filter((a) => a.stack_id === local.selectedStackId)
      .toSorted((a, b) => a.sort_order - b.sort_order);

  const stackRunningCount = (): number =>
    store.state.running().filter((r) => r.stack_id === local.selectedStackId).length;

  createEffect(() => {
    trackSignals(local.selectedStackId);
    setEditingAction(null);
  });

  const handleCreateStack = async (): Promise<void> => {
    const name = newStackName().trim();
    if (name === '') {
      return;
    }
    const created = await store.actions.upsertStack({
      name,
      project_key: newStackScoped() ? local.activeProjectKey : '',
    });
    if (created !== null) {
      setNewStackName('');
      local.onSelectStack(created.id);
    }
  };

  const moveStep = (index: number, delta: -1 | 1): void => {
    const list = stackActions();
    const nextIdx = index + delta;
    if (nextIdx < 0 || nextIdx >= list.length) {
      return;
    }
    const ids = list.map((a) => a.id);
    const [moved] = ids.splice(index, 1);
    if (moved !== undefined) {
      ids.splice(nextIdx, 0, moved);
      void store.actions.reorderStackActions(local.selectedStackId, ids);
    }
  };

  return (
    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 md:grid-cols-[15.5rem_1fr]">
      <div class="flex min-h-0 flex-col gap-2.5 border-r border-line p-1 pr-3">
        <div class="flex items-center gap-2">
          <Input
            value={newStackName()}
            onInput={(e) => setNewStackName(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                void handleCreateStack();
              }
            }}
            placeholder="New stack name…"
            aria-label="New stack name"
            class="h-8 flex-1 text-body"
          />
          <Button
            variant="primary"
            size="sm"
            onClick={() => void handleCreateStack()}
            class="h-8 shrink-0 px-2.5 text-body"
          >
            Add
          </Button>
        </div>

        <Show when={local.activeProjectKey !== ''}>
          <div class="flex items-center gap-1 text-meta">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              onClick={() => setNewStackScoped(true)}
              class={cn(
                'max-w-36 flex-1 cursor-pointer truncate rounded-control border px-2 py-1 font-medium transition-colors',
                newStackScoped()
                  ? 'border-accent bg-accent-bg text-accent-text'
                  : 'border-line bg-panel/40 text-muted hover:text-fg',
              )}
            >
              Project: {local.activeProjectLabel}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              type="button"
              onClick={() => setNewStackScoped(false)}
              class={cn(
                'cursor-pointer rounded-control border px-2 py-1 font-medium transition-colors',
                !newStackScoped()
                  ? 'border-accent bg-accent-bg text-accent-text'
                  : 'border-line bg-panel/40 text-muted hover:text-fg',
              )}
            >
              Global
            </Button>
          </div>
        </Show>

        <ul class="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto p-0.5">
          <For each={local.stacks}>
            {(stk) => {
              const active = (): boolean => stk.id === local.selectedStackId;
              const isScoped = (): boolean => stk.project_key.trim() !== '';
              return (
                <li>
                  <RowButton
                    onClick={() => local.onSelectStack(stk.id)}
                    class={cn(
                      'flex w-full cursor-pointer items-center gap-2 rounded-card border px-2.5 py-2 text-left text-body transition-colors',
                      active()
                        ? 'border-accent bg-accent-bg/50 text-fg'
                        : 'border-card-line bg-card text-muted hover:text-fg',
                    )}
                  >
                    <QuickReachStackIcon
                      stackId={stk.id}
                      customIcon={stk.icon}
                      repoPath={local.repoPath}
                      size="md"
                    />
                    <div class="min-w-0 flex-1">
                      <p class="truncate font-medium text-fg">{stk.name}</p>
                      <p
                        class={cn(
                          'truncate text-body',
                          isScoped() ? 'text-accent-text' : 'text-muted',
                        )}
                      >
                        {isScoped() ? `Project: ${local.activeProjectLabel}` : 'Global'}
                      </p>
                    </div>
                  </RowButton>
                </li>
              );
            }}
          </For>
        </ul>
      </div>

      <Show
        when={selectedStack()}
        fallback={
          <div class="flex items-center justify-center p-8 text-body text-muted">
            Select or create a Workspace Stack to configure steps.
          </div>
        }
      >
        {(stk) => (
          <div class="flex min-h-0 flex-col gap-3 overflow-y-auto p-1 pr-2">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line pb-2.5">
              <div class="flex min-w-0 items-center gap-2.5">
                <QuickReachStackIcon
                  stackId={stk().id}
                  actions={stackActions()}
                  customIcon={stk().icon}
                  repoPath={local.repoPath}
                  size="lg"
                />
                <div class="min-w-0">
                  <h3 class="text-title text-fg">{stk().name}</h3>
                  <p class="text-meta">
                    Use <code class="font-mono">{'${VAR_NAME}'}</code> in paths, args, or working
                    dirs.
                  </p>
                </div>
              </div>
              <div class="flex flex-wrap items-center gap-1.5">
                <Show when={local.activeProjectKey !== '' || stk().project_key.trim() !== ''}>
                  <SelectField
                    value={stk().project_key.trim() !== '' ? stk().project_key : ''}
                    onChange={(nextKey) =>
                      void store.actions.upsertStack({ ...stk(), project_key: nextKey })
                    }
                    aria-label="Stack scope"
                    class="h-8 w-auto text-body"
                    options={stackScopeOptions(stk().project_key)}
                  />
                </Show>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => void store.actions.pinStackToShortcuts(stk())}
                >
                  <span class="i-mdi-pin-outline size-3.5" aria-hidden="true" />
                  Pin
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void store.actions.duplicateStack(stk().id)}
                >
                  Duplicate
                </Button>
                <Show
                  when={stackRunningCount() > 0}
                  fallback={
                    <Button
                      variant="primary"
                      size="sm"
                      onClick={() => void store.actions.launchStack(stk().id, local.repoPath)}
                    >
                      <span class="i-mdi-play size-4" aria-hidden="true" />
                      Start Stack
                    </Button>
                  }
                >
                  <Button
                    variant="danger"
                    size="sm"
                    onClick={() => void store.actions.stopStack(stk().id)}
                  >
                    <span class="i-mdi-stop size-4" aria-hidden="true" />
                    Stop ({stackRunningCount()})
                  </Button>
                </Show>
              </div>
            </div>

            <ul class="flex flex-col gap-1.5">
              <For each={stackActions()}>
                {(ac, index) => {
                  const actionLoc = () => extractActionTarget(ac);
                  return (
                    <li class="flex items-center gap-2 rounded-card border border-card-line bg-card px-2.5 py-1.5 text-body">
                      <span class="tnum w-4 text-center font-mono text-muted">{index() + 1}</span>
                      <QuickReachIcon
                        kind={ac.action_type}
                        target={actionLoc().target}
                        workingDir={actionLoc().workingDir}
                        repoPath={local.repoPath}
                        class="size-8 text-muted"
                      />
                      <div class="min-w-0 flex-1">
                        <p class="truncate font-medium text-fg">{ac.name}</p>
                        <p class="truncate text-code text-muted">
                          {ac.action_type}
                          {ac.detached ? ' · detached' : ' · tracked'}
                          {ac.track_process ? ' · PID' : ''}
                        </p>
                      </div>
                      <Show when={local.onInspectActionLogs !== undefined}>
                        <FastTip label={`View logs for ${ac.name}`}>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={`View logs for ${ac.name}`}
                            onClick={() => local.onInspectActionLogs?.(ac.id)}
                            class="size-7 text-muted hover:text-fg"
                          >
                            <span class="i-mdi-text-box-outline size-3.5" aria-hidden="true" />
                          </Button>
                        </FastTip>
                      </Show>
                      <FastTip label="Run this step">
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={`Run ${ac.name}`}
                          onClick={() =>
                            void store.actions.launchStackAction(stk().id, ac.id, local.repoPath)
                          }
                          class="size-7"
                        >
                          <span class="i-mdi-play size-3.5 text-success" aria-hidden="true" />
                        </Button>
                      </FastTip>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Move ${ac.name} up`}
                        disabled={index() === 0}
                        onClick={() => moveStep(index(), -1)}
                        class="size-7"
                      >
                        <span class="i-mdi-arrow-up size-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Move ${ac.name} down`}
                        disabled={index() === stackActions().length - 1}
                        onClick={() => moveStep(index(), 1)}
                        class="size-7"
                      >
                        <span class="i-mdi-arrow-down size-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Edit ${ac.name}`}
                        onClick={() => setEditingAction(ac)}
                        class="size-7"
                      >
                        <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Delete ${ac.name}`}
                        onClick={() => void store.actions.deleteStackAction(ac.id)}
                        class="size-7 hover:text-danger"
                      >
                        <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
                      </Button>
                    </li>
                  );
                }}
              </For>
            </ul>

            <WorkspaceLauncherActionForm
              stackId={stk().id}
              repoPath={local.repoPath}
              editingAction={editingAction()}
              onSaved={() => setEditingAction(null)}
              onCancelEdit={() => setEditingAction(null)}
            />
          </div>
        )}
      </Show>
    </div>
  );
}
