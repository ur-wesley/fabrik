import { Show, splitProps, type JSX } from 'solid-js';
import { ActionTipButton, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Spinner } from '../../components/ui/spinner';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { repoDisplayName } from '../../lib/canvas-project';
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
            <span class="i-mdi-source-repository size-5 shrink-0 text-muted" aria-hidden="true" />
            <Show when={parentPath() !== ''}>
              <TruncateTooltip
                title={parentPath()}
                triggerClass="hidden max-w-52 truncate text-code text-muted sm:inline"
              >
                {parentPath()}
              </TruncateTooltip>
              <span class="hidden text-meta text-muted sm:inline" aria-hidden="true">
                /
              </span>
            </Show>
            <h1 class="m-0 text-lg font-semibold tracking-tight text-fg">{projectName()}</h1>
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
            <ActionTipButton
              label="Open Terminal"
              kbd={
                useHotkeyPrefs().format('workspace.toggleTerminal', { emptyAsBlank: true }) ||
                undefined
              }
              ariaLabel="Open Terminal"
              onClick={() => local.ctrl.handleOpenTerminal()}
              class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-console size-4" aria-hidden="true" />
            </ActionTipButton>
            <ActionTipButton
              label="Open in Code Editor"
              ariaLabel="Open in Code Editor"
              onClick={() => local.ctrl.handleOpenInEditor()}
              class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
            </ActionTipButton>
            <ActionTipButton
              label="Reveal in Explorer"
              ariaLabel="Reveal in Explorer"
              onClick={() => local.ctrl.handleRevealInExplorer()}
              class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-folder-open-outline size-4" aria-hidden="true" />
            </ActionTipButton>
            <Show when={activeSubroute() === 'code'}>
              <OverviewConfigPopover />
            </Show>
            <ActionTipButton
              label="Refresh project overview"
              ariaLabel="Refresh project overview"
              disabled={local.ctrl.loading()}
              onClick={() => local.ctrl.refresh()}
              class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Show
                when={local.ctrl.loading()}
                fallback={<span class="i-mdi-refresh size-4" aria-hidden="true" />}
              >
                <Spinner size="md" />
              </Show>
            </ActionTipButton>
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
                  <Badge variant="neutral" class="tnum px-1.5 py-0 text-2xs">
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
