import { Popover } from '@kobalte/core/popover';
import { type JSX, Show } from 'solid-js';
import { cn } from '../../lib/utils';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { GlassSheetField } from '../../components/ui/glass-sheet';
import { IconButton } from '../../components/ui/icon-button';
import { PopoverBody, PopoverContent, PopoverHeader } from '../../components/ui/popover';
import { Checkbox } from '../../components/ui/checkbox';
import { Input } from '../../components/ui/input';
import type { GraphStatus } from '../../types/graph';
import { Spinner } from '../../components/ui/spinner';
import { PaneHeader } from '../../components/ui/pane-header';

export { GraphOpsToolbar } from './lookup-ops-toolbar';

export function staleCount(s: GraphStatus): number {
  if (typeof s.stale_files === 'number') {
    return s.stale_files;
  }
  if (s.stale) {
    return 1;
  }
  return 0;
}

/**
 * Status strip: indexed dot, schema_version, fts_ok, stale, communities/processes.
 * Single h-8 ghost icon row: budget/nodes popover + Build/Rebuild/Check/Repair icons.
 * @param props - Status bar props.
 * @returns Status strip element.
 */
export function LookupStatusBar(props: {
  readonly status: GraphStatus | null;
  readonly busy: boolean;
  readonly buildBusy: boolean;
  readonly budget: number;
  readonly nodes: number;
  readonly snip: boolean;
  readonly onBudget: (budget: number) => void;
  readonly onNodes: (nodes: number) => void;
  readonly onSnip: (snip: boolean) => void;
  readonly onBuild: (fresh: boolean) => void;
  readonly onCheck: () => void;
  readonly onRepair: () => void;
  readonly building: boolean;
}): JSX.Element {
  const handleBudget = (e: InputEvent & { readonly currentTarget: HTMLInputElement }): void => {
    props.onBudget(Number(e.currentTarget.value) || 4000);
  };

  const handleNodes = (e: InputEvent & { readonly currentTarget: HTMLInputElement }): void => {
    props.onNodes(Number(e.currentTarget.value) || 40);
  };

  const handleBuild = (): void => {
    props.onBuild(false);
  };

  const handleRebuild = (): void => {
    props.onBuild(true);
  };

  const handleCheck = (): void => {
    props.onCheck();
  };

  const handleRepair = (): void => {
    props.onRepair();
  };

  const stale = (): number => (props.status === null ? 0 : staleCount(props.status));

  const needsBuildHint = (): boolean => {
    const s = props.status;
    if (s === null) {
      return false;
    }
    return !s.indexed || s.needs_fresh === true || staleCount(s) > 0;
  };

  const lastBuildTitle = (): string => {
    const last = props.status?.last_build ?? '';
    return last !== '' ? `last build ${last}` : 'never built';
  };

  const showSchema = (): boolean => (props.status?.schema_version ?? 0) > 0;
  const ftsBroken = (): boolean => props.status?.fts_ok !== true;
  const showCounts = (): boolean =>
    (props.status?.communities ?? 0) > 0 || (props.status?.processes ?? 0) > 0;

  const budgetLabel = (): string => `${props.budget}·${props.nodes}`;

  return (
    <PaneHeader>
      <span
        class={cn(
          'size-2 shrink-0 rounded-pill',
          props.status?.indexed === true ? 'bg-success' : 'bg-warning',
        )}
      />
      <span class="shrink-0 text-body-strong text-fg">
        {props.status?.indexed === true ? 'Graph Indexed' : 'Needs Indexing'}
      </span>

      <Show when={props.status}>
        {(status) => (
          <TruncateTooltip
            title={lastBuildTitle()}
            triggerClass="min-w-0 flex-1 truncate text-meta"
          >
            {status().files ?? 0} files · {status().symbols ?? 0} symbols · {status().edges ?? 0}{' '}
            edges
            <Show when={showSchema()}> · v{status().schema_version ?? 0}</Show>
            <Show when={showCounts()}>
              {' '}
              · {status().communities ?? 0} communities · {status().processes ?? 0} processes
            </Show>
          </TruncateTooltip>
        )}
      </Show>

      <div class="ml-auto flex shrink-0 items-center gap-0.5">
        <Show when={props.busy || props.building}>
          <span class="inline-flex items-center gap-1 text-meta">
            <Spinner size="sm" />
            <span>loading…</span>
          </span>
        </Show>
        <Show when={props.status?.fts_ok !== undefined}>
          <Badge variant={ftsBroken() ? 'danger' : 'success'} class="shrink-0">
            fts {ftsBroken() ? 'broken' : 'ok'}
          </Badge>
        </Show>
        <Show when={stale() > 0}>
          <Badge variant="warning" class="shrink-0">
            {stale()} stale
          </Badge>
        </Show>
        <Popover>
          <FastTip label="Graph budget and node limit" triggerClass="shrink-0">
            <Popover.Trigger
              class="inline-flex h-7 w-auto shrink-0 cursor-pointer items-center justify-center gap-1 rounded-control bg-transparent px-2 text-muted hover:bg-panel hover:text-accent-fg outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50"
              aria-label="Graph budget and node limit"
            >
              <span class="i-mdi-tune size-4" aria-hidden="true" />
              <span class="text-code leading-none tabular-nums">{budgetLabel()}</span>
            </Popover.Trigger>
          </FastTip>
          <PopoverContent>
            <PopoverHeader
              title="Lookup budget"
              description="How many tokens and node rows a lookup may use."
            />
            <PopoverBody>
              <p class="m-0 text-code text-muted">{'smart lookup --budget <n> --nodes <n>'}</p>
              <GlassSheetField label="Token budget (1–16000)" for="lookup-budget">
                <Input
                  id="lookup-budget"
                  type="number"
                  class="h-8 w-full text-body"
                  min={1}
                  max={16000}
                  value={props.budget}
                  disabled={props.busy}
                  onInput={handleBudget}
                />
              </GlassSheetField>
              <GlassSheetField label="Node rows (1–200)" for="lookup-nodes">
                <Input
                  id="lookup-nodes"
                  type="number"
                  class="h-8 w-full text-body"
                  min={1}
                  max={200}
                  value={props.nodes}
                  disabled={props.busy}
                  onInput={handleNodes}
                />
              </GlassSheetField>
              <GlassSheetField label="Output">
                <Checkbox
                  checked={props.snip}
                  disabled={props.busy}
                  onChange={(next) => props.onSnip(next)}
                  aria-label="Snip signatures in results"
                  class="text-sm text-fg"
                  label="Snip signatures in results"
                />
              </GlassSheetField>
            </PopoverBody>
          </PopoverContent>
        </Popover>
        <IconButton
          icon="i-mdi-hammer"
          label="Build graph"
          disabled={props.buildBusy}
          onClick={handleBuild}
        />
        <IconButton
          icon="i-mdi-refresh"
          label="Rebuild graph from scratch"
          disabled={props.buildBusy}
          onClick={handleRebuild}
        />
        <IconButton
          icon="i-mdi-stethoscope"
          label="Check graph freshness"
          disabled={props.buildBusy}
          onClick={handleCheck}
        />
        <IconButton
          icon="i-mdi-wrench"
          label="Repair full-text index"
          disabled={props.buildBusy}
          onClick={handleRepair}
        />
        <Show when={needsBuildHint()}>
          <Badge variant="warning" class="shrink-0">
            needs build
          </Badge>
        </Show>
      </div>
    </PaneHeader>
  );
}

/** Banner owning the unbuilt/stale Build — flat h-8 hairline, no card.
 * @param props - Banner props.
 * @returns Banner element.
 */
export function BuildBanner(props: {
  readonly indexed: boolean;
  readonly needsFresh?: boolean;
  readonly schemaVersion?: number;
  readonly building: boolean;
  readonly busy: boolean;
  readonly staleFiles: readonly string[];
  readonly onBuild: () => void;
}): JSX.Element {
  const bannerText = (): string => {
    if (props.needsFresh === true) {
      const v = props.schemaVersion ?? 0;
      return v > 0
        ? `Graph schema v${v} — rebuild required`
        : 'Graph schema outdated — rebuild required';
    }
    if (props.indexed) {
      return 'Graph is stale';
    }
    return 'Graph not built';
  };

  const buildLabel = (): string => {
    if (props.building) {
      if (props.needsFresh === true) {
        return 'Rebuilding…';
      }
      return props.indexed ? 'Rebuilding…' : 'Building…';
    }
    if (props.needsFresh === true) {
      return 'Rebuild graph (fresh)';
    }
    return props.indexed ? 'Rebuild graph' : 'Build graph';
  };

  const handleBannerBuild = (): void => {
    props.onBuild();
  };
  return (
    <div class="flex h-8 shrink-0 items-center gap-2 border-b border-warning/40 px-2">
      <TruncateTooltip
        title={bannerText()}
        triggerClass="min-w-0 flex-1 truncate text-body-strong text-card-fg"
      >
        {bannerText()}
        <Show when={props.staleFiles.length > 0}>
          <span class="text-code font-normal text-muted">
            {' '}
            · stale: {props.staleFiles.slice(0, 5).join(', ')}
            {props.staleFiles.length > 5 ? ` (+${props.staleFiles.length - 5})` : ''}
          </span>
        </Show>
      </TruncateTooltip>
      <FastTip label={buildLabel()} disabled={props.busy} triggerClass="shrink-0">
        <Button
          size="sm"
          variant="ghost"
          class="h-7 shrink-0"
          onClick={handleBannerBuild}
          disabled={props.busy}
        >
          <Show
            when={props.building}
            fallback={
              <>
                <span class="i-mdi-database-sync size-4" aria-hidden="true" />
                <span>{buildLabel()}</span>
              </>
            }
          >
            <Spinner size="md" />
            <span>{buildLabel()}</span>
          </Show>
        </Button>
      </FastTip>
    </div>
  );
}

/** Persistent smart-search failure with Retry — flat hairline, no card.
 * @param props - Error card props.
 * @returns Error card element.
 */
export function OverviewErrorCard(props: {
  readonly error: string | null;
  readonly busy: boolean;
  readonly onRetry: () => void;
}): JSX.Element {
  const handleRetry = (): void => {
    props.onRetry();
  };

  return (
    <Show when={props.error}>
      {(message) => (
        <div class="flex h-8 shrink-0 items-center gap-2 border-b border-danger/40 px-2">
          <TruncateTooltip
            title={message()}
            triggerClass="min-w-0 flex-1 truncate text-body-strong text-card-fg"
          >
            graph lookup failed · <span class="text-code font-normal text-muted">{message()}</span>
          </TruncateTooltip>
          <FastTip label="Retry lookup" disabled={props.busy} triggerClass="shrink-0">
            <Button
              size="sm"
              variant="ghost"
              class="h-7 shrink-0"
              disabled={props.busy}
              onClick={handleRetry}
            >
              <span class="i-mdi-refresh size-4" aria-hidden="true" />
              <span>Retry lookup</span>
            </Button>
          </FastTip>
        </div>
      )}
    </Show>
  );
}

/** Persistent backend-unreachable failure with Retry — flat hairline, no card.
 * Surfaces callBackend strict-method errors (Build/Status/Smart) including
 * the attempted binding + fetch paths, instead of a toast-only error.
 * @param props - Error card props.
 * @returns Error card element.
 */
export function StatusErrorCard(props: {
  readonly error: string | null;
  readonly busy: boolean;
  readonly onRetry: () => void;
}): JSX.Element {
  const handleRetry = (): void => {
    props.onRetry();
  };

  return (
    <Show when={props.error}>
      {(message) => (
        <div class="flex h-8 shrink-0 items-center gap-2 border-b border-danger/40 px-2">
          <TruncateTooltip
            title={message()}
            triggerClass="min-w-0 flex-1 truncate text-body-strong text-card-fg"
          >
            {message()}
          </TruncateTooltip>
          <FastTip label="Retry" disabled={props.busy} triggerClass="shrink-0">
            <Button
              size="sm"
              variant="ghost"
              class="h-7 shrink-0"
              disabled={props.busy}
              onClick={handleRetry}
            >
              <span class="i-mdi-refresh size-4" aria-hidden="true" />
              <span>Retry</span>
            </Button>
          </FastTip>
        </div>
      )}
    </Show>
  );
}
