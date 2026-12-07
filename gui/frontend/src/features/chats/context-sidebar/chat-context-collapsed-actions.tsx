import { For, Show, splitProps, type JSX } from 'solid-js';
import { IconButton } from '../../../components/ui/icon-button';
import { cn } from '../../../lib/utils';
import {
  CONTEXT_TABS,
  formatContextBadgeCount,
  type ContextTab,
  type ContextTabMeta,
} from './chat-context-tabs';

export interface ChatContextCollapsedActionsProps {
  readonly activeTab?: ContextTab | null;
  readonly badges?: Readonly<Partial<Record<ContextTab, number>>>;
  readonly onOpenTab: (tab: ContextTab) => void;
}

const SEPARATOR_CLASS = 'mx-auto my-0.5 h-px w-5 shrink-0 bg-line';

/** Live work (builds, terminal) earns the success wash; static counts stay muted. */
function isLiveBadge(tab: ContextTab): boolean {
  return tab === 'builds' || tab === 'terminal';
}

/** Group seams double as visual separators between the workbench and thread clusters. */
function startsGroup(entry: ContextTabMeta, index: number): boolean {
  const previous = index > 0 ? CONTEXT_TABS[index - 1] : undefined;
  return previous !== undefined && previous.group !== entry.group;
}

/**
 * The collapsed context rail's tab strip. Kept free of the context sidebar, its data hook and the
 * stores so the rail renders from the primary chunk while the ~101 KB sidebar module is unfetched:
 * only the tab metadata, `cn` and `IconButton` are pulled in here.
 */
export function ChatContextCollapsedActions(props: ChatContextCollapsedActionsProps): JSX.Element {
  const [local] = splitProps(props, ['activeTab', 'badges', 'onOpenTab']);

  const badgeCount = (tab: ContextTab): number => local.badges?.[tab] ?? 0;
  const isActive = (tab: ContextTab): boolean => local.activeTab === tab;

  return (
    <>
      <div class={SEPARATOR_CLASS} />
      <For each={CONTEXT_TABS}>
        {(entry, index) => (
          <>
            <Show when={startsGroup(entry, index())}>
              <div class={SEPARATOR_CLASS} />
            </Show>
            <IconButton
              icon={entry.icon}
              label={
                badgeCount(entry.id) > 0
                  ? `Open ${entry.label} (${badgeCount(entry.id)})`
                  : `Open ${entry.label}`
              }
              placement="left"
              onClick={() => local.onOpenTab(entry.id)}
              class={cn('relative mx-auto size-8', isActive(entry.id) && 'bg-panel text-fg')}
            >
              <Show when={badgeCount(entry.id) > 0}>
                <span
                  class={cn(
                    'pointer-events-none absolute top-0.5 right-0.5 rounded-pill border px-1 text-2xs leading-tight tabular-nums',
                    isLiveBadge(entry.id)
                      ? 'border-success/30 bg-success-bg text-success'
                      : 'border-line bg-surface text-muted',
                  )}
                >
                  {formatContextBadgeCount(badgeCount(entry.id))}
                </span>
              </Show>
            </IconButton>
          </>
        )}
      </For>
    </>
  );
}
