import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { Sidebar, SidebarRail, SidebarToggle } from '../../components/layout/sidebar';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { PaneHeader } from '../../components/ui/pane-header';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { STORAGE_OVERVIEW_OUTLINE_WIDTH_KEY } from '../../core/constants';
import { cn } from '../../lib/utils';
import type { OverviewSectionId } from './overview-layout-store';
import type { OverviewOutlineModel } from './overview-outline-model';

export interface OverviewOutlineSidebarProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly model: OverviewOutlineModel;
  readonly activeSectionId?: OverviewSectionId | null;
  readonly activeHeadingId?: string | null;
  readonly visibleSectionIds?: ReadonlySet<OverviewSectionId>;
  readonly visibleHeadingIds?: ReadonlySet<string>;
  readonly activeDocLabel?: string;
  readonly onSelectSection: (id: OverviewSectionId) => void;
  readonly onSelectHeading: (anchorId: string) => void;
}

const HEADING_INDENT_CLASSES: readonly string[] = ['pl-2', 'pl-4', 'pl-6', 'pl-8'];

function headingIndentClass(level: number, minLevel: number): string {
  const depth = Math.max(0, Math.min(HEADING_INDENT_CLASSES.length - 1, level - minLevel));
  return HEADING_INDENT_CLASSES[depth] ?? 'pl-2';
}

function sectionIconClass(active: boolean, visible: boolean): string {
  if (active) {
    return 'text-accent-text';
  }
  if (visible) {
    return 'text-fg';
  }
  return 'text-muted';
}

function outlineRowStateClass(active: boolean, visible: boolean): string {
  if (active) {
    return 'bg-accent/15 font-semibold text-accent-text';
  }
  if (visible) {
    return 'bg-panel/60 font-medium text-fg hover:bg-panel/80';
  }
  return 'text-muted hover:bg-panel/60 hover:text-fg';
}

export function OverviewOutlineSidebar(props: OverviewOutlineSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'onOpenChange',
    'model',
    'activeSectionId',
    'activeHeadingId',
    'visibleSectionIds',
    'visibleHeadingIds',
    'activeDocLabel',
    'onSelectSection',
    'onSelectHeading',
  ]);
  const [docsExpanded, setDocsExpanded] = createSignal(false);

  return (
    <Sidebar
      id="overview-outline-sidebar"
      side="left"
      mode="docked"
      open={local.open}
      onOpenChange={local.onOpenChange}
      resizable
      defaultSize={224}
      minSize={180}
      maxSize={360}
      railWidth={40}
      storageKey={STORAGE_OVERVIEW_OUTLINE_WIDTH_KEY}
      ariaLabel="Overview outline"
      data-testid="overview-outline-sidebar"
      rail={
        <SidebarRail
          side="left"
          paneId="overview-outline-sidebar"
          expandLabel="Expand overview outline"
          collapseLabel="Collapse overview outline"
          railIcon="i-mdi-format-list-bulleted"
          data-testid="overview-outline-rail"
          onToggle={() => local.onOpenChange(true)}
        />
      }
    >
      <div class="flex h-full min-h-0 w-full flex-col bg-panel/15">
        <PaneHeader
          divider="line"
          class="h-10 bg-panel/30 px-2.5"
          leading={
            <span
              class="i-mdi-format-list-bulleted size-4 shrink-0 text-muted"
              aria-hidden="true"
            />
          }
          actions={
            <SidebarToggle
              collapsed={false}
              side="left"
              paneId="overview-outline-sidebar"
              expandLabel="Expand overview outline"
              collapseLabel="Collapse overview outline"
              variant="header"
              onToggle={() => local.onOpenChange(false)}
            />
          }
        >
          <SectionLabel class="min-w-0 flex-1 truncate">Outline</SectionLabel>
        </PaneHeader>
        <nav aria-label="Overview outline" class="min-h-0 flex-1 overflow-y-auto p-2.5">
          <Show
            when={local.model.groups.length > 0}
            fallback={<EmptyState variant="compact" title="No visible sections" />}
          >
            <For each={local.model.groups}>
              {(group) => (
                <div class="mb-3 last:mb-0" data-outline-group={group.id}>
                  <SectionLabel as="h3" class="px-2 pb-1">
                    {group.label}
                  </SectionLabel>
                  <ul class="flex flex-col gap-0.5">
                    <For each={group.items}>
                      {(item) => {
                        const hasVisibleActiveHeading = (): boolean =>
                          item.headings.length > 0 &&
                          docsExpanded() &&
                          (local.activeHeadingId ?? '') !== '' &&
                          item.headings.some((h) => h.anchorId === local.activeHeadingId);

                        const isSectionActive = (): boolean =>
                          local.model.mode === 'lattice'
                            ? item.isFocused === true && !hasVisibleActiveHeading()
                            : local.activeSectionId === item.id && !hasVisibleActiveHeading();
                        const isSectionVisible = (): boolean => {
                          if (local.model.mode === 'lattice') {
                            return item.isHidden !== true && item.isActiveTab === true;
                          }
                          return local.visibleSectionIds?.has(item.id) ?? false;
                        };
                        const isHeadingVisible = (anchorId: string): boolean =>
                          local.visibleHeadingIds?.has(anchorId) ?? false;
                        const minLevel = (): number => {
                          let min = 4;
                          for (const h of item.headings) {
                            if (h.level < min) {
                              min = h.level;
                            }
                          }
                          return min;
                        };
                        return (
                          <li>
                            <div class="flex items-center gap-0.5">
                              <Show when={item.headings.length > 0}>
                                <IconButton
                                  size="sm"
                                  label={
                                    docsExpanded()
                                      ? 'Collapse Docs headings'
                                      : 'Expand Docs headings'
                                  }
                                  aria-label={
                                    docsExpanded()
                                      ? 'Collapse Docs headings'
                                      : 'Expand Docs headings'
                                  }
                                  aria-expanded={docsExpanded()}
                                  data-testid="overview-outline-docs-toggle"
                                  onClick={() => setDocsExpanded(!docsExpanded())}
                                  class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                                >
                                  <span
                                    class={cn(
                                      'i-mdi-chevron-right size-3.5 transition-transform',
                                      docsExpanded() && 'rotate-90',
                                    )}
                                    aria-hidden="true"
                                  />
                                </IconButton>
                              </Show>
                              <RowButton
                                data-testid={`overview-outline-item-${item.id}`}
                                aria-current={isSectionActive() ? 'location' : undefined}
                                data-outline-visible={isSectionVisible() ? 'true' : undefined}
                                onClick={() => local.onSelectSection(item.id)}
                                class={cn(
                                  'min-w-0 flex-1 cursor-pointer items-center gap-1.5 px-2 py-1 text-left text-body transition-colors',
                                  outlineRowStateClass(isSectionActive(), isSectionVisible()),
                                )}
                              >
                                <span
                                  class={cn(
                                    item.icon,
                                    'size-3.5 shrink-0',
                                    sectionIconClass(isSectionActive(), isSectionVisible()),
                                  )}
                                  aria-hidden="true"
                                />
                                <TruncateTooltip
                                  title={item.title}
                                  triggerClass="min-w-0 flex-1 truncate"
                                >
                                  {item.title}
                                </TruncateTooltip>
                                <Show
                                  when={local.model.mode === 'lattice' && item.isHidden === true}
                                >
                                  <span
                                    class="i-mdi-eye-off-outline size-3 shrink-0 text-muted"
                                    aria-hidden="true"
                                  />
                                </Show>
                                <Show when={!isSectionActive() && isSectionVisible()}>
                                  <span
                                    class="size-1.5 shrink-0 rounded-pill bg-accent/70"
                                    aria-hidden="true"
                                  />
                                </Show>
                              </RowButton>
                            </div>
                            <Show when={item.headings.length > 0 && docsExpanded()}>
                              <Show when={(local.activeDocLabel ?? '') !== ''}>
                                <div class="truncate px-2 pb-0.5 text-code text-muted">
                                  {local.activeDocLabel}
                                </div>
                              </Show>
                              <ul
                                class="mt-0.5 ml-3 flex flex-col gap-0.5 border-l border-line/70 pl-1"
                                data-testid="overview-outline-docs-headings"
                              >
                                <For each={item.headings}>
                                  {(heading) => {
                                    const headingActive = (): boolean =>
                                      local.activeHeadingId === heading.anchorId;
                                    const headingVisible = (): boolean =>
                                      isHeadingVisible(heading.anchorId);
                                    return (
                                      <li>
                                        <RowButton
                                          data-testid={`overview-outline-heading-${heading.anchorId}`}
                                          aria-current={headingActive() ? 'location' : undefined}
                                          data-outline-visible={
                                            headingVisible() ? 'true' : undefined
                                          }
                                          onClick={() => local.onSelectHeading(heading.anchorId)}
                                          class={cn(
                                            'flex w-full cursor-pointer items-center gap-1.5 rounded-control py-1 pr-2 text-left text-meta transition-colors',
                                            headingIndentClass(heading.level, minLevel()),
                                            outlineRowStateClass(headingActive(), headingVisible()),
                                          )}
                                        >
                                          <TruncateTooltip
                                            title={heading.text}
                                            triggerClass="min-w-0 flex-1 truncate"
                                          >
                                            {heading.text}
                                          </TruncateTooltip>
                                          <Show when={!headingActive() && headingVisible()}>
                                            <span
                                              class="size-1.5 shrink-0 rounded-pill bg-accent/70"
                                              aria-hidden="true"
                                            />
                                          </Show>
                                        </RowButton>
                                      </li>
                                    );
                                  }}
                                </For>
                              </ul>
                            </Show>
                          </li>
                        );
                      }}
                    </For>
                  </ul>
                </div>
              )}
            </For>
          </Show>
        </nav>
      </div>
    </Sidebar>
  );
}
