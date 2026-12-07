import { Show, Suspense, lazy, type JSX } from 'solid-js';
import type { LatticeViewDefinition } from '../../components/lattice';
import { OverviewGitSummary } from './git/overview-git-summary';
import { OverviewFileExplorer } from './overview-file-explorer';
import { OverviewLanguageGraph } from './overview-language-graph';
import type { OverviewSectionId } from './overview-layout-store';
import { OverviewTasksCard } from './overview-tasks-card';
import {
  OverviewAboutSection,
  OverviewActivitySection,
  OverviewGraphSection,
  OverviewIssuesSection,
  OverviewProjectsSection,
} from './overview-workspace-sections';
import type { OverviewController } from './use-overview-controller';
import { EmptyState } from '../../components/ui/empty-state';

// The Docs section pulls `rich-markdown` (~268 KB), so it stays out of the overview route
// chunk and is fetched only when a Docs section actually renders.
const LazyOverviewMarkdownCard = lazy(() =>
  import('./overview-markdown-card').then((m) => ({ default: m.OverviewMarkdownCard })),
);

export interface OverviewSectionMeta {
  readonly id: OverviewSectionId;
  readonly title: string;
  readonly icon: string;
  readonly defaultColumn: 'main' | 'side';
}

export const OVERVIEW_SECTION_META: readonly OverviewSectionMeta[] = [
  { id: 'files', title: 'Files', icon: 'i-mdi-folder-outline', defaultColumn: 'main' },
  { id: 'tasks', title: 'Tasks', icon: 'i-mdi-play-box-outline', defaultColumn: 'main' },
  { id: 'docs', title: 'Docs', icon: 'i-mdi-file-document-outline', defaultColumn: 'main' },
  { id: 'about', title: 'About', icon: 'i-mdi-information-outline', defaultColumn: 'side' },
  { id: 'git', title: 'Git', icon: 'i-mdi-source-branch', defaultColumn: 'side' },
  { id: 'languages', title: 'Languages', icon: 'i-mdi-code-tags', defaultColumn: 'side' },
  {
    id: 'issues',
    title: 'Issues',
    icon: 'i-mdi-checkbox-marked-circle-outline',
    defaultColumn: 'side',
  },
  { id: 'graph', title: 'Graph & Canvas', icon: 'i-mdi-graph-outline', defaultColumn: 'side' },
  {
    id: 'projects',
    title: 'Projects',
    icon: 'i-mdi-folder-multiple-outline',
    defaultColumn: 'side',
  },
  { id: 'activity', title: 'Activity', icon: 'i-mdi-history', defaultColumn: 'side' },
];

export interface RenderOverviewSectionOptions {
  readonly scrollable?: boolean;
  readonly compactPadding?: boolean;
}

const OVERVIEW_SECTION_META_BY_ID = new Map<OverviewSectionId, OverviewSectionMeta>(
  OVERVIEW_SECTION_META.map((item) => [item.id, item]),
);

export function getOverviewSectionMeta(id: OverviewSectionId): OverviewSectionMeta {
  const found = OVERVIEW_SECTION_META_BY_ID.get(id);
  if (found !== undefined) {
    return found;
  }
  const fallback = OVERVIEW_SECTION_META[0];
  if (fallback !== undefined) {
    return fallback;
  }
  return { id: 'files', title: 'Files', icon: 'i-mdi-folder-outline', defaultColumn: 'main' };
}

function renderSectionBody(
  id: OverviewSectionId,
  ctrl: OverviewController,
  scrollable: boolean,
  compact: boolean,
): JSX.Element {
  const ov = () => ctrl.overview();

  switch (id) {
    case 'files':
      return <OverviewFileExplorer ctrl={ctrl} />;
    case 'tasks':
      return scrollable ? (
        <Show
          when={(ov()?.tasks.length ?? 0) > 0}
          fallback={<EmptyState variant="compact" title="No runnable repo tasks detected" />}
        >
          <OverviewTasksCard ctrl={ctrl} />
        </Show>
      ) : (
        <Show when={(ov()?.tasks.length ?? 0) > 0}>
          <OverviewTasksCard ctrl={ctrl} />
        </Show>
      );
    case 'docs':
      return (
        <Suspense
          fallback={
            <div class="flex min-h-0 flex-1 items-center justify-center text-meta">
              Loading docs…
            </div>
          }
        >
          <LazyOverviewMarkdownCard ctrl={ctrl} />
        </Suspense>
      );
    case 'about':
      return <OverviewAboutSection ctrl={ctrl} class={compact ? 'py-0' : undefined} />;
    case 'languages':
      return (
        <OverviewLanguageGraph
          overview={ov()}
          loading={ctrl.overviewLoading() && ov() === null}
          class={compact ? 'py-0' : undefined}
        />
      );
    case 'issues':
      return <OverviewIssuesSection ctrl={ctrl} class={compact ? 'py-0' : undefined} />;
    case 'graph':
      return <OverviewGraphSection ctrl={ctrl} class={compact ? 'py-0' : undefined} />;
    case 'projects':
      return <OverviewProjectsSection ctrl={ctrl} class={compact ? 'py-0' : undefined} />;
    case 'git':
      return (
        <OverviewGitSummary
          ctrl={ctrl}
          onOpenWorkbench={() => ctrl.openGitWorkbench()}
          class={compact ? 'py-0' : undefined}
        />
      );
    case 'activity':
      return (
        <OverviewActivitySection
          ctrl={ctrl}
          showEmpty={scrollable}
          class={compact ? 'py-0' : undefined}
        />
      );
    default:
      return null;
  }
}

export function renderOverviewSection(
  id: OverviewSectionId,
  ctrl: OverviewController,
  options?: RenderOverviewSectionOptions,
): JSX.Element {
  const scrollable = options?.scrollable ?? false;
  const compact = scrollable || (options?.compactPadding ?? false);
  if (!scrollable) {
    return renderSectionBody(id, ctrl, false, compact);
  }
  return (
    <div class="h-full min-h-0 w-full flex-1 overflow-y-auto p-3">
      {renderSectionBody(id, ctrl, true, true)}
    </div>
  );
}

export function createOverviewLatticeViews(
  ctrl: OverviewController,
): readonly LatticeViewDefinition[] {
  return OVERVIEW_SECTION_META.map((meta) => ({
    id: meta.id,
    title: meta.title,
    icon: meta.icon,
    render: () => renderOverviewSection(meta.id, ctrl, { scrollable: true }),
  }));
}
