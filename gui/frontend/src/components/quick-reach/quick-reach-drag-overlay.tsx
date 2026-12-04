import { DragOverlay } from '@dnd-kit/solid';
import { Show, splitProps, type JSX } from 'solid-js';
import { kindDisplayLabel, resolveAccentClasses } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { GlassSurface } from '../ui/glass-surface';
import type { QuickReachGroup, QuickReachItem } from '../../types/quick-reach';
import { QUICK_REACH_OVERLAY_DROP_ANIMATION, parseQuickReachDndId } from './quick-reach-dnd';
import { QuickReachIcon } from './quick-reach-icon';
import { QuickReachStackIcon } from './quick-reach-stack-icon';

export interface QuickReachDragOverlayProps {
  readonly items: readonly QuickReachItem[];
  readonly groups: readonly QuickReachGroup[];
  readonly itemCountsByGroup: ReadonlyMap<string, number>;
  readonly repoPath: string | null;
  readonly activeProjectLabel: string;
}

export function QuickReachDragOverlay(props: QuickReachDragOverlayProps): JSX.Element {
  const [local] = splitProps(props, [
    'items',
    'groups',
    'itemCountsByGroup',
    'repoPath',
    'activeProjectLabel',
  ]);

  return (
    <DragOverlay dropAnimation={QUICK_REACH_OVERLAY_DROP_ANIMATION}>
      {(source) => {
        const parsed = parseQuickReachDndId(source.id);
        if (parsed?.kind === 'item') {
          const item = (): QuickReachItem | undefined =>
            local.items.find((it) => it.id === parsed.id);
          return (
            <Show when={item()}>
              {(it) => {
                const accent = () => resolveAccentClasses(it().color);
                const isScoped = () => it().project_key.trim() !== '';
                return (
                  <GlassSurface
                    radius="card"
                    data-quick-reach-item-overlay={it().id}
                    class="pointer-events-none flex items-center gap-2.5 border border-accent/60 px-2.5 py-1.5 text-card-fg select-none cursor-grabbing"
                  >
                    <span
                      class="i-mdi-drag-vertical size-3.5 shrink-0 text-accent-text"
                      aria-hidden="true"
                    />
                    <Show
                      when={it().kind === 'stack' && it().stack_id !== ''}
                      fallback={
                        <QuickReachIcon
                          kind={it().kind}
                          target={it().target}
                          workingDir={it().working_dir}
                          customIcon={it().icon}
                          repoPath={local.repoPath}
                          class="size-9"
                        />
                      }
                    >
                      <QuickReachStackIcon
                        stackId={it().stack_id}
                        customIcon={it().icon}
                        repoPath={local.repoPath}
                        size="lg"
                      />
                    </Show>
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5">
                        <Show when={it().color !== 'default'}>
                          <span
                            class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)}
                            aria-hidden="true"
                          />
                        </Show>
                        <span class="min-w-0 flex-1 truncate text-body-strong text-fg">
                          {it().label}
                        </span>
                      </div>
                      <div class="flex items-center gap-1.5 text-meta">
                        <span class="truncate">{kindDisplayLabel(it().kind)}</span>
                        <Show when={isScoped()}>
                          <span class="truncate text-accent-text">
                            · {local.activeProjectLabel}
                          </span>
                        </Show>
                      </div>
                    </div>
                  </GlassSurface>
                );
              }}
            </Show>
          );
        }

        if (parsed?.kind === 'group') {
          const group = (): QuickReachGroup | undefined =>
            local.groups.find((g) => g.id === parsed.id);
          return (
            <Show when={group()}>
              {(grp) => {
                const accent = () => resolveAccentClasses(grp().color);
                const count = () => local.itemCountsByGroup.get(grp().id) ?? 0;
                return (
                  <GlassSurface
                    radius="card"
                    data-quick-reach-group-overlay={grp().id}
                    class="pointer-events-none flex items-center gap-1.5 border border-accent/60 px-2.5 py-1.5 text-label text-fg select-none cursor-grabbing"
                  >
                    <span
                      class="i-mdi-drag-vertical size-3.5 shrink-0 text-accent-text"
                      aria-hidden="true"
                    />
                    <span
                      class={cn(
                        'size-3.5 shrink-0',
                        grp().collapsed ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
                      )}
                      aria-hidden="true"
                    />
                    <span
                      class={cn(grp().icon || 'i-mdi-folder-outline', 'size-3.5 shrink-0')}
                      aria-hidden="true"
                    />
                    <Show when={grp().color !== 'default'}>
                      <span
                        class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)}
                        aria-hidden="true"
                      />
                    </Show>
                    <span class="min-w-0 flex-1 truncate">{grp().name}</span>
                    <span class="tnum text-muted">({count()})</span>
                  </GlassSurface>
                );
              }}
            </Show>
          );
        }

        return null;
      }}
    </DragOverlay>
  );
}
