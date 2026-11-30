import { EmptyState } from '../../components/ui/empty-state';
import { type JSX, For, Show } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type { C360Result, ImpactNode, ImpactResult, TraceResult } from '../../types/graph';
import { compactTitle } from './lookup-columns';
import {
  CompactList,
  LOOKUP_PANEL_BLOCK,
  LOOKUP_PANEL_TITLE,
  LOOKUP_SECTION_LABEL,
  renderNodeCard,
} from './lookup-node-panels';

/** Context360 symbol bundle panel — flat sidebar block. */
export function ContextPanel(props: {
  readonly c360: C360Result | null;
  readonly onSelect: (id: string) => void;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
}): JSX.Element {
  return (
    <Show when={props.c360}>
      {(c360) => {
        const fileRef = (): string => {
          const sym = c360().symbol;
          if (sym.path === '') {
            return '';
          }
          return sym.line > 0 ? `${sym.path}:${sym.line}` : sym.path;
        };
        return (
          <div class={LOOKUP_PANEL_BLOCK}>
            <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>context {c360().symbol.id}</h4>
            <Show when={c360().extra.stale_warn === true}>
              <div class="px-2">
                <Badge variant="warning">stale index</Badge>
              </div>
            </Show>
            <div class="space-y-0.5 px-2">
              <p class="break-all text-code text-muted">
                {c360().symbol.signature ?? c360().symbol.name}
              </p>
              <div class="flex items-center gap-1">
                <Show
                  when={fileRef() !== '' && props.onOpenFile !== undefined}
                  fallback={
                    <p class="min-w-0 flex-1 text-code text-muted">
                      {c360().symbol.lang} · {c360().symbol.path}:{c360().symbol.line}
                      {c360().symbol.godnode === 1 ? ' · god' : ''}
                    </p>
                  }
                >
                  <FastTip label="Open read-only view" triggerClass="min-w-0 flex-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => props.onOpenFile?.(fileRef())}
                      class="h-auto min-w-0 w-full justify-start whitespace-normal break-all px-0 text-left text-code text-accent-text hover:underline"
                    >
                      {c360().symbol.lang} · {c360().symbol.path}:{c360().symbol.line}
                      {c360().symbol.godnode === 1 ? ' · god' : ''}
                    </Button>
                  </FastTip>
                </Show>
                <Show when={fileRef() !== '' && props.onRevealInExplorer !== undefined}>
                  <IconButton
                    icon="i-mdi-folder-open-outline"
                    label={`Reveal ${c360().symbol.path} in Explorer`}
                    size="sm"
                    variant="ghost"
                    onClick={() => props.onRevealInExplorer?.(fileRef())}
                  />
                </Show>
                <Show when={fileRef() !== '' && props.onOpenInEditor !== undefined}>
                  <IconButton
                    icon="i-mdi-open-in-new"
                    label={`Open ${c360().symbol.path} in Code Editor`}
                    size="sm"
                    variant="ghost"
                    onClick={() => props.onOpenInEditor?.(fileRef())}
                  />
                </Show>
              </div>
            </div>
            <p class="px-2 text-meta">
              {c360().extra.callers.length} callers · {c360().extra.callees.length} callees ·{' '}
              {c360().extra.file.length} file · {c360().extra.processes.length} processes ·{' '}
              {c360().extra.routes.length} routes
            </p>
            <Show when={c360().extra.callers.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>callers</p>
              <CompactList nodes={c360().extra.callers} onSelect={(id) => props.onSelect(id)} />
            </Show>
            <Show when={c360().extra.callees.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>callees</p>
              <CompactList nodes={c360().extra.callees} onSelect={(id) => props.onSelect(id)} />
            </Show>
            <Show when={c360().extra.file.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>file</p>
              <CompactList nodes={c360().extra.file} onSelect={(id) => props.onSelect(id)} />
            </Show>
            <Show when={c360().extra.community != null}>
              <p class={LOOKUP_SECTION_LABEL}>
                community {c360().extra.community?.label ?? ''} (size{' '}
                {c360().extra.community?.size ?? 0})
              </p>
              <CompactList
                nodes={c360().extra.community?.members ?? []}
                onSelect={(id) => props.onSelect(id)}
              />
            </Show>
            <Show when={c360().extra.processes.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>processes</p>
              <For each={c360().extra.processes}>
                {(p) => (
                  <p class="truncate px-2 text-meta">
                    {p.kind} · {p.label} · {p.id}
                  </p>
                )}
              </For>
            </Show>
            <Show when={c360().extra.routes.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>routes</p>
              <For each={c360().extra.routes}>
                {(r) => (
                  <p class="truncate px-2 text-code text-muted">
                    {r.method} {r.pattern} · {r.framework}
                  </p>
                )}
              </For>
            </Show>
            <Show when={c360().extra.imports.length > 0}>
              <p class={LOOKUP_SECTION_LABEL}>imports</p>
              <For each={c360().extra.imports}>
                {(i) => <p class="truncate px-2 text-code text-muted">{i}</p>}
              </For>
            </Show>
          </div>
        );
      }}
    </Show>
  );
}

/** Impact card grouped by depth with amb + via_hub badges — flat block. */
export function ImpactPanel(props: {
  readonly impact: ImpactResult | null;
  readonly onSelect: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.impact}>
      {(impact) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'px-2')}>
            impact {impact().symbol} (total {impact().total})
          </h4>
          <Show when={impact().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <For each={impact().extra.depths}>
            {(depth) => (
              <div class="space-y-0.5">
                <p class={LOOKUP_SECTION_LABEL}>
                  depth {depth.depth}: {depth.count}
                </p>
                <div class="divide-y divide-line border-t border-line">
                  <For each={depth.nodes}>
                    {(n: ImpactNode) => (
                      <>
                        {renderNodeCard({
                          id: n.id,
                          kind: n.kind,
                          path: n.path,
                          line: n.line,
                          sig: n.sig,
                          pr: n.pr,
                          amb: n.amb,
                          onSelect: (id) => props.onSelect(id),
                        })}
                      </>
                    )}
                  </For>
                </div>
              </div>
            )}
          </For>
          <Show when={impact().extra.via_hub.length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>via hub ({impact().extra.via_hub.length})</p>
            <div class="divide-y divide-line border-t border-line">
              <For each={impact().extra.via_hub}>
                {(n: ImpactNode) => (
                  <>
                    {renderNodeCard({
                      id: n.id,
                      kind: n.kind,
                      path: n.path,
                      line: n.line,
                      sig: n.sig,
                      pr: n.pr,
                      amb: n.amb,
                      god: true,
                      onSelect: (id) => props.onSelect(id),
                    })}
                  </>
                )}
              </For>
            </div>
          </Show>
        </div>
      )}
    </Show>
  );
}

/** Trace panel: per-hop kind+conf, alt chain, nearest fallback — flat block. */
export function TracePanel(props: {
  readonly trace: TraceResult | null;
  readonly onSelect: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.trace}>
      {(trace) => (
        <div class={LOOKUP_PANEL_BLOCK}>
          <h4 class={cn(LOOKUP_PANEL_TITLE, 'flex items-center gap-1.5 px-2')}>
            trace{' '}
            {trace().extra.found ? (
              <Badge variant="success">found</Badge>
            ) : (
              <Badge variant="warning">no path</Badge>
            )}
          </h4>
          <Show when={trace().extra.stale_warn === true}>
            <div class="px-2">
              <Badge variant="warning">stale index</Badge>
            </div>
          </Show>
          <div class="divide-y divide-line border-t border-line">
            <For each={trace().extra.chain ?? []}>
              {(step, i) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => props.onSelect(step.node.id)}
                  class="h-7 w-full justify-start gap-2 px-2 text-left"
                >
                  <Badge variant="neutral" class="shrink-0">
                    {i()}
                  </Badge>
                  <TruncateTooltip
                    title={compactTitle(step.node)}
                    triggerClass="min-w-0 flex-1 truncate text-code text-card-fg"
                  >
                    {compactTitle(step.node)}
                  </TruncateTooltip>
                  <Show when={step.via != null}>
                    <span class="shrink-0 text-code text-muted">
                      {step.via?.kind} · {step.via?.conf}
                    </span>
                  </Show>
                </Button>
              )}
            </For>
          </div>
          <Show when={(trace().extra.alt ?? []).length > 0}>
            <p class={LOOKUP_SECTION_LABEL}>alt</p>
            <For each={trace().extra.alt ?? []}>
              {(step) => (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => props.onSelect(step.node.id)}
                  class="h-auto w-full justify-start px-2 py-1 text-left text-code hover:underline"
                >
                  <TruncateTooltip
                    title={`${compactTitle(step.node)}${step.via != null ? ` (${step.via.kind} · ${step.via.conf})` : ''}`}
                    triggerClass="min-w-0 flex-1 truncate"
                  >
                    {compactTitle(step.node)}
                    {step.via != null ? ` (${step.via.kind} · ${step.via.conf})` : ''}
                  </TruncateTooltip>
                </Button>
              )}
            </For>
          </Show>
          <Show when={!trace().extra.found}>
            <Show
              when={trace().extra.nearest}
              fallback={<EmptyState variant="compact" class="px-2" title="no path, no nearest" />}
            >
              {(nearest) => (
                <>
                  <p class={LOOKUP_SECTION_LABEL}>nearest (distance {nearest().distance})</p>
                  <CompactList nodes={[nearest().node]} onSelect={(id) => props.onSelect(id)} />
                </>
              )}
            </Show>
          </Show>
        </div>
      )}
    </Show>
  );
}
