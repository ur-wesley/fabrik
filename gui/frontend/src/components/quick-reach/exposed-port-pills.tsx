import { For, Show, splitProps, type JSX } from 'solid-js';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
import type { LauncherExposedPort } from '../../types/quick-reach';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';

export interface ExposedPortPillsProps {
  readonly ports?: readonly LauncherExposedPort[];
  readonly pid?: number;
  readonly maxVisible?: number;
  readonly showPidWhenEmpty?: boolean;
  readonly class?: string;
}

function portTargetUrl(port: LauncherExposedPort): string {
  if (port.url !== undefined && port.url !== '') {
    return port.url;
  }
  return `http://localhost:${port.port}`;
}

export function ExposedPortPills(props: ExposedPortPillsProps): JSX.Element {
  const [local] = splitProps(props, ['ports', 'pid', 'maxVisible', 'showPidWhenEmpty', 'class']);

  const allPorts = (): readonly LauncherExposedPort[] => local.ports ?? [];
  const cap = (): number => local.maxVisible ?? 4;
  const visible = (): readonly LauncherExposedPort[] => allPorts().slice(0, cap());
  const overflowCount = (): number => Math.max(0, allPorts().length - cap());

  return (
    <div class={cn('flex shrink-0 flex-wrap items-center gap-1', local.class)}>
      <For each={visible()}>
        {(ep) => {
          const url = (): string => portTargetUrl(ep);
          return (
            <FastTip label={`Open ${url()} (${ep.address}:${ep.port} · PID ${ep.pid})`}>
              <Button
                variant="ghost"
                size="sm"
                onClick={(e) => {
                  e.stopPropagation();
                  void api.openExternalURL(url());
                }}
                class="h-auto gap-0.5 border-transparent bg-info/15 px-1.5 py-px text-code text-info tnum hover:bg-info/25"
              >
                <span>:{ep.port}</span>
              </Button>
            </FastTip>
          );
        }}
      </For>
      <Show when={overflowCount() > 0}>
        <FastTip
          label={allPorts()
            .map((ep) => `${ep.address}:${ep.port}`)
            .join(', ')}
        >
          <span class="whitespace-nowrap rounded-control bg-info/10 px-1.5 py-px text-code text-info tnum">
            +{overflowCount()}
          </span>
        </FastTip>
      </Show>
      <Show
        when={
          local.showPidWhenEmpty === true &&
          allPorts().length === 0 &&
          local.pid !== undefined &&
          local.pid > 0
        }
      >
        <FastTip label={`Running PID ${local.pid}`}>
          <span class="whitespace-nowrap text-code text-success tnum">PID {local.pid}</span>
        </FastTip>
      </Show>
    </div>
  );
}
