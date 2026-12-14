import { For, Show, splitProps, type JSX } from 'solid-js';
import { Button, type ButtonSize, type ButtonVariant } from '../../components/ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { cn } from '../../lib/utils';
import type { SwarmTarget } from './graph-swarm-links';

export interface SwarmRunMenuProps {
  readonly targets: readonly SwarmTarget[];
  readonly onRunWithSwarm: (agentRef: string) => void;
  readonly label?: string;
  readonly variant?: ButtonVariant;
  readonly size?: ButtonSize;
  readonly triggerClass?: string;
  readonly disabled?: boolean;
}

/** Compact dropdown mapping the Team registry to `Run with Squad / Agent` targets. */
export function SwarmRunMenu(props: SwarmRunMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'targets',
    'onRunWithSwarm',
    'label',
    'variant',
    'size',
    'triggerClass',
    'disabled',
  ]);
  const squads = (): readonly SwarmTarget[] =>
    local.targets.filter((target) => target.kind === 'squad');
  const agents = (): readonly SwarmTarget[] =>
    local.targets.filter((target) => target.kind === 'agent');

  return (
    <Show when={local.targets.length > 0}>
      <DropdownMenuRoot placement="bottom-end">
        <DropdownMenuTrigger
          as={Button}
          variant={local.variant ?? 'outline'}
          size={local.size ?? 'sm'}
          disabled={local.disabled}
          aria-label={local.label ?? 'Run with Squad or Agent'}
          class={cn(
            'gap-1 border-line bg-panel text-meta text-fg hover:border-purple',
            local.triggerClass,
          )}
        >
          <span
            class="i-mdi-account-group-outline size-3.5 shrink-0 text-purple"
            aria-hidden="true"
          />
          <span>{local.label ?? 'Run with'}</span>
          <span class="i-mdi-chevron-down size-3.5 shrink-0 text-muted" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent class="min-w-52" aria-label="Run with Squad or Agent">
          <Show when={squads().length > 0}>
            <For each={squads()}>
              {(target) => (
                <DropdownMenuItem
                  iconClass="i-mdi-account-group-outline"
                  textValue={target.label}
                  onSelect={() => local.onRunWithSwarm(target.ref)}
                >
                  {target.label}
                </DropdownMenuItem>
              )}
            </For>
          </Show>
          <Show when={squads().length > 0 && agents().length > 0}>
            <DropdownMenuSeparator />
          </Show>
          <Show when={agents().length > 0}>
            <For each={agents()}>
              {(target) => (
                <DropdownMenuItem
                  iconClass="i-mdi-account-outline"
                  textValue={target.label}
                  onSelect={() => local.onRunWithSwarm(target.ref)}
                >
                  {target.label}
                </DropdownMenuItem>
              )}
            </For>
          </Show>
        </DropdownMenuContent>
      </DropdownMenuRoot>
    </Show>
  );
}
