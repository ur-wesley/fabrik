import { createEffect, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import type {
  HeadingLink,
  PageRecord,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import { SidebarToggle } from '../../components/layout/sidebar';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { PaneHeader } from '../../components/ui/pane-header';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { wikiTreeAncestorSlugs, type WikiTreeNode } from './wiki-tree';

export interface WikiNavSidebarProps {
  readonly nodes: readonly WikiTreeNode[];
  readonly activeSlug: string;
  readonly onSelect: (slug: string) => void;
  // Hover or keyboard focus on a nav item; the reader debounces and prefetches the page.
  readonly onPrefetch?: (slug: string) => void;
  readonly onCollapse?: () => void;
  readonly fullHeight?: boolean;
  readonly embedded?: boolean;
  readonly class?: string;
}

interface WikiNavBranchProps {
  readonly nodes: readonly WikiTreeNode[];
  readonly activeSlug: string;
  readonly collapsed: ReadonlySet<string>;
  readonly onToggle: (slug: string) => void;
  readonly onSelect: (slug: string) => void;
  readonly onPrefetch?: (slug: string) => void;
}

// One level of the page tree: number, title, and a chevron on every page that has children.
function WikiNavBranch(props: WikiNavBranchProps): JSX.Element {
  return (
    <ul class="flex flex-col gap-0.5">
      <For each={props.nodes}>
        {(node) => {
          const hasChildren = node.children.length > 0;
          const expanded = (): boolean => !props.collapsed.has(node.page.slug);
          return (
            <li>
              <div class="flex items-start gap-0.5">
                <Show
                  when={hasChildren}
                  fallback={<span class="mt-1 size-4 shrink-0" aria-hidden="true" />}
                >
                  <RowButton
                    aria-expanded={expanded()}
                    aria-label={`${expanded() ? 'Collapse' : 'Expand'} ${node.page.title}`}
                    onClick={() => props.onToggle(node.page.slug)}
                    class="mt-1 size-4 w-4 shrink-0 cursor-pointer justify-center rounded-none text-muted hover:bg-transparent hover:text-fg"
                  >
                    <span
                      class={cn(
                        'i-mdi-chevron-right size-3.5 transition-transform',
                        expanded() && 'rotate-90',
                      )}
                      aria-hidden="true"
                    />
                  </RowButton>
                </Show>
                <RowButton
                  onClick={() => props.onSelect(node.page.slug)}
                  onPointerEnter={() => props.onPrefetch?.(node.page.slug)}
                  onFocus={() => props.onPrefetch?.(node.page.slug)}
                  aria-current={props.activeSlug === node.page.slug ? 'page' : undefined}
                  class={cn(
                    'min-w-0 flex-1 cursor-pointer justify-start gap-1.5 px-2 py-1 text-body transition-colors',
                    props.activeSlug === node.page.slug
                      ? 'bg-accent/15 font-semibold text-accent-text'
                      : 'text-muted hover:bg-panel/60 hover:text-fg',
                  )}
                >
                  <span class="shrink-0 font-mono text-meta font-normal text-muted">
                    {node.number}
                  </span>
                  <TruncateTooltip title={node.page.title} triggerClass="truncate">
                    {node.page.title}
                  </TruncateTooltip>
                </RowButton>
              </div>
              <Show when={hasChildren && expanded()}>
                <div class="pl-3">
                  <WikiNavBranch
                    nodes={node.children}
                    activeSlug={props.activeSlug}
                    collapsed={props.collapsed}
                    onToggle={props.onToggle}
                    onSelect={props.onSelect}
                    onPrefetch={props.onPrefetch}
                  />
                </div>
              </Show>
            </li>
          );
        }}
      </For>
    </ul>
  );
}

export function WikiNavSidebar(props: WikiNavSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'nodes',
    'activeSlug',
    'onSelect',
    'onPrefetch',
    'onCollapse',
    'fullHeight',
    'embedded',
    'class',
  ]);
  // Parents the reader has collapsed. Navigating to a page always expands its ancestors.
  const [collapsed, setCollapsed] = createSignal<ReadonlySet<string>>(new Set());

  createEffect(() => {
    const ancestors = wikiTreeAncestorSlugs(local.nodes, local.activeSlug);
    if (ancestors.length > 0) {
      setCollapsed((prev) => new Set([...prev].filter((slug) => !ancestors.includes(slug))));
    }
  });

  const toggle = (slug: string): void => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(slug)) {
        next.delete(slug);
      } else {
        next.add(slug);
      }
      return next;
    });
  };

  const renderNav = (embedded: boolean): JSX.Element => (
    <nav
      aria-label="Wiki navigation"
      class={cn(
        embedded
          ? 'min-h-0 flex-1 overflow-y-auto p-3'
          : cn(
              'border-b border-line bg-panel/15 p-3 lg:border-r lg:border-b-0',
              local.fullHeight
                ? 'max-h-56 overflow-y-auto lg:h-full lg:max-h-none lg:min-h-0'
                : 'lg:sticky lg:top-2 lg:max-h-[calc(100vh-11rem)] lg:overflow-y-auto',
            ),
        !embedded && local.class,
      )}
    >
      <Show when={!embedded}>
        <SectionLabel>Pages</SectionLabel>
      </Show>
      <div class={embedded ? '' : 'mt-1.5'}>
        <WikiNavBranch
          nodes={local.nodes}
          activeSlug={local.activeSlug}
          collapsed={collapsed()}
          onToggle={toggle}
          onSelect={local.onSelect}
          onPrefetch={local.onPrefetch}
        />
      </div>

      <SectionLabel class="mt-4">Machine</SectionLabel>
      <ul class="mt-1.5 flex flex-col gap-0.5">
        <li>
          <RowButton
            onClick={() => local.onSelect('llms')}
            class={cn(
              'cursor-pointer px-2 py-1 text-code transition-colors',
              local.activeSlug === 'llms'
                ? 'bg-accent/15 font-semibold text-accent-text'
                : 'text-muted hover:bg-panel/60 hover:text-fg',
            )}
          >
            llms.txt
          </RowButton>
        </li>
        <li>
          <RowButton
            onClick={() => local.onSelect('llms-full')}
            class={cn(
              'cursor-pointer px-2 py-1 text-code transition-colors',
              local.activeSlug === 'llms-full'
                ? 'bg-accent/15 font-semibold text-accent-text'
                : 'text-muted hover:bg-panel/60 hover:text-fg',
            )}
          >
            llms-full.txt
          </RowButton>
        </li>
      </ul>
    </nav>
  );

  return (
    <Show when={local.embedded === true} fallback={renderNav(false)}>
      <div class={cn('flex h-full min-h-0 w-full flex-col bg-panel/15', local.class)}>
        <PaneHeader
          divider="line"
          class="h-10 bg-panel/30 px-2.5"
          leading={
            <span class="i-mdi-book-open-variant size-4 shrink-0 text-muted" aria-hidden="true" />
          }
          actions={
            <Show when={local.onCollapse !== undefined}>
              <SidebarToggle
                collapsed={false}
                side="left"
                paneId="wiki-left-sidebar"
                expandLabel="Expand pages sidebar"
                collapseLabel="Collapse pages sidebar"
                variant="header"
                onToggle={local.onCollapse}
              />
            </Show>
          }
        >
          <SectionLabel class="min-w-0 flex-1 truncate">Pages</SectionLabel>
        </PaneHeader>
        {renderNav(true)}
      </div>
    </Show>
  );
}

export interface WikiTocAsideProps {
  readonly headings: readonly HeadingLink[];
  readonly activeAnchor?: string;
  readonly onSelectAnchor: (anchor: string) => void;
  readonly fullHeight?: boolean;
  readonly embedded?: boolean;
}

export function WikiTocAside(props: WikiTocAsideProps): JSX.Element {
  const [local] = splitProps(props, [
    'headings',
    'activeAnchor',
    'onSelectAnchor',
    'fullHeight',
    'embedded',
  ]);

  return (
    <aside
      aria-label="On this page"
      class={cn(
        local.embedded
          ? 'min-h-0 flex-1 overflow-y-auto p-3 text-meta'
          : cn(
              'hidden border-l border-line p-3 text-meta xl:block xl:overflow-y-auto',
              local.fullHeight
                ? 'xl:h-full xl:min-h-0'
                : 'xl:sticky xl:top-2 xl:max-h-[calc(100vh-11rem)]',
            ),
      )}
    >
      <Show when={!local.embedded}>
        <SectionLabel>On This Page</SectionLabel>
      </Show>
      <Show
        when={local.headings.length > 0}
        fallback={<EmptyState variant="compact" title="No sections" />}
      >
        <ul class={cn('flex flex-col gap-1', !local.embedded && 'mt-2')}>
          <For each={local.headings}>
            {(h) => {
              const label = h.title.replace(/^Module:\s*/u, '').replaceAll('`', '');
              const active = (): boolean => (local.activeAnchor ?? '') === h.anchor;
              return (
                <li>
                  <RowButton
                    onClick={() => local.onSelectAnchor(h.anchor)}
                    class={cn(
                      'block w-full cursor-pointer truncate rounded-none text-left hover:bg-transparent hover:text-fg',
                      h.level >= 3 && 'pl-2.5',
                      active() ? 'text-body-strong text-accent-text' : 'text-muted',
                    )}
                  >
                    {label}
                  </RowButton>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </aside>
  );
}

export interface WikiPrevNextFooterProps {
  readonly prev?: PageRecord;
  readonly next?: PageRecord;
  readonly onSelect: (slug: string) => void;
}

export function WikiPrevNextFooter(props: WikiPrevNextFooterProps): JSX.Element {
  const [local] = splitProps(props, ['prev', 'next', 'onSelect']);

  return (
    <div class="mt-8 grid grid-cols-2 gap-3 border-t border-line pt-4">
      <div>
        <Show when={local.prev !== undefined}>
          <RowButton
            onClick={() => {
              const p = local.prev;
              if (p !== undefined) {
                local.onSelect(p.slug);
              }
            }}
            class="cursor-pointer flex-col items-start border border-line px-3 py-2 text-left text-body transition-colors hover:border-accent hover:bg-transparent"
          >
            <span class="text-meta text-muted">Previous</span>
            <span class="text-body-strong text-fg">{local.prev?.title}</span>
          </RowButton>
        </Show>
      </div>
      <div>
        <Show when={local.next !== undefined}>
          <RowButton
            onClick={() => {
              const n = local.next;
              if (n !== undefined) {
                local.onSelect(n.slug);
              }
            }}
            class="cursor-pointer flex-col items-end border border-line px-3 py-2 text-right text-body transition-colors hover:border-accent hover:bg-transparent"
          >
            <span class="text-meta text-muted">Next</span>
            <span class="text-body-strong text-fg">{local.next?.title}</span>
          </RowButton>
        </Show>
      </div>
    </div>
  );
}

export interface WikiEmptyStateProps {
  readonly building: boolean;
  readonly modelPicker: JSX.Element;
  readonly onGenerate: () => void;
  readonly onQuick: () => void;
}

export function WikiEmptyState(props: WikiEmptyStateProps): JSX.Element {
  const [local] = splitProps(props, ['building', 'modelPicker', 'onGenerate', 'onQuick']);

  return (
    <div class="flex flex-col items-center gap-3 px-6 py-10 text-center">
      <span class="i-mdi-book-open-page-variant-outline size-8 text-muted" aria-hidden="true" />
      <div>
        <p class="m-0 text-body-strong text-fg">No wiki yet</p>
        <p class="mt-1 text-meta text-muted">
          Fabrik reads your code and writes a browsable, cited guide to it.
        </p>
      </div>
      <div class="flex flex-wrap items-center justify-center gap-2">
        <div class="flex items-center">
          <div class="w-40 shrink-0">{local.modelPicker}</div>
          <Button
            variant="primary"
            size="sm"
            class="rounded-l-none"
            disabled={local.building}
            onClick={() => local.onGenerate()}
          >
            <span class="i-mdi-sparkles size-3.5" aria-hidden="true" />
            <span>Generate with AI</span>
          </Button>
        </div>
      </div>
      <Button variant="ghost" size="sm" disabled={local.building} onClick={() => local.onQuick()}>
        Quick build without AI
      </Button>
    </div>
  );
}

export interface WikiRightSidebarProps {
  readonly headings: readonly HeadingLink[];
  readonly activeAnchor?: string;
  readonly onSelectAnchor: (anchor: string) => void;
  readonly tab: 'outline' | 'ask';
  readonly onTabChange: (next: 'outline' | 'ask') => void;
  readonly renderAsk: () => JSX.Element;
  readonly onCollapse?: () => void;
}

export function WikiRightSidebar(props: WikiRightSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'headings',
    'activeAnchor',
    'onSelectAnchor',
    'tab',
    'onTabChange',
    'renderAsk',
    'onCollapse',
  ]);

  return (
    <div class="flex h-full min-h-0 w-full flex-col bg-panel/15">
      <div class="flex h-10 shrink-0 items-center justify-between gap-1 border-b border-line bg-panel/30 px-2.5">
        <Tabs
          class="min-w-0 flex-1"
          value={local.tab}
          onChange={(next) => {
            if (next === 'outline' || next === 'ask') {
              local.onTabChange(next);
            }
          }}
        >
          <TabsList variant="underline" aria-label="Right sidebar mode" class="border-b-0">
            <TabsTrigger value="outline" class="h-9 px-2.5 text-meta">
              <span class="i-mdi-format-list-bulleted size-3.5" aria-hidden="true" />
              <span>Outline</span>
            </TabsTrigger>
            <TabsTrigger value="ask" class="h-9 px-2.5 text-meta">
              <span class="i-mdi-creation-outline size-3.5" aria-hidden="true" />
              <span>Ask</span>
            </TabsTrigger>
          </TabsList>
        </Tabs>
        <Show when={local.onCollapse !== undefined}>
          <SidebarToggle
            collapsed={false}
            side="right"
            paneId="wiki-right-sidebar"
            expandLabel="Expand outline & ask sidebar"
            collapseLabel="Collapse outline & ask sidebar"
            variant="header"
            onToggle={local.onCollapse}
          />
        </Show>
      </div>

      <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
        <Show when={local.tab === 'outline'} fallback={local.renderAsk()}>
          <WikiTocAside
            embedded
            headings={local.headings}
            activeAnchor={local.activeAnchor}
            onSelectAnchor={local.onSelectAnchor}
          />
        </Show>
      </div>
    </div>
  );
}

export interface WikiSourceFilesProps {
  readonly files: readonly string[];
  readonly repo?: string;
  readonly open: boolean;
  readonly onToggle: () => void;
  readonly onOpenFile?: (path: string) => void;
}

export function WikiSourceFiles(props: WikiSourceFilesProps): JSX.Element {
  const [local] = splitProps(props, ['files', 'repo', 'open', 'onToggle', 'onOpenFile']);

  return (
    <Show when={local.files.length > 0}>
      <div class="mb-4 border border-line">
        <RowButton
          aria-expanded={local.open}
          onClick={() => local.onToggle()}
          class="cursor-pointer gap-2 rounded-none px-3 py-2 text-meta text-muted hover:bg-transparent hover:text-fg"
        >
          <span
            class={cn(
              'i-mdi-chevron-right size-3.5 transition-transform',
              local.open && 'rotate-90',
            )}
            aria-hidden="true"
          />
          <span>Relevant source files ({local.files.length})</span>
        </RowButton>
        <Show when={local.open}>
          <ul class="flex flex-wrap gap-1.5 px-3 pb-3">
            <For each={local.files}>
              {(path) => (
                <li>
                  <RowButton
                    {...repoFileDragAttrs(local.repo, path, false)}
                    onClick={() => local.onOpenFile?.(path)}
                    class="w-auto cursor-pointer rounded-none border border-line px-2 py-0.5 font-mono text-meta text-accent-text hover:border-accent hover:bg-transparent"
                  >
                    {path}
                  </RowButton>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </div>
    </Show>
  );
}
