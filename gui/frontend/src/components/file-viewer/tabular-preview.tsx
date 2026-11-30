import { Button } from '../ui/button';
import { createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { parseTabularData, type TabularDelimiter } from '../../lib/tabular-parse';
import { cn, trackSignals } from '../../lib/utils';
import { SelectField } from '../ui/select';
import { DataGridTable } from './data-grid-table';

export interface TabularPreviewProps {
  readonly path: string;
  readonly contents: string;
  readonly truncated?: boolean;
  readonly compact?: boolean;
  readonly class?: string;
}

const DELIMITER_OPTIONS: readonly {
  readonly value: TabularDelimiter | 'auto';
  readonly label: string;
}[] = [
  { value: 'auto', label: 'Auto' },
  { value: ',', label: 'Comma (,)' },
  { value: ';', label: 'Semi (;)' },
  { value: '\t', label: 'Tab' },
  { value: '|', label: 'Pipe (|)' },
];

export function TabularPreview(props: TabularPreviewProps): JSX.Element {
  const [local] = splitProps(props, ['path', 'contents', 'truncated', 'compact', 'class']);

  const [delimiter, setDelimiter] = createSignal<TabularDelimiter | 'auto'>('auto');
  const [hasHeader, setHasHeader] = createSignal(true);

  createEffect(() => {
    trackSignals(local.path);
    setDelimiter('auto');
    setHasHeader(true);
  });

  const parsed = createMemo(() =>
    parseTabularData(local.contents, {
      path: local.path,
      delimiter: delimiter(),
      hasHeader: hasHeader(),
      truncated: local.truncated === true,
    }),
  );

  const statusNote = (): string | null => {
    if (parsed().droppedTrailingPartial) {
      return 'File truncated at 2 MiB; final incomplete row omitted.';
    }
    return null;
  };

  return (
    <DataGridTable
      columns={parsed().headers}
      rows={parsed().rows}
      compact={local.compact}
      statusNote={statusNote()}
      emptyMessage="No rows found in delimited file"
      class={local.class}
      toolbarExtra={
        <div class="flex items-center gap-1.5">
          <div class="w-28">
            <SelectField
              size="sm"
              aria-label="CSV delimiter"
              value={delimiter()}
              onChange={(v) => {
                if (v === 'auto' || v === ',' || v === ';' || v === '\t' || v === '|') {
                  setDelimiter(v);
                }
              }}
              options={DELIMITER_OPTIONS.map((opt) => ({
                value: opt.value,
                label:
                  opt.value === 'auto'
                    ? `Auto (${parsed().detectedDelimiter === '\t' ? 'Tab' : parsed().detectedDelimiter})`
                    : opt.label,
              }))}
              class="h-6 px-1.5"
            />
          </div>

          <Button
            variant="ghost"
            size="sm"
            type="button"
            onClick={() => setHasHeader((h) => !h)}
            class={cn(
              'h-6 cursor-pointer rounded-control border px-2 text-body font-medium transition-colors',
              hasHeader()
                ? 'border-accent/40 bg-accent-bg text-accent-text'
                : 'border-line bg-base text-muted hover:text-fg',
            )}
          >
            Header
          </Button>
        </div>
      }
    />
  );
}
