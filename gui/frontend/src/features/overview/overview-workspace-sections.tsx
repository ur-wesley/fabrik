import { issueStatusTone, toneTextClass } from '../../lib/status-tone';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { For, lazy, Show, Suspense, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { resolveFileIconClass } from '../../lib/file-icons';
import { repoFileDragAttrs } from '../../lib/launcher';
import { Progress } from '../../components/ui/progress';
import { cn } from '../../lib/utils';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import { priorityLabel } from '../tasks/task-model';
import { OverviewFileContextTarget } from './overview-file-context-target';
import { OverviewLanguageGraph } from './overview-language-graph';
import { formatBytes, formatRelativeIso } from './overview-model';
import type { OverviewController } from './use-overview-controller';
import { Skeleton } from '../../components/ui/skeleton';
import { EmptyState } from '../../components/ui/empty-state';

export interface OverviewWorkspaceSectionsProps {
  readonly ctrl: OverviewController;
}

export interface OverviewSectionProps {
  readonly ctrl: OverviewController;
  readonly class?: string;
}

export interface OverviewActivitySectionProps extends OverviewSectionProps {
  readonly showEmpty?: boolean;
}

const LazyRichMarkdown = lazy(() =>
  import('../../components/markdown/rich-markdown').then((m) => ({
    default: m.RichMarkdown,
  })),
);

function fileCountLabel(ctrl: OverviewController): string {
  const info = ctrl.overview();
  const total = info?.file_count ?? 0;
  return info?.walk_truncated === true ? `${total.toLocaleString()}+` : total.toLocaleString();
}

function projectCountTotal(ctrl: OverviewController): number {
  const ov = ctrl.overview();
  const dir = ctrl.directorySummary();
  return Math.max(
    dir.totalKnownCount,
    ov?.canvas_project_count ?? 0,
    ov?.sibling_project_count ?? 0,
  );
}

export function OverviewAboutSection(props: OverviewSectionProps): JSX.Element {
  const ov = () => props.ctrl.overview();
  const aboutMarkdown = (): string =>
    ov()?.readme_excerpt ||
    'Fabrik project workspace — track issues, explore the code graph, and orchestrate workflows.';

  return (
    <section class={cn('flex flex-col gap-2.5 py-4 first:pt-0', props.class)}>
      <SectionLabel as="h2">About</SectionLabel>
      <Show
        when={ov() !== null || !props.ctrl.overviewLoading()}
        fallback={
          <div role="status" aria-label="Loading project summary" class="flex flex-col gap-1.5">
            <Skeleton variant="line" class="h-3.5 w-11/12" />
            <Skeleton variant="line" class="h-3.5 w-3/4" />
          </div>
        }
      >
        <Suspense fallback={<p class="m-0 text-body text-muted">{aboutMarkdown()}</p>}>
          <LazyRichMarkdown
            source={aboutMarkdown()}
            repoPath={props.ctrl.repo()}
            class="overview-about-prose"
          />
        </Suspense>
      </Show>

      <Show when={(ov()?.git.remote_url ?? '') !== ''}>
        <RowButton
          onClick={() => props.ctrl.handleOpenExternalUrl(ov()?.git.remote_url ?? '')}
          class="inline-flex w-auto max-w-full cursor-pointer gap-1.5 text-code text-accent-text hover:underline"
        >
          <span class="i-mdi-link-variant size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{ov()?.git.remote_url}</span>
        </RowButton>
      </Show>

      <div class="tnum flex flex-wrap items-center gap-x-4 gap-y-1.5 pt-0.5 text-meta text-muted">
        <span class="inline-flex items-center gap-1">
          <span class="i-mdi-file-multiple-outline size-3.5 shrink-0" aria-hidden="true" />
          <strong class="font-medium text-fg">{fileCountLabel(props.ctrl)}</strong> files
        </span>
        <span class="inline-flex items-center gap-1">
          <span class="i-mdi-folder-outline size-3.5 shrink-0" aria-hidden="true" />
          <strong class="font-medium text-fg">
            {(ov()?.dir_count ?? 0).toLocaleString()}
          </strong>{' '}
          dirs ({formatBytes(ov()?.total_bytes ?? 0)})
        </span>
        <span class="inline-flex items-center gap-1">
          <span class="i-mdi-file-document-edit-outline size-3.5 shrink-0" aria-hidden="true" />
          <strong class="font-medium text-fg">{ov()?.spec_count ?? 0}</strong> specs ·{' '}
          <strong class="font-medium text-fg">{ov()?.doc_count ?? 0}</strong> docs ·{' '}
          <strong class="font-medium text-fg">{ov()?.flow_count ?? 0}</strong> flows
        </span>
      </div>

      <Show when={(ov()?.config.apps.length ?? 0) > 0 || (ov()?.config.agent ?? '') !== ''}>
        <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
          <Show when={(ov()?.config.agent ?? '') !== ''}>
            <Badge variant="info">{ov()?.config.agent}</Badge>
          </Show>
          <For each={ov()?.config.apps ?? []}>
            {(app) => <Badge variant="neutral">{app}</Badge>}
          </For>
        </div>
      </Show>
    </section>
  );
}

export function OverviewIssuesSection(props: OverviewSectionProps): JSX.Element {
  const issues = () => props.ctrl.issueSummary();

  return (
    <section class={cn('flex flex-col gap-2.5 py-4 first:pt-0', props.class)}>
      <div class="flex items-center justify-between gap-2">
        <SectionLabel as="h2">
          Issues ({issues().open}/{issues().total})
        </SectionLabel>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => props.ctrl.handleOpenScreen('tasks')}
          class="text-accent-text hover:underline"
        >
          All tasks
        </Button>
      </div>

      <Show
        when={issues().total > 0}
        fallback={
          <p class="m-0 text-meta text-muted">
            {props.ctrl.metaLoading() && props.ctrl.meta() === null
              ? 'Loading issues…'
              : 'No Fabrik issues yet.'}
          </p>
        }
      >
        <Progress
          value={issues().completionPct}
          tone="success"
          size="sm"
          aria-label="Issues completion"
        />
        <div class="tnum flex flex-wrap items-center gap-x-3 gap-y-1 text-meta text-muted">
          <span>
            <strong class="font-medium text-fg">{issues().ready}</strong> ready
          </span>
          <span>
            <strong class="font-medium text-fg">{issues().inProgress}</strong> active
          </span>
          <span>
            <strong class="font-medium text-fg">{issues().done}</strong> done (
            {issues().completionPct}%)
          </span>
        </div>

        <Show when={issues().highlights.length > 0}>
          <ul class="divide-y divide-line/60">
            <For each={issues().highlights.slice(0, 4)}>
              {(issue) => (
                <li>
                  <RowButton
                    onClick={() => props.ctrl.handleOpenIssue(issue.id)}
                    class="cursor-pointer gap-2 rounded-none py-1.5 text-body transition-colors hover:bg-transparent hover:text-accent-text"
                  >
                    <span class="tnum shrink-0 font-mono text-muted">
                      {priorityLabel(issue.priority)}
                    </span>
                    <TruncateTooltip
                      title={issue.title}
                      triggerClass="min-w-0 flex-1 truncate font-medium text-fg"
                    >
                      {issue.title}
                    </TruncateTooltip>
                    <span class={cn('shrink-0', toneTextClass(issueStatusTone(issue.status)))}>
                      {issue.status}
                    </span>
                  </RowButton>
                </li>
              )}
            </For>
          </ul>
        </Show>
      </Show>
    </section>
  );
}

export function OverviewGraphSection(props: OverviewSectionProps): JSX.Element {
  const ov = () => props.ctrl.overview();
  const canvas = () => props.ctrl.bundle()?.canvasSummary;
  const graph = () => props.ctrl.bundle()?.graphStatus ?? null;
  const mem = () => props.ctrl.bundle()?.memStats ?? null;

  return (
    <section class={cn('flex flex-col gap-2 py-4 first:pt-0', props.class)}>
      <div class="flex items-center justify-between gap-2">
        <SectionLabel as="h2">Code Graph & Canvas</SectionLabel>
        <Show when={graph()?.indexed !== true}>
          <Button
            variant="secondary"
            size="sm"
            disabled={props.ctrl.buildingGraph()}
            onClick={() => props.ctrl.handleBuildGraph()}
            class="h-6 px-2"
          >
            <span>{props.ctrl.buildingGraph() ? 'Indexing…' : 'Build Graph'}</span>
          </Button>
        </Show>
      </div>

      <div class="tnum grid grid-cols-2 gap-x-4 gap-y-1.5 text-meta text-muted">
        <div>
          Graph:{' '}
          <strong class="font-medium text-fg">
            {graph()?.indexed === true
              ? `${(graph()?.symbols ?? 0).toLocaleString()} syms`
              : 'Unindexed'}
          </strong>
        </div>
        <div>
          Boards:{' '}
          <strong class="font-medium text-fg">
            {ov()?.canvas_board_count ?? canvas()?.boardCount ?? 0} ({canvas()?.thoughtCount ?? 0}{' '}
            cards)
          </strong>
        </div>
        <div>
          Memory: <strong class="font-medium text-fg">{mem()?.observation_count ?? 0} obs</strong>
        </div>
        <div>
          Queue:{' '}
          <strong class="font-medium text-fg">
            {canvas()?.activeJobs ?? 0} run · {canvas()?.queuedJobs ?? 0} queued
          </strong>
        </div>
      </div>
    </section>
  );
}

export function OverviewProjectsSection(props: OverviewSectionProps): JSX.Element {
  const ov = () => props.ctrl.overview();
  const dir = () => props.ctrl.directorySummary();

  return (
    <section class={cn('flex flex-col gap-2 py-4 first:pt-0', props.class)}>
      <div class="flex items-center justify-between gap-2">
        <SectionLabel as="h2">Projects ({projectCountTotal(props.ctrl)})</SectionLabel>
        <Show when={isLocalEnv()}>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => props.ctrl.handleBrowseFolder()}
            class="text-accent-text hover:underline"
          >
            Browse…
          </Button>
        </Show>
      </div>

      <div class="tnum flex flex-wrap items-center gap-x-3 gap-y-1 text-meta text-muted">
        <span>
          <strong class="font-medium text-fg">{dir().openTabCount}</strong> open
        </span>
        <span>
          <strong class="font-medium text-fg">{ov()?.sibling_project_count ?? 0}</strong> nearby
        </span>
        <span>
          <strong class="font-medium text-fg">{ov()?.canvas_project_count ?? 0}</strong> canvas
        </span>
      </div>

      <Show
        when={dir().items.length > 0}
        fallback={<EmptyState variant="compact" title="No sibling projects discovered yet" />}
      >
        <ul class="max-h-40 divide-y divide-line/60 overflow-y-auto">
          <For each={dir().items}>
            {(proj) => (
              <li>
                <RowButton
                  {...repoFileDragAttrs(proj.path, '.', true)}
                  onClick={() => props.ctrl.handleSwitchProject(proj.path)}
                  class="cursor-pointer justify-between gap-2 rounded-none py-1.5 text-body transition-colors hover:bg-transparent hover:text-accent-text"
                >
                  <span class="flex min-w-0 items-center gap-2">
                    <span
                      class={cn(
                        'size-1.5 shrink-0 rounded-pill',
                        proj.isActive ? 'bg-success' : 'bg-muted/40',
                      )}
                      aria-hidden="true"
                    />
                    <span
                      class={cn('truncate', proj.isActive ? 'font-semibold text-fg' : 'text-fg/85')}
                    >
                      {proj.name}
                    </span>
                  </span>
                  <span class="shrink-0 text-code text-muted">
                    {proj.isFabrik ? 'fabrik' : 'git'}
                  </span>
                </RowButton>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </section>
  );
}

export function OverviewActivitySection(props: OverviewActivitySectionProps): JSX.Element {
  const ov = () => props.ctrl.overview();
  const memCtx = () => props.ctrl.bundle()?.memContext ?? null;
  const recentObs = () => props.ctrl.bundle()?.recentObservations ?? [];
  const hasActivity = (): boolean =>
    recentObs().length > 0 ||
    (memCtx()?.decisions.length ?? 0) > 0 ||
    (ov()?.recent_files.length ?? 0) > 0;

  return (
    <Show
      when={hasActivity()}
      fallback={
        <Show when={props.showEmpty === true}>
          <section class={cn('flex flex-col gap-2 py-4 first:pt-0', props.class)}>
            <SectionLabel as="h2">Recent Activity</SectionLabel>
            <EmptyState variant="compact" title="No recent memory observations or files yet" />
          </section>
        </Show>
      }
    >
      <section class={cn('flex flex-col gap-2 py-4 first:pt-0', props.class)}>
        <SectionLabel as="h2">Recent Activity</SectionLabel>
        <ul class="divide-y divide-line/60">
          <For
            each={(recentObs().length > 0 ? recentObs() : (memCtx()?.decisions ?? [])).slice(0, 3)}
          >
            {(obs) => (
              <li>
                <RowButton
                  onClick={() => props.ctrl.handleOpenMemory(obs.id)}
                  class="cursor-pointer gap-2 rounded-none py-1.5 text-body transition-colors hover:bg-transparent hover:text-accent-text"
                >
                  <span class="shrink-0 font-mono text-muted">{obs.kind}</span>
                  <TruncateTooltip title={obs.title} triggerClass="min-w-0 flex-1 truncate text-fg">
                    {obs.title}
                  </TruncateTooltip>
                </RowButton>
              </li>
            )}
          </For>
          <For each={(ov()?.recent_files ?? []).slice(0, 3)}>
            {(file) => (
              <li>
                <OverviewFileContextTarget
                  path={file.path}
                  isDir={false}
                  isActiveMarkdown={props.ctrl.activeMdPath() === file.path}
                  ctrl={props.ctrl}
                >
                  <RowButton
                    {...repoFileDragAttrs(props.ctrl.repo(), file.path, false)}
                    onClick={() => props.ctrl.handleOpenFile(file.path)}
                    class="cursor-pointer justify-between gap-2 rounded-none py-1.5 text-body transition-colors hover:bg-transparent hover:text-accent-text"
                  >
                    <span class="flex min-w-0 flex-1 items-center gap-1.5">
                      <span
                        class={cn(resolveFileIconClass(file.path), 'size-3.5 shrink-0')}
                        aria-hidden="true"
                      />
                      <TruncateTooltip
                        title={formatCurrentDisplayPath(file.path)}
                        triggerClass="min-w-0 flex-1 truncate font-mono text-fg/85"
                      >
                        {file.name}
                      </TruncateTooltip>
                    </span>
                    <span class="tnum shrink-0 text-muted">
                      {formatRelativeIso(file.modified_at)}
                    </span>
                  </RowButton>
                </OverviewFileContextTarget>
              </li>
            )}
          </For>
        </ul>
      </section>
    </Show>
  );
}

export function OverviewWorkspaceSections(props: OverviewWorkspaceSectionsProps): JSX.Element {
  const ov = () => props.ctrl.overview();

  return (
    <aside aria-label="About repository" class="flex flex-col divide-y divide-line">
      <OverviewAboutSection ctrl={props.ctrl} />
      <OverviewLanguageGraph
        overview={ov()}
        loading={props.ctrl.overviewLoading() && ov() === null}
      />
      <OverviewIssuesSection ctrl={props.ctrl} />
      <OverviewGraphSection ctrl={props.ctrl} />
      <OverviewProjectsSection ctrl={props.ctrl} />
      <OverviewActivitySection ctrl={props.ctrl} />
    </aside>
  );
}
