import { IconButton } from '../ui/icon-button';
import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { formatJsonCellSummary, parseJsonDocument, type JsonValue } from '../../lib/json-parse';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { DataGridTable } from './data-grid-table';

export interface JsonPreviewProps {
  readonly path: string;
  readonly contents: string;
  readonly mode: 'json' | 'jsonl';
  readonly truncated?: boolean;
  readonly compact?: boolean;
  readonly class?: string;
}

type JsonLayoutMode = 'tree' | 'table';

function isJsonArray(value: JsonValue): value is readonly JsonValue[] {
  return Array.isArray(value);
}

function valueMatchesQuery(value: JsonValue, query: string): boolean {
  if (query === '') return true;
  if (value === null) return 'null'.includes(query);
  if (typeof value === 'string') return value.toLowerCase().includes(query);
  if (typeof value === 'number' || typeof value === 'boolean') {
    return String(value).toLowerCase().includes(query);
  }
  if (isJsonArray(value)) {
    return value.some((item) => valueMatchesQuery(item, query));
  }
  return Object.entries(value).some(
    ([k, v]) => k.toLowerCase().includes(query) || valueMatchesQuery(v, query),
  );
}

function renderScalarValue(val: JsonValue): JSX.Element {
  if (val === null) return <span class="text-muted italic">null</span>;
  if (typeof val === 'boolean') return <span class="text-purple">{String(val)}</span>;
  if (typeof val === 'number') return <span class="tnum text-info">{String(val)}</span>;
  if (typeof val === 'string') return <span class="text-success break-all">"{val}"</span>;
  return <span class="text-muted">{formatJsonCellSummary(val)}</span>;
}

function JsonNodeRow(props: {
  readonly keyName: string | null;
  readonly value: JsonValue;
  readonly depth: number;
  readonly expandDepth: number;
  readonly filterQuery: string;
  readonly jsonPath: string;
}): JSX.Element {
  const isComposite = (): boolean => props.value !== null && typeof props.value === 'object';

  const entries = createMemo((): readonly (readonly [string, JsonValue])[] => {
    const val = props.value;
    if (isJsonArray(val)) {
      return val.map((item, idx) => [String(idx), item] as const);
    }
    if (val !== null && typeof val === 'object') {
      return Object.entries(val);
    }
    return [];
  });

  const [expanded, setExpanded] = createSignal(false);

  createEffect(() => {
    const forceDepth = props.expandDepth;
    const q = props.filterQuery;
    if (q !== '') {
      setExpanded(true);
    } else {
      setExpanded(props.depth < forceDepth);
    }
  });

  const visibleEntries = createMemo(() => {
    const q = props.filterQuery;
    if (q === '') return entries();
    return entries().filter(([k, v]) => k.toLowerCase().includes(q) || valueMatchesQuery(v, q));
  });

  const copyNodeValue = (): void => {
    const text =
      typeof props.value === 'string' ? props.value : JSON.stringify(props.value, null, 2);
    void navigator.clipboard.writeText(text).then(() => toast.success('Value copied'));
  };

  return (
    <div class="text-code leading-5">
      <div
        style={{ 'padding-left': `${props.depth * 14 + 6}px` }}
        class="group flex items-start gap-1.5 rounded-control px-1.5 py-0.5 hover:bg-panel/50"
      >
        <Show
          when={isComposite() && entries().length > 0}
          fallback={<span class="w-4 shrink-0" aria-hidden="true" />}
        >
          <IconButton
            size="sm"
            icon={expanded() ? 'i-mdi-chevron-down' : 'i-mdi-chevron-right'}
            label={expanded() ? 'Collapse node' : 'Expand node'}
            onClick={() => setExpanded((v) => !v)}
            class="mt-0.5 size-4"
          />
        </Show>

        <Show when={props.keyName !== null}>
          <span class="shrink-0 text-accent-text">{props.keyName}</span>
          <span class="shrink-0 text-muted">:</span>
        </Show>

        <Show when={isComposite()} fallback={renderScalarValue(props.value)}>
          <span class="text-muted">
            {Array.isArray(props.value) ? `[${entries().length}]` : `{${entries().length}}`}
          </span>
          <Show when={!expanded() && entries().length > 0}>
            <span class="truncate text-muted">{formatJsonCellSummary(props.value)}</span>
          </Show>
        </Show>

        <IconButton
          size="sm"
          icon="i-mdi-content-copy"
          label={`Copy ${props.jsonPath}`}
          type="button"
          onClick={copyNodeValue}
          class="ml-auto hidden shrink-0 cursor-pointer rounded-control px-1 text-muted group-hover:inline-flex hover:text-fg"
        />
      </div>

      <Show when={isComposite() && expanded()}>
        <For each={visibleEntries()}>
          {([childKey, childVal]) => (
            <JsonNodeRow
              keyName={childKey}
              value={childVal}
              depth={props.depth + 1}
              expandDepth={props.expandDepth}
              filterQuery={props.filterQuery}
              jsonPath={`${props.jsonPath}.${childKey}`}
            />
          )}
        </For>
      </Show>
    </div>
  );
}

export function JsonPreview(props: JsonPreviewProps): JSX.Element {
  const [local] = splitProps(props, ['path', 'contents', 'mode', 'truncated', 'compact', 'class']);

  const [layout, setLayout] = createSignal<JsonLayoutMode>('tree');
  const [filter, setFilter] = createSignal('');
  const [expandDepth, setExpandDepth] = createSignal(2);

  const parsed = createMemo(() =>
    parseJsonDocument(local.contents, local.mode, { truncated: local.truncated }),
  );

  createEffect(() => {
    const doc = parsed();
    if (local.mode === 'jsonl' && doc.table !== null) {
      setLayout('table');
    } else {
      setLayout('tree');
    }
    setFilter('');
    setExpandDepth(local.mode === 'jsonl' ? 1 : 2);
  });

  const canShowTable = (): boolean => parsed().table !== null;

  return (
    <div
      data-testid="json-preview"
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}
    >
      <Show
        when={parsed().error === null}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-meta">
            <span class="i-mdi-code-json size-7 text-warning" aria-hidden="true" />
            <p class="text-fg">Could not parse {local.mode.toUpperCase()} structure.</p>
            <p class="font-mono text-danger">{parsed().error}</p>
            <p>Switch to Code view to inspect raw text.</p>
          </div>
        }
      >
        <Show
          when={layout() === 'table' && parsed().table !== null}
          fallback={
            <>
              <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-line bg-panel/40 px-2.5 py-1.5 text-meta">
                <div class="flex items-center gap-2">
                  <Input
                    type="search"
                    value={filter()}
                    onInput={(ev) => setFilter(ev.currentTarget.value)}
                    placeholder="Filter keys or values…"
                    aria-label="Filter JSON tree"
                    class="h-6 w-40 text-body sm:w-52"
                  />
                  <Show when={parsed().errorCount > 0}>
                    <span class="rounded-control bg-warning-bg px-1.5 py-0.5 text-body text-warning">
                      {parsed().errorCount} invalid lines skipped
                    </span>
                  </Show>
                </div>

                <div class="flex items-center gap-1">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setExpandDepth((d) => (d >= 8 ? 2 : 8))}
                    class="h-6 px-2 text-body"
                  >
                    {expandDepth() >= 8 ? 'Collapse' : 'Expand all'}
                  </Button>
                  <Show when={canShowTable()}>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => setLayout('table')}
                      class="h-6 px-2 text-body"
                    >
                      Table
                    </Button>
                  </Show>
                </div>
              </div>

              <div class="min-h-0 flex-1 overflow-auto p-2 select-text">
                <Show when={parsed().root !== null}>
                  <JsonNodeRow
                    keyName={null}
                    value={parsed().root ?? null}
                    depth={0}
                    expandDepth={expandDepth()}
                    filterQuery={filter().trim().toLowerCase()}
                    jsonPath="$"
                  />
                </Show>
              </div>
            </>
          }
        >
          {(() => {
            const tbl = parsed().table;
            return (
              <DataGridTable
                columns={tbl?.columns ?? []}
                rows={tbl?.rows ?? []}
                compact={local.compact}
                statusNote={
                  parsed().errorCount > 0
                    ? `${parsed().errorCount} invalid JSONL line(s) skipped.`
                    : null
                }
                toolbarExtra={
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setLayout('tree')}
                    class="h-6 px-2 text-body"
                  >
                    Tree
                  </Button>
                }
              />
            );
          })()}
        </Show>
      </Show>
    </div>
  );
}
