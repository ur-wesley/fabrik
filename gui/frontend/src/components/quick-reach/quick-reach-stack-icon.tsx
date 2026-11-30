import { createMemo, For, Show, splitProps, type JSX } from 'solid-js';
import { extractActionTarget, resolveQuickReachIcon } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import type { QuickReachStackAction } from '../../types/quick-reach';
import { QuickReachIcon } from './quick-reach-icon';

export interface QuickReachStackIconProps {
  readonly stackId: string;
  readonly actions?: readonly QuickReachStackAction[];
  readonly customIcon?: string;
  readonly repoPath?: string | null;
  readonly size?: 'sm' | 'md' | 'lg';
  readonly class?: string;
}

const CONTAINER_SIZES: Readonly<Record<'sm' | 'md' | 'lg', string>> = {
  sm: 'size-6',
  md: 'size-8',
  lg: 'size-9',
};

const ICON_SIZES: Readonly<Record<'sm' | 'md' | 'lg', string>> = {
  sm: 'size-3',
  md: 'size-3.5',
  lg: 'size-4',
};

const SINGLE_TILE_SIZES: Readonly<Record<'sm' | 'md' | 'lg', string>> = {
  sm: 'size-5',
  md: 'size-6',
  lg: 'size-7',
};

const SLOT_LAYOUTS: Readonly<
  Record<'sm' | 'md' | 'lg', Readonly<Record<number, readonly string[]>>>
> = {
  sm: {
    1: ['left-0.5 top-0.5 size-5'],
    2: ['left-0 top-0 z-0 size-3.5 opacity-90', 'bottom-0 right-0 z-10 size-4'],
    3: [
      'left-0 top-0 z-0 size-3.5 opacity-85',
      'left-1 top-1 z-10 size-3.5 opacity-95',
      'bottom-0 right-0 z-20 size-3.5',
    ],
  },
  md: {
    1: ['left-0.5 top-0.5 size-7'],
    2: ['left-0 top-0 z-0 size-5 opacity-90', 'bottom-0 right-0 z-10 size-5'],
    3: [
      'left-0 top-0 z-0 size-4 opacity-85',
      'left-2 top-2 z-10 size-4 opacity-95',
      'bottom-0 right-0 z-20 size-4',
    ],
  },
  lg: {
    1: ['left-0.5 top-0.5 size-8'],
    2: ['left-0 top-0 z-0 size-5 opacity-90', 'bottom-0 right-0 z-10 size-6'],
    3: [
      'left-0 top-0 z-0 size-5 opacity-85',
      'left-2 top-2 z-10 size-5 opacity-95',
      'bottom-0 right-0 z-20 size-5',
    ],
  },
};

function tileSlotClass(size: 'sm' | 'md' | 'lg', total: number, index: number): string {
  const byCount = SLOT_LAYOUTS[size];
  const slots = byCount[total] ?? byCount[3] ?? [];
  return slots[index] ?? 'left-0 top-0 size-4';
}

export function QuickReachStackIcon(props: QuickReachStackIconProps): JSX.Element {
  const [local] = splitProps(props, [
    'stackId',
    'actions',
    'customIcon',
    'repoPath',
    'size',
    'class',
  ]);
  const store = useQuickReachStore();

  const sizeKey = (): 'sm' | 'md' | 'lg' => local.size ?? 'lg';
  const customOverride = (): string => {
    const trimmed = (local.customIcon ?? '').trim();
    return trimmed === 'i-mdi-layers-outline' ? '' : trimmed;
  };

  const previewSteps = createMemo((): readonly QuickReachStackAction[] => {
    const source =
      local.actions !== undefined
        ? [...local.actions]
        : store.state.actions().filter((a) => a.stack_id === local.stackId);
    const ordered = source.toSorted((a, b) => a.sort_order - b.sort_order);
    const nonDelays = ordered.filter((a) => a.action_type !== 'delay');
    const chosen = nonDelays.length > 0 ? nonDelays : ordered;
    return chosen.slice(0, 3);
  });

  const totalSteps = (): number => previewSteps().length;
  const multiTileSize = (): string =>
    totalSteps() === 1 ? SINGLE_TILE_SIZES[sizeKey()] : ICON_SIZES[sizeKey()];

  const fallbackClass = (): string =>
    resolveQuickReachIcon({
      kind: 'stack',
      target: local.stackId,
      customIcon: local.customIcon,
    });

  return (
    <Show
      when={customOverride() === '' && totalSteps() > 0}
      fallback={
        <span
          class={cn(fallbackClass(), CONTAINER_SIZES[sizeKey()], 'shrink-0', local.class)}
          aria-hidden="true"
        />
      }
    >
      <div
        aria-hidden="true"
        class={cn('relative shrink-0', CONTAINER_SIZES[sizeKey()], local.class)}
      >
        <For each={previewSteps()}>
          {(step, idx) => {
            const loc = () => extractActionTarget(step);
            return (
              <span
                class={cn(
                  'absolute flex items-center justify-center overflow-hidden rounded-control border border-card-line bg-card p-px shadow-xs',
                  tileSlotClass(sizeKey(), totalSteps(), idx()),
                )}
              >
                <QuickReachIcon
                  kind={step.action_type}
                  target={loc().target}
                  workingDir={loc().workingDir}
                  repoPath={local.repoPath}
                  class={cn('rounded-control', multiTileSize())}
                />
              </span>
            );
          }}
        </For>
      </div>
    </Show>
  );
}
