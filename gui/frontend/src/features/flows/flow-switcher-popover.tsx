import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Input } from '../../components/ui/input';
import {
  PopoverBody,
  PopoverContent,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { RowButton } from '../../components/ui/row-button';
import { cn } from '../../lib/utils';
import { parseFlowDefinitionJson } from '../../stores/flow-store-helpers';
import type { CatalogPreset, WorkflowRecord } from '../../types/flow';
import { EmptyState } from '../../components/ui/empty-state';

export interface FlowSwitcherPopoverProps {
  readonly workflows: readonly WorkflowRecord[];
  readonly catalogPresets: readonly CatalogPreset[];
  readonly activeSlug: string | null;
  readonly onSelect: (slug: string) => void;
}

function scopeBadgeVariant(scope: string): 'info' | 'purple' | 'neutral' {
  if (scope === 'preset') return 'info';
  if (scope === 'repo') return 'purple';
  return 'neutral';
}

function stepCountFor(wf: WorkflowRecord): number {
  try {
    return parseFlowDefinitionJson(wf.definition_json).nodes.length;
  } catch {
    return 0;
  }
}

export function FlowSwitcherPopover(props: FlowSwitcherPopoverProps): JSX.Element {
  const [local] = splitProps(props, ['workflows', 'catalogPresets', 'activeSlug', 'onSelect']);
  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal('');

  const presetMeta = createMemo(
    () => new Map(local.catalogPresets.map((p) => [p.slug, p] as const)),
  );

  const activeWorkflow = createMemo(
    () => local.workflows.find((w) => w.slug === local.activeSlug) ?? null,
  );

  const filtered = createMemo(() => {
    const q = query().trim().toLowerCase();
    if (!q) return local.workflows;
    return local.workflows.filter(
      (w) =>
        w.title.toLowerCase().includes(q) ||
        w.slug.toLowerCase().includes(q) ||
        w.description.toLowerCase().includes(q) ||
        w.scope.toLowerCase().includes(q),
    );
  });

  const grouped = createMemo(() => {
    const presets: WorkflowRecord[] = [];
    const custom: WorkflowRecord[] = [];
    for (const w of filtered()) {
      if (w.scope === 'preset') {
        presets.push(w);
      } else {
        custom.push(w);
      }
    }
    return { presets, custom };
  });

  const renderRow = (wf: WorkflowRecord): JSX.Element => {
    const selected = () => wf.slug === local.activeSlug;
    const category = () => presetMeta().get(wf.slug)?.category;
    const steps = () => stepCountFor(wf);
    return (
      <RowButton
        onClick={() => {
          local.onSelect(wf.slug);
          setOpen(false);
          setQuery('');
        }}
        class={cn(
          'flex w-full cursor-pointer flex-col items-start gap-1 rounded-control px-2.5 py-2 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent',
          selected()
            ? 'bg-accent/14 text-fg ring-1 ring-inset ring-accent/35'
            : 'text-fg hover:bg-fg/6',
        )}
      >
        <div class="flex w-full items-center justify-between gap-2">
          <div class="flex min-w-0 flex-1 items-center gap-1.5">
            <span class="truncate text-body-strong text-fg">{wf.title || wf.slug}</span>
            <Show when={selected()}>
              <span class="i-mdi-check size-3.5 shrink-0 text-accent-text" aria-hidden="true" />
            </Show>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <Show when={wf.enabled === true}>
              <Badge variant="success">Armed</Badge>
            </Show>
            <Show when={category()}>{(cat) => <Badge variant="neutral">{cat()}</Badge>}</Show>
            <Show when={wf.scope !== 'preset'}>
              <Badge variant={scopeBadgeVariant(wf.scope)}>{wf.scope}</Badge>
            </Show>
          </div>
        </div>
        <Show when={wf.description}>
          <span class="line-clamp-2 w-full text-meta text-muted">{wf.description}</span>
        </Show>
        <span class="w-full text-code text-muted/80">
          {wf.slug} · {steps()} {steps() === 1 ? 'step' : 'steps'}
        </span>
      </RowButton>
    );
  };

  return (
    <PopoverRoot open={open()} onOpenChange={setOpen}>
      <PopoverTrigger
        aria-label="Active workflow"
        class="flex h-7 max-w-64 min-w-44 cursor-pointer items-center justify-between gap-2 rounded-control border border-field-line bg-field px-2.5 text-meta text-field-fg outline-hidden focus-visible:ring-2 focus-visible:ring-accent"
      >
        <span class="min-w-0 flex-1 truncate text-left font-medium">
          {activeWorkflow()?.title || local.activeSlug || 'Select workflow…'}
        </span>
        <Show when={activeWorkflow()}>
          {(wf) => <span class="shrink-0 text-meta">({wf().scope})</span>}
        </Show>
        <span class="i-mdi-chevron-down size-4 shrink-0 text-muted" aria-hidden="true" />
      </PopoverTrigger>
      <PopoverContent size="lg" class="gap-2">
        <Input
          type="search"
          size="sm"
          value={query()}
          onInput={(e) => setQuery(e.currentTarget.value)}
          placeholder="Filter presets & workflows…"
          class="h-8"
        />
        <PopoverBody class="max-h-80 pr-0.5">
          <Show when={grouped().presets.length > 0}>
            <div class="flex flex-col gap-0.5">
              <div class="px-2.5 pt-1 pb-0.5 text-label text-muted">Machine CI &amp; Presets</div>
              <For each={grouped().presets}>{(wf) => renderRow(wf)}</For>
            </div>
          </Show>
          <Show when={grouped().custom.length > 0}>
            <div
              class={cn(
                'flex flex-col gap-0.5',
                grouped().presets.length > 0 && 'mt-1 border-t border-line/60 pt-2',
              )}
            >
              <div class="px-2.5 pt-1 pb-0.5 text-label text-muted">Repo &amp; Global Flows</div>
              <For each={grouped().custom}>{(wf) => renderRow(wf)}</For>
            </div>
          </Show>
          <Show when={filtered().length === 0}>
            <EmptyState variant="compact" title="No matching workflows" />
          </Show>
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}
