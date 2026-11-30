import { splitProps, type JSX } from 'solid-js';
import type { HeadingLink } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import { Sidebar, SidebarRail } from '../../components/layout/sidebar';
import { IconButton } from '../../components/ui/icon-button';
import {
  STORAGE_WIKI_LEFT_SIDEBAR_WIDTH_KEY,
  STORAGE_WIKI_RIGHT_SIDEBAR_WIDTH_KEY,
} from '../../core/constants';
import { WikiNavSidebar, WikiRightSidebar } from './overview-wiki-panels';
import {
  leftSidebarOpen,
  rightSidebarOpen,
  rightSidebarTab,
  setLeftSidebarOpen,
  setRightSidebarOpen,
  setRightSidebarTab,
} from './wiki-ui-store';
import type { WikiTreeNode } from './wiki-tree';

export interface WikiLeftSidebarShellProps {
  readonly nodes: readonly WikiTreeNode[];
  readonly activeSlug: string;
  readonly onSelect: (slug: string) => void;
  readonly onPrefetch: (slug: string) => void;
  readonly fullHeight?: boolean;
}

export function WikiLeftSidebarShell(props: WikiLeftSidebarShellProps): JSX.Element {
  const [local] = splitProps(props, [
    'nodes',
    'activeSlug',
    'onSelect',
    'onPrefetch',
    'fullHeight',
  ]);

  return (
    <Sidebar
      id="wiki-left-sidebar"
      side="left"
      mode="docked"
      open={leftSidebarOpen()}
      onOpenChange={setLeftSidebarOpen}
      resizable
      defaultSize={256}
      minSize={200}
      maxSize={420}
      railWidth={40}
      storageKey={STORAGE_WIKI_LEFT_SIDEBAR_WIDTH_KEY}
      ariaLabel="Wiki pages sidebar"
      rail={
        <SidebarRail
          side="left"
          paneId="wiki-left-sidebar"
          expandLabel="Expand pages sidebar"
          collapseLabel="Collapse pages sidebar"
          railIcon="i-mdi-book-open-variant"
          onToggle={() => setLeftSidebarOpen(true)}
        />
      }
    >
      <WikiNavSidebar
        embedded
        nodes={local.nodes}
        activeSlug={local.activeSlug}
        onSelect={local.onSelect}
        onPrefetch={local.onPrefetch}
        onCollapse={() => setLeftSidebarOpen(false)}
        fullHeight={local.fullHeight}
      />
    </Sidebar>
  );
}

export interface WikiRightSidebarShellProps {
  readonly headings: readonly HeadingLink[];
  readonly activeAnchor: string;
  readonly onSelectAnchor: (anchor: string) => void;
  readonly renderAsk: () => JSX.Element;
}

export function WikiRightSidebarShell(props: WikiRightSidebarShellProps): JSX.Element {
  const [local] = splitProps(props, ['headings', 'activeAnchor', 'onSelectAnchor', 'renderAsk']);

  return (
    <Sidebar
      id="wiki-right-sidebar"
      side="right"
      mode="docked"
      open={rightSidebarOpen()}
      onOpenChange={setRightSidebarOpen}
      resizable
      defaultSize={320}
      minSize={240}
      maxSize={640}
      railWidth={40}
      storageKey={STORAGE_WIKI_RIGHT_SIDEBAR_WIDTH_KEY}
      ariaLabel="Wiki outline and ask"
      rail={
        <SidebarRail
          side="right"
          paneId="wiki-right-sidebar"
          expandLabel="Expand outline & ask sidebar"
          collapseLabel="Collapse outline & ask sidebar"
          railIcon="i-mdi-format-list-bulleted"
          onToggle={() => setRightSidebarOpen(true)}
          railActions={
            <IconButton
              label="Ask Wiki"
              aria-label="Ask Wiki"
              onClick={() => {
                setRightSidebarTab('ask');
                setRightSidebarOpen(true);
              }}
              class="inline-flex size-8 cursor-pointer items-center justify-center rounded-control border border-transparent bg-transparent p-0 font-medium text-muted outline-hidden transition-colors hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
            >
              <span class="i-mdi-creation-outline size-4" aria-hidden="true" />
            </IconButton>
          }
        />
      }
    >
      <WikiRightSidebar
        headings={local.headings}
        activeAnchor={local.activeAnchor}
        onSelectAnchor={local.onSelectAnchor}
        tab={rightSidebarTab()}
        onTabChange={setRightSidebarTab}
        onCollapse={() => setRightSidebarOpen(false)}
        renderAsk={local.renderAsk}
      />
    </Sidebar>
  );
}
