import { For, Show, splitProps, type JSX } from 'solid-js';
import type {
  LauncherRunningProcess,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { Button } from '../ui/button';
import { QuickReachStackRow } from './quick-reach-stack-row';

export interface QuickReachStacksTabProps {
  readonly stacks: readonly QuickReachStack[];
  readonly actionsForStack: (stackId: string) => QuickReachStackAction[];
  readonly runningForStack: (stackId: string) => readonly LauncherRunningProcess[];
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly repoPath: string | null;
  readonly onLaunchStack: (stack: QuickReachStack) => void;
  readonly onStopStack: (stack: QuickReachStack) => void;
  readonly onStopProcess: (pid: number) => void;
  readonly onLaunchStep: (stack: QuickReachStack, action: QuickReachStackAction) => void;
  readonly onInspectStepLogs: (stack: QuickReachStack, action: QuickReachStackAction) => void;
  readonly onPinToShortcuts: (stack: QuickReachStack) => void;
  readonly onToggleScope: (stack: QuickReachStack) => void;
  readonly onOpenManager: (stack?: QuickReachStack) => void;
  readonly onDuplicateStack: (stack: QuickReachStack) => void;
  readonly onDeleteStack: (stack: QuickReachStack) => void;
}

export function QuickReachStacksTab(props: QuickReachStacksTabProps): JSX.Element {
  const [local] = splitProps(props, [
    'stacks',
    'actionsForStack',
    'runningForStack',
    'activeProjectKey',
    'activeProjectLabel',
    'repoPath',
    'onLaunchStack',
    'onStopStack',
    'onStopProcess',
    'onLaunchStep',
    'onInspectStepLogs',
    'onPinToShortcuts',
    'onToggleScope',
    'onOpenManager',
    'onDuplicateStack',
    'onDeleteStack',
  ]);

  return (
    <div class="flex flex-col gap-2">
      <Show
        when={local.stacks.length > 0}
        fallback={
          <p class="px-2 py-6 text-center text-meta">
            No Workspace Stacks yet — create one to launch multiple binaries, tools &amp; URLs
            together.
          </p>
        }
      >
        <ul class="flex flex-col gap-1.5">
          <For each={local.stacks}>
            {(stk) => (
              <QuickReachStackRow
                stack={stk}
                actions={local.actionsForStack(stk.id)}
                running={local.runningForStack(stk.id)}
                activeProjectKey={local.activeProjectKey}
                activeProjectLabel={local.activeProjectLabel}
                repoPath={local.repoPath}
                onLaunchStack={local.onLaunchStack}
                onStopStack={local.onStopStack}
                onStopProcess={local.onStopProcess}
                onLaunchStep={local.onLaunchStep}
                onInspectStepLogs={local.onInspectStepLogs}
                onPinToShortcuts={local.onPinToShortcuts}
                onToggleScope={local.onToggleScope}
                onOpenManager={(s) => local.onOpenManager(s)}
                onDuplicateStack={local.onDuplicateStack}
                onDeleteStack={local.onDeleteStack}
              />
            )}
          </For>
        </ul>
      </Show>
      <Button
        variant="secondary"
        size="sm"
        onClick={() => local.onOpenManager()}
        class="h-8 w-full text-body"
      >
        <span class="i-mdi-tune size-3.5" aria-hidden="true" />
        Open Workspace Launcher
      </Button>
    </div>
  );
}
