import { EmptyState } from '../../components/ui/empty-state';
import { type JSX, For, Show } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type {
  CypherResult,
  DetectChangesResult,
  GodsResult,
  RenameResult,
  RouteMapResult,
} from '../../types/graph';
import {
  CompactList,
  copyAndFocus,
  LOOKUP_PANEL_BLOCK,
  LOOKUP_PANEL_TITLE,
  LOOKUP_SECTION_LABEL,
} from './lookup-node-panels';

/** Detect panel: files + symbols + processes + communities — flat block. */
export function DetectPanel(props: {
  readonly detect: DetectChangesResult | null;
  readonly onSelect?: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.detect}>
      {(detect) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>changes vs {detect().ref}</h4>
          <Show when={detect().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <p class="px-2 text-meta">
            {detect().extra.files.length} files · {detect().extra.symbols.length} symbols ·{' '}
            {detect().extra.processes.length} processes · {detect().extra.communities.length}{' '}
            communities
          </p>
          <Show when={detect().extra.files.length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>files</p>
            <For each={detect().extra.files}>
              {(f) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => copyAndFocus(f, undefined)}
                  class="h-auto w-full justify-start px-2 py-1 text-left text-code"
                >
                  <TruncateTooltip title={f} triggerClass="min-w-0 flex-1 truncate">
                    {f}
                  </TruncateTooltip>
                </Button>
              )}
            </For>
          </Show>
          <Show when={detect().extra.symbols.length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>symbols</p>
            <CompactList nodes={detect().extra.symbols} onSelect={props.onSelect} />
          </Show>
          <Show when={detect().extra.processes.length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>processes</p>
            <For each={detect().extra.processes}>
              {(p) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => copyAndFocus(p.id, props.onSelect)}
                  class="h-auto w-full justify-start px-2 py-1 text-left text-body"
                >
                  <TruncateTooltip
                    title={`${p.kind} · ${p.label} · ${p.id}`}
                    triggerClass="min-w-0 flex-1 truncate"
                  >
                    {p.kind} · {p.label} · {p.id}
                  </TruncateTooltip>
                </Button>
              )}
            </For>
          </Show>
          <Show when={detect().extra.communities.length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>communities</p>
            <For each={detect().extra.communities}>
              {(c) => (
                <p class="truncate px-2 text-meta">
                  {c.id} · {c.label}
                </p>
              )}
            </For>
          </Show>
        </div>
      )}
    </Show>
  );
}

/** God-nodes strip — flat divider rows. */
export function GodsPanel(props: {
  readonly gods: GodsResult | null;
  readonly onSelect: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.gods}>
      {(gods) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>god nodes ({gods().extra.gods.length})</h4>
          <Show when={gods().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <div class="divide-y divide-line border-t border-line">
            <For each={gods().extra.gods}>
              {(g) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => props.onSelect(g.id)}
                  class="h-7 w-full justify-start gap-2 px-2 text-left text-code"
                >
                  <TruncateTooltip title={g.id} triggerClass="min-w-0 flex-1 truncate text-card-fg">
                    {g.id}
                  </TruncateTooltip>
                  <span class="shrink-0 tabular-nums text-muted">
                    pr {g.pr.toFixed(2)} · {g.in}/{g.out}
                    {g.community !== undefined ? ` · c${g.community}` : ''}
                  </span>
                </Button>
              )}
            </For>
          </div>
          <Show when={gods().extra.gods.length === 0}>
            <EmptyState variant="compact" class="px-2" title="no god nodes" />
          </Show>
        </div>
      )}
    </Show>
  );
}

/** Route-map tab rows — flat divider rows. */
export function RoutesPanel(props: {
  readonly routes: RouteMapResult | null;
  readonly onSelect?: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.routes}>
      {(routes) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>routes ({routes().extra.routes.length})</h4>
          <Show when={(routes().extra.hint ?? '') !== ''}>
            <p class="px-2 text-meta">{routes().extra.hint ?? ''}</p>
          </Show>
          <Show when={routes().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <div class="divide-y divide-line border-t border-line">
            <For each={routes().extra.routes}>
              {(r) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => copyAndFocus(r.handler, props.onSelect)}
                  class="h-auto w-full justify-start px-2 py-1 text-left text-code"
                >
                  <TruncateTooltip
                    title={`${r.method} ${r.pattern} → ${r.handler}${(r.process ?? '') !== '' ? ` · ${r.process ?? ''}` : ''} · ${r.framework}`}
                    triggerClass="min-w-0 flex-1 truncate"
                  >
                    {r.method} {r.pattern} → {r.handler}
                    {(r.process ?? '') !== '' ? ` · ${r.process ?? ''}` : ''} · {r.framework}
                  </TruncateTooltip>
                </Button>
              )}
            </For>
          </div>
          <Show when={routes().extra.routes.length === 0}>
            <EmptyState variant="compact" class="px-2" title="no routes" />
          </Show>
        </div>
      )}
    </Show>
  );
}

/** Rename dry-run dialog body — flat block. */
export function RenamePanel(props: {
  readonly rename: RenameResult | null;
  readonly onSelect?: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.rename}>
      {(rename) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>
            rename dry-run {rename().extra.symbol} — {rename().extra.files_touched} files touched
          </h4>
          <Show when={(rename().extra.refused ?? '') !== ''}>
            <p class="px-2 text-body text-danger">refused: {rename().extra.refused ?? ''}</p>
          </Show>
          <Show when={rename().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <div class="divide-y divide-line border-t border-line">
            <For each={rename().extra.occurrences}>
              {(o) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => copyAndFocus(o.path, undefined)}
                  class="h-auto w-full justify-start px-2 py-1 text-left text-code"
                >
                  <TruncateTooltip
                    title={`${o.path}:${o.line} · conf ${o.conf}${(o.amb ?? 0) === 1 ? ' · amb' : ''}`}
                    triggerClass="min-w-0 flex-1 truncate"
                  >
                    {o.path}:{o.line} · conf {o.conf}
                    {(o.amb ?? 0) === 1 ? ' · amb' : ''}
                  </TruncateTooltip>
                </Button>
              )}
            </For>
          </div>
          <Show when={rename().extra.occurrences.length === 0}>
            <EmptyState variant="compact" class="px-2" title="no occurrences" />
          </Show>
          <Show when={(rename().extra.callers ?? []).length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>callers</p>
            <CompactList nodes={rename().extra.callers ?? []} onSelect={props.onSelect} />
          </Show>
        </div>
      )}
    </Show>
  );
}

/** Cypher-lite result: rows table + write-clause error — flat block. */
export function CypherPanel(props: {
  readonly cypher: CypherResult | null;
  readonly error: string | null;
  readonly onSelect?: (id: string) => void;
}): JSX.Element {
  return (
    <>
      <Show when={props.error !== null && props.error !== ''}>
        <div class={cn(LOOKUP_PANEL_BLOCK, 'border-b border-danger/40')}>
          <p class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>cypher rejected</p>
          <p class="break-all px-2 text-code text-danger">{props.error ?? ''}</p>
          <p class="px-2 text-meta">
            cypher-lite is read-only — remove CREATE / SET / DELETE / MERGE / semicolons and keep a
            single LIMIT.
          </p>
        </div>
      </Show>
      <Show when={props.cypher}>
        {(cypher) => (
          <div class={LOOKUP_PANEL_BLOCK}>
            <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>cypher · limit {cypher().extra.limit}</h4>
            <p class="break-all px-2 text-code text-muted">{cypher().extra.query}</p>
            <Show when={cypher().extra.stale_warn === true}>
              <div class="px-2">
                <Badge variant="warning">stale index</Badge>
              </div>
            </Show>
            <div class="divide-y divide-line border-t border-line">
              <For each={cypher().extra.rows}>
                {(row) => (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => copyAndFocus(JSON.stringify(row), props.onSelect)}
                    class="h-auto w-full justify-start px-2 py-1 text-left text-code"
                  >
                    <TruncateTooltip
                      title={JSON.stringify(row)}
                      triggerClass="min-w-0 flex-1 truncate"
                    >
                      {JSON.stringify(row)}
                    </TruncateTooltip>
                  </Button>
                )}
              </For>
            </div>
            <Show when={cypher().extra.rows.length === 0}>
              <EmptyState variant="compact" class="px-2" title="no rows" />
            </Show>
          </div>
        )}
      </Show>
    </>
  );
}
