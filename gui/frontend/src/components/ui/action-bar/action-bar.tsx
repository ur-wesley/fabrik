import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  splitProps,
  type JSX,
} from 'solid-js';
import { cn } from '../../../lib/utils';
import { glassSurfaceClass } from '../glass-surface';
import { ActionBarButton } from './action-bar-button';
import { ActionBarContext } from './action-bar-context';
import { computeActionBarOverflow } from './action-bar-overflow';
import { ActionBarOverflowMenu } from './action-bar-overflow-menu';
import { ActionBarSeparator } from './action-bar-separator';
import type {
  ActionBarAlign,
  ActionBarDensity,
  ActionBarItem,
  ActionBarLayout,
  ActionBarVariant,
} from './action-bar-types';

export interface ActionBarProps extends JSX.HTMLAttributes<HTMLDivElement> {
  readonly variant?: ActionBarVariant;
  readonly density?: ActionBarDensity;
  readonly layout?: ActionBarLayout;
  readonly align?: ActionBarAlign;
  /** Render declarative `items` inside a single joined capsule with hairline dividers. */
  readonly joined?: boolean;
  /** Container width (px) below which icon+label auto-collapse buttons hide labels. `0` disables. */
  readonly compactBelow?: number;
  /** Optional declarative action items (enables automatic `layout="overflow"` measurement). */
  readonly items?: readonly ActionBarItem[];
  readonly overflowLabel?: string;
  readonly leading?: JSX.Element;
  readonly trailing?: JSX.Element;
  readonly class?: string;
  readonly children?: JSX.Element;
}

const VARIANT_CLASSES: Record<ActionBarVariant, string> = {
  plain: '',
  bar: 'border-b border-line bg-panel/30 px-3 py-1.5',
  footer: 'border-t border-line bg-panel/25 px-3 py-2',
  tray: 'rounded-control bg-fg/5 p-1',
  floating: glassSurfaceClass({ class: 'px-1.5 py-1' }),
  attached: 'gap-0 rounded-control border border-line bg-panel/60 divide-x divide-line/65',
};

const LAYOUT_CLASSES: Record<ActionBarLayout, string> = {
  wrap: 'flex-wrap',
  overflow: 'flex-nowrap overflow-hidden',
  scroll: 'flex-nowrap overflow-x-auto no-scrollbar',
};

const ALIGN_CLASSES: Record<ActionBarAlign, string> = {
  start: 'justify-start',
  between: 'justify-between',
  end: 'justify-end',
};

const DEFAULT_COMPACT_BELOW_PX = 380;
const ITEM_GAP_PX = 6;
const ATTACHED_DIVIDER_PX = 1;

function readElementWidth(el: HTMLElement | undefined): number {
  if (el === undefined) {
    return 0;
  }
  const rectWidth = el.getBoundingClientRect().width;
  if (rectWidth > 0) {
    return rectWidth;
  }
  return el.offsetWidth || el.clientWidth || 0;
}

function readHorizontalPadding(el: HTMLElement): number {
  if (typeof getComputedStyle !== 'function') {
    return 0;
  }
  const style = getComputedStyle(el);
  const left = Number.parseFloat(style.paddingLeft) || 0;
  const right = Number.parseFloat(style.paddingRight) || 0;
  return left + right;
}

function sameNumbers(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) {
    return false;
  }
  for (let i = 0; i < a.length; i += 1) {
    if (a[i] !== b[i]) {
      return false;
    }
  }
  return true;
}

function measureButtonClass(density: ActionBarDensity, item: ActionBarItem): string {
  const iconOnly =
    item.icon !== undefined && item.collapseLabel === 'always' && item.badge === undefined;
  if (density === 'sm') {
    return iconOnly ? 'size-control-sm px-0 gap-1 text-meta' : 'h-control-sm px-2 gap-1 text-meta';
  }
  return iconOnly
    ? 'size-control-md px-0 gap-1.5 text-meta'
    : 'h-control-md px-2.5 gap-1.5 text-meta';
}

function itemHasSeparatorBefore(items: readonly ActionBarItem[], index: number): boolean {
  if (index <= 0) {
    return false;
  }
  const prevGroup = items[index - 1]?.group ?? '';
  const currGroup = items[index]?.group ?? '';
  return prevGroup !== '' && currGroup !== '' && prevGroup !== currGroup;
}

/**
 * Width-aware horizontal row for actions, filters, and toolbar controls.
 * Provides consistent control heights via context, collapses secondary icon
 * labels in narrow panes, joins segments seamlessly in `attached` / `joined`
 * modes, and optionally moves overflowing declarative items into a `···` menu.
 */
export function ActionBar(props: ActionBarProps): JSX.Element {
  const [local, rest] = splitProps(props, [
    'variant',
    'density',
    'layout',
    'align',
    'joined',
    'compactBelow',
    'items',
    'overflowLabel',
    'leading',
    'trailing',
    'class',
    'children',
  ]);

  let rootRef: HTMLDivElement | undefined;
  let leadingRef: HTMLDivElement | undefined;
  let trailingRef: HTMLDivElement | undefined;
  let measureRowRef: HTMLDivElement | undefined;

  const [containerWidth, setContainerWidth] = createSignal<number | null>(null);
  const [availableOverflowWidth, setAvailableOverflowWidth] = createSignal(0);
  const [measuredWidths, setMeasuredWidths] = createSignal<readonly number[]>([]);

  const variant = (): ActionBarVariant => local.variant ?? 'plain';
  const density = (): ActionBarDensity => local.density ?? 'md';
  const layout = (): ActionBarLayout => local.layout ?? 'wrap';
  const align = (): ActionBarAlign => local.align ?? 'start';
  const isAttachedBar = (): boolean => variant() === 'attached';
  const itemsAreAttached = (): boolean => isAttachedBar() || local.joined === true;

  const effectiveLayoutClass = (): string => {
    if (isAttachedBar() && layout() !== 'overflow') {
      return 'flex-nowrap overflow-x-auto no-scrollbar';
    }
    return LAYOUT_CLASSES[layout()];
  };

  const compact = (): boolean => {
    const threshold = local.compactBelow ?? DEFAULT_COMPACT_BELOW_PX;
    const width = containerWidth();
    return threshold > 0 && width !== null && width > 0 && width < threshold;
  };

  const visibleItems = createMemo<readonly ActionBarItem[]>(() =>
    (local.items ?? []).filter((item) => item.hidden !== true),
  );

  const syncMeasurements = (): void => {
    const root = rootRef;
    if (root === undefined) {
      return;
    }
    const totalWidth = Math.round(readElementWidth(root));
    setContainerWidth((prev) => (prev === totalWidth ? prev : totalWidth));

    if (layout() !== 'overflow' || measureRowRef === undefined) {
      return;
    }

    const padding = readHorizontalPadding(root);
    const leadingW =
      leadingRef !== undefined ? Math.ceil(readElementWidth(leadingRef)) + ITEM_GAP_PX : 0;
    const trailingW =
      trailingRef !== undefined ? Math.ceil(readElementWidth(trailingRef)) + ITEM_GAP_PX : 0;
    const budget = Math.max(0, totalWidth - padding - leadingW - trailingW);
    setAvailableOverflowWidth((prev) => (prev === budget ? prev : budget));

    const nodes = measureRowRef.querySelectorAll<HTMLElement>('[data-measure-item]');
    const nextWidths: number[] = [];
    for (let i = 0; i < nodes.length; i += 1) {
      const node = nodes[i];
      nextWidths.push(node !== undefined ? Math.ceil(readElementWidth(node)) : 0);
    }
    setMeasuredWidths((prev) => (sameNumbers(prev, nextWidths) ? prev : nextWidths));
  };

  onMount(() => {
    syncMeasurements();
    const el = rootRef;
    if (el === undefined || typeof ResizeObserver !== 'function') {
      return;
    }
    const observer = new ResizeObserver(() => {
      syncMeasurements();
    });
    observer.observe(el);
    onCleanup(() => {
      observer.disconnect();
    });
  });

  createEffect(() => {
    void visibleItems();
    void density();
    void layout();
    void itemsAreAttached();
    void containerWidth();
    queueMicrotask(syncMeasurements);
  });

  const overflowSplit = createMemo(() => {
    const all = visibleItems();
    if (layout() !== 'overflow') {
      return { visible: all, overflow: [] as readonly ActionBarItem[] };
    }
    const widths = measuredWidths();
    if (widths.length !== all.length) {
      return { visible: all, overflow: [] as readonly ActionBarItem[] };
    }
    const pinnedIndices = new Set<number>();
    for (let i = 0; i < all.length; i += 1) {
      if (all[i]?.priority === 'primary') {
        pinnedIndices.add(i);
      }
    }
    const split = computeActionBarOverflow({
      containerWidth: availableOverflowWidth(),
      itemWidths: widths,
      pinnedIndices,
      gap: itemsAreAttached() ? ATTACHED_DIVIDER_PX : ITEM_GAP_PX,
      overflowTriggerWidth: density() === 'sm' ? 26 : 30,
    });
    return {
      visible: split.visibleIndices
        .map((idx) => all[idx])
        .filter((item): item is ActionBarItem => item !== undefined),
      overflow: split.overflowIndices
        .map((idx) => all[idx])
        .filter((item): item is ActionBarItem => item !== undefined),
    };
  });

  const renderedItems = createMemo(() => overflowSplit().visible);
  const overflowItems = createMemo(() => overflowSplit().overflow);

  const renderDeclarativeItems = (): JSX.Element => (
    <>
      <For each={renderedItems()}>
        {(item, index) => (
          <>
            <Show when={!itemsAreAttached() && itemHasSeparatorBefore(renderedItems(), index())}>
              <ActionBarSeparator />
            </Show>
            <ActionBarButton
              label={item.label}
              tooltip={item.tooltip}
              shortcut={item.shortcut}
              hotkey={item.hotkey}
              icon={item.icon}
              iconClass={item.iconClass}
              badge={item.badge}
              variant={item.variant}
              active={item.active}
              disabled={item.disabled}
              loading={item.loading}
              collapseLabel={item.collapseLabel}
              onClick={() => item.onClick()}
            />
          </>
        )}
      </For>
      <Show when={overflowItems().length > 0}>
        <ActionBarOverflowMenu
          items={overflowItems()}
          density={density()}
          label={local.overflowLabel ?? 'More actions'}
        />
      </Show>
    </>
  );

  return (
    <ActionBarContext.Provider
      value={{
        density,
        compact,
        containerWidth,
        inAttachedGroup: isAttachedBar,
      }}
    >
      <div
        ref={(el) => {
          rootRef = el;
        }}
        role={rest.role ?? 'toolbar'}
        aria-orientation="horizontal"
        data-density={density()}
        data-compact={compact() ? 'true' : 'false'}
        {...rest}
        class={cn(
          'relative flex min-w-0 w-full shrink-0 items-center gap-1.5',
          VARIANT_CLASSES[variant()],
          effectiveLayoutClass(),
          ALIGN_CLASSES[align()],
          local.class,
        )}
      >
        <Show when={local.leading !== undefined}>
          <div
            ref={(el) => {
              leadingRef = el;
            }}
            class="flex shrink-0 items-center gap-1.5"
          >
            {local.leading}
          </div>
        </Show>

        <Show when={visibleItems().length > 0}>
          <Show
            when={local.joined === true && !isAttachedBar()}
            fallback={renderDeclarativeItems()}
          >
            <ActionBarContext.Provider
              value={{
                density,
                compact,
                containerWidth,
                inAttachedGroup: () => true,
              }}
            >
              <div class="inline-flex min-w-0 max-w-full items-center overflow-hidden rounded-control border border-line bg-panel/60 divide-x divide-line/65">
                {renderDeclarativeItems()}
              </div>
            </ActionBarContext.Provider>
          </Show>
        </Show>

        {local.children}

        <Show when={local.trailing !== undefined}>
          <div
            ref={(el) => {
              trailingRef = el;
            }}
            class="ml-auto flex shrink-0 items-center gap-1.5"
          >
            {local.trailing}
          </div>
        </Show>

        <Show when={layout() === 'overflow' && visibleItems().length > 0}>
          <div
            ref={(el) => {
              measureRowRef = el;
            }}
            aria-hidden="true"
            class={cn(
              'pointer-events-none invisible absolute top-0 left-0 flex items-center whitespace-nowrap',
              itemsAreAttached() ? 'gap-0' : 'gap-1.5',
            )}
          >
            <For each={visibleItems()}>
              {(item) => (
                <span
                  data-measure-item={item.id}
                  class={cn(
                    'inline-flex shrink-0 items-center font-medium',
                    measureButtonClass(density(), item),
                  )}
                >
                  <Show when={item.icon !== undefined}>
                    <span
                      class={cn(item.icon, density() === 'sm' ? 'size-3.5' : 'size-4')}
                      aria-hidden="true"
                    />
                  </Show>
                  <Show when={!(item.icon !== undefined && item.collapseLabel === 'always')}>
                    <span>{item.label}</span>
                  </Show>
                  <Show when={item.badge !== undefined}>{item.badge}</Show>
                </span>
              )}
            </For>
          </div>
        </Show>
      </div>
    </ActionBarContext.Provider>
  );
}
