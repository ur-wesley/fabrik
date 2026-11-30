import { Show, splitProps, type JSX } from 'solid-js';
import { resolveAccentClasses } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type {
  QuickReachItem,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import type { TooltipPlacement } from '../ui/tooltip';
import { QuickReachIcon } from './quick-reach-icon';
import { QuickReachStackIcon } from './quick-reach-stack-icon';

export interface QuickReachMiniItemButtonProps {
  readonly item: QuickReachItem;
  readonly repoPath: string | null;
  readonly running?: boolean;
  readonly tooltipPlacement?: TooltipPlacement;
  readonly class?: string;
  readonly dotClass?: string;
  readonly onLaunch: (item: QuickReachItem) => void;
}

export function QuickReachMiniItemButton(props: QuickReachMiniItemButtonProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'repoPath',
    'running',
    'tooltipPlacement',
    'class',
    'dotClass',
    'onLaunch',
  ]);
  const accent = (): ReturnType<typeof resolveAccentClasses> =>
    resolveAccentClasses(local.item.color);

  return (
    <FastTip
      label={`${local.item.label} · ${local.item.target}`}
      placement={local.tooltipPlacement ?? 'right'}
    >
      <Button
        variant="ghost"
        size="icon"
        aria-label={`Quick launch ${local.item.label}`}
        onClick={() => local.onLaunch(local.item)}
        class={cn('relative size-7 shrink-0', local.class)}
      >
        <Show
          when={local.item.kind === 'stack' && local.item.stack_id !== ''}
          fallback={
            <QuickReachIcon
              kind={local.item.kind}
              target={local.item.target}
              workingDir={local.item.working_dir}
              customIcon={local.item.icon}
              repoPath={local.repoPath}
            />
          }
        >
          <QuickReachStackIcon
            stackId={local.item.stack_id}
            customIcon={local.item.icon}
            repoPath={local.repoPath}
            size="sm"
          />
        </Show>
        <Show when={local.running === true || local.item.color !== 'default'}>
          <span
            class={cn(
              'absolute right-0.5 top-0.5 size-1.5 rounded-pill',
              local.dotClass,
              local.running === true ? 'bg-success' : accent().dotClass,
            )}
          />
        </Show>
      </Button>
    </FastTip>
  );
}

export interface QuickReachMiniStackButtonProps {
  readonly stack: QuickReachStack;
  readonly actions: readonly QuickReachStackAction[];
  readonly runningCount: number;
  readonly repoPath: string | null;
  readonly tooltipPlacement?: TooltipPlacement;
  readonly class?: string;
  readonly onLaunch: (stack: QuickReachStack) => void;
  readonly onStop: (stack: QuickReachStack) => void;
}

export function QuickReachMiniStackButton(props: QuickReachMiniStackButtonProps): JSX.Element {
  const [local] = splitProps(props, [
    'stack',
    'actions',
    'runningCount',
    'repoPath',
    'tooltipPlacement',
    'class',
    'onLaunch',
    'onStop',
  ]);
  const accent = (): ReturnType<typeof resolveAccentClasses> =>
    resolveAccentClasses(local.stack.color);
  const isRunning = (): boolean => local.runningCount > 0;
  const tipLabel = (): string =>
    isRunning()
      ? `Stop ${local.stack.name} (${local.runningCount} running)`
      : `Start ${local.stack.name}`;
  const ariaLabel = (): string =>
    isRunning() ? `Stop stack ${local.stack.name}` : `Quick launch stack ${local.stack.name}`;

  return (
    <FastTip label={tipLabel()} placement={local.tooltipPlacement ?? 'right'}>
      <Button
        variant="ghost"
        size="icon"
        aria-label={ariaLabel()}
        onClick={() => (isRunning() ? local.onStop(local.stack) : local.onLaunch(local.stack))}
        class={cn('relative size-7 shrink-0', local.class)}
      >
        <QuickReachStackIcon
          stackId={local.stack.id}
          actions={local.actions}
          customIcon={local.stack.icon}
          repoPath={local.repoPath}
          size="sm"
        />
        <Show when={isRunning() || local.stack.color !== 'default'}>
          <span
            class={cn(
              'absolute right-0.5 top-0.5 size-1.5 rounded-pill',
              isRunning() ? 'bg-success' : accent().dotClass,
            )}
          />
        </Show>
      </Button>
    </FastTip>
  );
}
