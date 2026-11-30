import { createSignal, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
  type ActionBarItem,
} from '../../components/ui/action-bar';
import { IconButton } from '../../components/ui/icon-button';
import { PaneHeader } from '../../components/ui/pane-header';
import { SectionLabel } from '../../components/ui/section-label';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { SelectField } from '../../components/ui/select';
import { docTabClass, Tabs, TabsContent, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { cn } from '../../lib/utils';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const VIEW_OPTIONS = [
  { value: 'board', label: 'Board' },
  { value: 'list', label: 'List' },
  { value: 'graph', label: 'Graph' },
];

const ICON_OPTIONS = [
  {
    value: 'day',
    label: 'Day',
    icon: <span class="i-mdi-calendar-today size-3.5" aria-hidden="true" />,
  },
  {
    value: 'week',
    label: 'Week',
    icon: <span class="i-mdi-calendar-week size-3.5" aria-hidden="true" />,
  },
  { value: 'off', label: 'Off', disabled: true },
];

function StatefulSegmented(): JSX.Element {
  const [value, setValue] = createSignal('board');
  return (
    <SegmentedControl
      options={VIEW_OPTIONS}
      value={value()}
      onChange={setValue}
      aria-label="View mode"
    />
  );
}

function StatefulSegmentedIcons(): JSX.Element {
  const [value, setValue] = createSignal('day');
  return (
    <SegmentedControl
      size="sm"
      options={ICON_OPTIONS}
      value={value()}
      onChange={setValue}
      aria-label="Range"
    />
  );
}

function TabSamples(): JSX.Element {
  return (
    <GalleryRow label="Tabs: underline (default) and pill">
      <GalleryCell caption="underline">
        <div class="w-72 max-w-full">
          <Tabs defaultValue="overview">
            <TabsList>
              <TabsTrigger value="overview">Overview</TabsTrigger>
              <TabsTrigger value="activity">Activity</TabsTrigger>
              <TabsTrigger value="disabled" disabled>
                Disabled
              </TabsTrigger>
            </TabsList>
            <TabsContent value="overview" class="pt-2 text-body">
              Overview content.
            </TabsContent>
            <TabsContent value="activity" class="pt-2 text-body">
              Activity content.
            </TabsContent>
          </Tabs>
        </div>
      </GalleryCell>
      <GalleryCell caption="pill">
        <Tabs defaultValue="board">
          <TabsList variant="pill">
            <TabsTrigger value="board">Board</TabsTrigger>
            <TabsTrigger value="list">List</TabsTrigger>
            <TabsTrigger value="graph">Graph</TabsTrigger>
          </TabsList>
        </Tabs>
      </GalleryCell>
    </GalleryRow>
  );
}

function DocStrip(): JSX.Element {
  return (
    <GalleryRow label="DOC_TAB_CLASS document strip">
      <div class="flex w-full max-w-xl items-center gap-1 overflow-x-auto border-b border-line px-1">
        <div class={docTabClass(true)}>
          <span class="i-mdi-file-document-outline size-3.5" aria-hidden="true" />
          Active doc
          <IconButton size="sm" icon="i-mdi-close" label="Close active doc" />
        </div>
        <div class={docTabClass(false)}>
          <span class="i-mdi-console size-3.5" aria-hidden="true" />
          Inactive terminal
          <IconButton size="sm" icon="i-mdi-close" label="Close terminal tab" />
        </div>
        <div class={cn(docTabClass(false), 'opacity-60')}>Dragging</div>
      </div>
    </GalleryRow>
  );
}

function SegmentedSamples(): JSX.Element {
  return (
    <GalleryRow label="SegmentedControl">
      <GalleryCell caption="md text">
        <StatefulSegmented />
      </GalleryCell>
      <GalleryCell caption="sm icons and disabled option">
        <StatefulSegmentedIcons />
      </GalleryCell>
    </GalleryRow>
  );
}

function HeaderSamples(): JSX.Element {
  return (
    <GalleryRow label="PaneHeader default and toolbar">
      <div class="flex w-full flex-col overflow-hidden rounded-card border border-line-subtle">
        <PaneHeader
          leading={<span class="i-mdi-view-dashboard-outline size-4" aria-hidden="true" />}
          title="Default pane header"
          subtitle="36px row"
          actions={
            <>
              <IconButton icon="i-mdi-refresh" label="Refresh" />
              <IconButton icon="i-mdi-dots-horizontal" label="More" />
            </>
          }
        />
        <PaneHeader
          variant="toolbar"
          title="Toolbar variant"
          actions={
            <IconButton icon="i-mdi-filter-variant" label="Filter" variant="toolbar" active />
          }
        >
          <StatefulSegmented />
        </PaneHeader>
      </div>
      <SectionLabel as="p">SectionLabel as p</SectionLabel>
      <SectionLabel as="h3">SectionLabel as h3</SectionLabel>
    </GalleryRow>
  );
}

function ActionBarSamples(): JSX.Element {
  const [worktree, setWorktree] = createSignal(true);
  const [wrapLines, setWrapLines] = createSignal(false);
  const [kind, setKind] = createSignal('build');
  const overflowItems: readonly ActionBarItem[] = [
    {
      id: 'chat',
      label: 'Start Chat',
      icon: 'i-mdi-forum-outline',
      variant: 'primary',
      priority: 'primary',
      collapseLabel: 'never',
      onClick: () => undefined,
    },
    {
      id: 'discuss',
      label: '+ Discuss',
      icon: 'i-mdi-call-split',
      variant: 'ghost',
      onClick: () => undefined,
    },
    {
      id: 'split',
      label: 'Split Tasks',
      icon: 'i-mdi-source-branch',
      variant: 'ghost',
      active: true,
      onClick: () => undefined,
    },
    {
      id: 'gantt',
      label: 'Build Gantt',
      icon: 'i-mdi-chart-gantt',
      variant: 'ghost',
      onClick: () => undefined,
    },
  ];

  return (
    <GalleryRow label="ActionBar: unified attached strip, narrow collapse, and joined overflow">
      <div class="flex w-full flex-col gap-3">
        <ActionBar variant="attached" density="md" aria-label="Gallery attached action bar">
          <SelectField
            size="sm"
            aria-label="Gallery action kind"
            value={kind()}
            onChange={setKind}
            options={[
              { value: 'build', label: 'Build' },
              { value: 'verify', label: 'Verify' },
            ]}
          />
          <ActionBarButton label="Run Queue" icon="i-mdi-play" variant="primary" />
          <ActionBarButton
            label="Worktree"
            icon="i-mdi-source-branch-plus"
            variant="ghost"
            active={worktree()}
            onClick={() => setWorktree((v) => !v)}
          />
          <ActionBarButton
            label="Wrap"
            icon="i-mdi-wrap"
            variant="ghost"
            active={wrapLines()}
            onClick={() => setWrapLines((v) => !v)}
          />
          <ActionBarButton label="Clear" icon="i-mdi-broom" variant="ghost" />
        </ActionBar>

        <div class="w-72 max-w-full overflow-hidden rounded-card border border-line-subtle">
          <ActionBar
            variant="bar"
            density="sm"
            compactBelow={360}
            aria-label="Gallery narrow action bar"
          >
            <ActionBarGroup variant="attached" label="Queue actions">
              <ActionBarButton label="Run" icon="i-mdi-play" variant="primary" />
              <ActionBarButton label="Enqueue" icon="i-mdi-plus" variant="secondary" />
              <ActionBarButton
                label="Worktree"
                icon="i-mdi-source-branch-plus"
                variant="ghost"
                active
              />
            </ActionBarGroup>
            <ActionBarSpacer />
            <ActionBarButton label="Clear" icon="i-mdi-broom" variant="ghost" />
          </ActionBar>
        </div>

        <div class="w-72 max-w-full overflow-hidden rounded-card border border-line-subtle">
          <ActionBar
            variant="bar"
            layout="overflow"
            joined
            density="md"
            items={overflowItems}
            aria-label="Gallery joined overflow action bar"
          />
        </div>
      </div>
    </GalleryRow>
  );
}

export function GalleryNavigation(): JSX.Element {
  return (
    <GallerySection id="gallery-navigation" title="Tabs, segmented controls and pane headers">
      <TabSamples />
      <SegmentedSamples />
      <DocStrip />
      <HeaderSamples />
      <ActionBarSamples />
    </GallerySection>
  );
}
