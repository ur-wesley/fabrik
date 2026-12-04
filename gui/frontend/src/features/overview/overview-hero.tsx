import { Show, splitProps, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { Spinner } from '../../components/ui/spinner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { repoDisplayName } from '../../lib/canvas-project';
import { repoFileDragAttrs } from '../../lib/launcher';
import { parentOf } from '../../lib/repo';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import type { OverviewSubroute } from '../../types/workspace';
import { OverviewConfigPopover } from './overview-config-popover';
import type { OverviewController } from './use-overview-controller';
import { manifest as wikiManifest, status as wikiStatus } from './wiki-ui-store';

export interface OverviewHeroProps {
  readonly ctrl: OverviewController;
  readonly class?: string;
}

function wikiPageCount(): number {
  return wikiManifest()?.pages?.length ?? 0;
}

function wikiIsStale(): boolean {
  return wikiStatus()?.exists === true && wikiStatus()?.stale === true;
}

export function OverviewHero(props: OverviewHeroProps): JSX.Element {
  const [local] = splitProps(props, ['ctrl', 'class']);
  const hotkeys = useHotkeyPrefs();
  const ov = () => local.ctrl.overview();
  const activeSubroute = (): OverviewSubroute => local.ctrl.state.overviewSubroute ?? 'code';
  const projectName = (): string => ov()?.name || repoDisplayName(local.ctrl.repo());
  const parentPath = (): string =>
    formatCurrentDisplayPath(ov()?.parent ?? parentOf(local.ctrl.repo()));
  const isFabrik = (): boolean =>
    (ov()?.is_fabrik ?? local.ctrl.state.repoInitialized) && (ov()?.has_issues_db ?? true);
  const isGit = (): boolean => ov()?.is_git ?? local.ctrl.state.repoIsGit;

  return (
    <header class={cn('surface-subheader', local.class)}>
      <div
        class={cn(
          'px-4 pt-3 sm:px-6',
          activeSubroute() === 'code' ? 'mx-auto max-w-[1680px]' : 'w-full',
        )}
      >
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
            <Show when={parentPath() !== ''}>
              <span
                {...repoFileDragAttrs(ov()?.parent ?? parentOf(local.ctrl.repo()), '.', true)}
                class="hidden cursor-grab items-center active:cursor-grabbing sm:inline-flex"
              >
                <TruncateTooltip
                  title={parentPath()}
                  triggerClass="max-w-52 truncate text-code text-muted"
                >
                  {parentPath()}
                </TruncateTooltip>
              </span>
              <span class="hidden text-meta text-muted sm:inline" aria-hidden="true">
                /
              </span>
            </Show>
            <span
              {...repoFileDragAttrs(local.ctrl.repo(), '.', true)}
              class="inline-flex min-w-0 cursor-grab items-center gap-2 active:cursor-grabbing"
            >
              <span class="i-mdi-source-repository size-5 shrink-0 text-muted" aria-hidden="true" />
              <h1 class="m-0 text-heading tracking-tight text-fg">{projectName()}</h1>
            </span>
            <Show when={isFabrik()} fallback={<Badge variant="warning">Not initialized</Badge>}>
              <Badge variant="neutral">Fabrik</Badge>
            </Show>
            <Show when={!isFabrik() && !isGit()}>
              <Badge variant="warning">No .git</Badge>
            </Show>
            <Show when={ov()?.has_graph_db === true}>
              <Badge variant="neutral">Graph</Badge>
            </Show>
            <IconButton
              size="sm"
              label="Copy repository path"
              icon="i-mdi-content-copy"
              onClick={() => local.ctrl.handleCopyPath()}
            />
          </div>

          <div class="flex shrink-0 flex-wrap items-center gap-1.5">
            <Show when={ov()?.exists === true && !isFabrik()}>
              <Button
                variant="primary"
                size="sm"
                disabled={local.ctrl.state.initInProgress}
                onClick={() => void local.ctrl.actions.initProject()}
              >
                <Show
                  when={local.ctrl.state.initInProgress}
                  fallback={<span class="size-4 i-mdi-rocket-launch-outline" aria-hidden="true" />}
                >
                  <Spinner size="md" />
                </Show>
                <span>
                  {local.ctrl.state.initInProgress ? 'Initializing…' : 'Initialize Fabrik'}
                </span>
              </Button>
            </Show>
            <IconButton
              icon="i-mdi-console"
              label="Open Terminal"
              shortcut={
                hotkeys.format('workspace.toggleTerminal', { emptyAsBlank: true }) || undefined
              }
              onClick={() => local.ctrl.handleOpenTerminal()}
            />
            <Show when={isLocalEnv()}>
              <IconButton
                icon="i-mdi-open-in-new"
                label="Open in Code Editor"
                onClick={() => local.ctrl.handleOpenInEditor()}
              />
              <IconButton
                icon="i-mdi-folder-open-outline"
                label="Reveal in Explorer"
                onClick={() => local.ctrl.handleRevealInExplorer()}
              />
            </Show>
            <Show when={activeSubroute() === 'code'}>
              <OverviewConfigPopover />
            </Show>
            <IconButton
              icon="i-mdi-refresh"
              label="Refresh project overview"
              disabled={local.ctrl.loading()}
              onClick={() => local.ctrl.refresh()}
            />
          </div>
        </div>

        <nav aria-label="Overview sections" class="mt-2 flex items-center">
          <Tabs
            value={activeSubroute()}
            onChange={(next) => {
              if (next === 'code' || next === 'wiki' || next === 'git') {
                local.ctrl.actions.openOverview?.(next);
              }
            }}
          >
            <TabsList variant="underline" class="border-b-0">
              <TabsTrigger value="code" data-testid="overview-subroute-code" class="h-8 px-2.5">
                <span class="i-mdi-code-tags size-4 shrink-0" aria-hidden="true" />
                <span>Code</span>
              </TabsTrigger>
              <TabsTrigger value="wiki" data-testid="overview-subroute-wiki" class="h-8 px-2.5">
                <span class="i-mdi-book-open-variant size-4 shrink-0" aria-hidden="true" />
                <span>Wiki</span>
                <Show when={wikiPageCount() > 0}>
                  <Badge variant="neutral" class="tnum px-1.5 py-0 text-dense">
                    {wikiPageCount()}
                  </Badge>
                </Show>
                <Show when={wikiIsStale()}>
                  <span class="size-1.5 shrink-0 rounded-pill bg-warning" aria-hidden="true" />
                </Show>
              </TabsTrigger>
              <Show when={isGit()}>
                <TabsTrigger value="git" data-testid="overview-subroute-git" class="h-8 px-2.5">
                  <span class="i-mdi-source-branch size-4 shrink-0" aria-hidden="true" />
                  <span>Git</span>
                </TabsTrigger>
              </Show>
            </TabsList>
          </Tabs>
        </nav>
      </div>
    </header>
  );
}
