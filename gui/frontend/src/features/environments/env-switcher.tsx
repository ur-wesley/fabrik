import { For, onMount, splitProps, type JSX } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { toast } from 'solid-sonner';
import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { StatusDot } from '../../components/ui/status-dot';
import { getActiveEnv, isLocalEnv, setActiveEnv } from '../../lib/api/env-runtime';
import { cn } from '../../lib/utils';
import { envStatusLabel, envStatusTone } from './env-status';
import { useEnvironmentsStore } from './use-environments';

export interface EnvSwitcherProps {
  /** Opens Settings → Environments. */
  readonly onManage: () => void;
  /**
   * Test seam: the menu root component. Tests pass a wrapper to observe the props it receives (such as
   * placement). Production code leaves it unset, so the real `DropdownMenuRoot` is used.
   */
  readonly menuRoot?: typeof DropdownMenuRoot;
}

/** Switches to another environment. Selecting the active one is a no-op. */
function selectEnvironment(env: EnvironmentView): void {
  if (env.id === getActiveEnv()) {
    return;
  }
  setActiveEnv(env.id).catch((error: unknown) => {
    toast.error(error instanceof Error ? error.message : 'Could not switch environment');
  });
}

/**
 * Compact footer switcher: the active environment's status dot and name (capped at 16 characters, full
 * name in the tooltip), and a menu that opens upward to change or manage environments.
 */
export function EnvSwitcher(props: EnvSwitcherProps): JSX.Element {
  const store = useEnvironmentsStore();

  onMount(() => {
    void store.refresh();
  });

  // Until the list loads, a remote stays a neutral placeholder rather than claiming This machine.
  const activeLabel = (): string => {
    const env = store.activeEnvironment();
    if (env !== undefined) {
      return env.name;
    }
    return isLocalEnv() ? 'This machine' : 'Remote…';
  };
  const activeTone = (): ReturnType<typeof envStatusTone> =>
    envStatusTone(store.activeEnvironment()?.status ?? 'connected');

  const [local] = splitProps(props, ['menuRoot']);

  // The footer sits at the bottom of the window, so the menu opens upward from its left edge.
  return (
    <Dynamic component={local.menuRoot ?? DropdownMenuRoot} placement="top-start">
      <DropdownMenuTrigger
        as={Button}
        variant="ghost"
        size="sm"
        aria-label={`Environment: ${activeLabel()}`}
        title={activeLabel()}
        data-testid="env-switcher"
        class="h-5 shrink-0 gap-1.5 px-1.5 py-0 text-dense"
      >
        <StatusDot tone={activeTone()} />
        <span class="min-w-0 max-w-[16ch] truncate">{activeLabel()}</span>
        <span class="i-mdi-chevron-down size-3.5 shrink-0 text-muted" aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent class="min-w-64">
        <For each={store.environments()}>
          {(env) => (
            <DropdownMenuItem
              textValue={env.name}
              onSelect={() => selectEnvironment(env)}
              class={cn(env.id === getActiveEnv() && 'font-medium')}
            >
              <span
                class="flex w-full items-center gap-2.5"
                title={env.status_detail === '' ? undefined : env.status_detail}
              >
                <StatusDot tone={envStatusTone(env.status)} />
                <span class="min-w-0 flex-1 truncate">{env.name}</span>
                <span class="shrink-0 text-meta text-muted">{envStatusLabel(env.status)}</span>
              </span>
            </DropdownMenuItem>
          )}
        </For>
        <DropdownMenuSeparator />
        <DropdownMenuItem iconClass="i-mdi-cog-outline" onSelect={() => props.onManage()}>
          Manage environments…
        </DropdownMenuItem>
      </DropdownMenuContent>
    </Dynamic>
  );
}
