import { For, Show, splitProps, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { IconButton } from '../ui/icon-button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import type { StreamWorkStep } from './stream-coalescer';
import { isRunningStatus } from './stream-coalescer';
import { copyTextBody } from './stream-console-helpers';

export interface InlineStepProps {
  readonly step: StreamWorkStep;
  readonly streaming?: boolean;
}

function editIconClass(operation: string): string {
  const op = operation.toLowerCase();
  if (op.includes('delete') || op.includes('remove')) {
    return 'i-mdi-file-remove-outline text-danger';
  }
  if (op.includes('create') || op.includes('new')) {
    return 'i-mdi-file-plus-outline text-success';
  }
  return 'i-mdi-file-edit-outline text-muted';
}

function diffLineTone(line: string): string {
  if (line.startsWith('+') && !line.startsWith('+++')) {
    return 'bg-success-bg/35 text-success';
  }
  if (line.startsWith('-') && !line.startsWith('---')) {
    return 'bg-danger-bg/35 text-danger';
  }
  if (line.startsWith('@@')) {
    return 'text-muted';
  }
  return 'text-fg';
}

/** Compact inline diff preview reused by the permission card. */
export function CompactDiffPreview(props: {
  readonly diff?: string;
  readonly newText?: string;
  readonly maxLines?: number;
}): JSX.Element {
  const [local] = splitProps(props, ['diff', 'newText', 'maxLines']);
  const lines = (): readonly string[] => {
    const raw = (local.diff ?? '').trim();
    if (raw !== '') {
      return raw.split('\n').slice(0, local.maxLines ?? 40);
    }
    const preview = (local.newText ?? '').trim();
    if (preview === '') {
      return [];
    }
    return preview
      .split('\n')
      .slice(0, local.maxLines ?? 12)
      .map((line) => `+${line}`);
  };
  return (
    <Show when={lines().length > 0}>
      <pre
        class={cn(
          'max-h-60 overflow-auto rounded-control border border-line bg-panel p-2 text-code leading-relaxed',
        )}
      >
        <For each={lines()}>
          {(line) => (
            <div class={cn('whitespace-pre-wrap break-words', diffLineTone(line))}>{line}</div>
          )}
        </For>
      </pre>
    </Show>
  );
}

export function InlineEditStepView(props: InlineStepProps): JSX.Element {
  const [local] = splitProps(props, ['step', 'streaming']);
  const [state, actions] = useAppContext();
  const edit = (): NonNullable<StreamWorkStep['edit']> =>
    local.step.edit ?? { path: '', operation: 'edit' };
  const isRunning = (): boolean => isRunningStatus(local.step.status);
  const openFile = (event: MouseEvent): void => {
    event.stopPropagation();
    const path = edit().path.trim();
    if (path !== '') {
      void actions.openEntity({ kind: 'file', id: path });
    }
  };
  const inspectDiff = (event: MouseEvent): void => {
    event.stopPropagation();
    const diff = (edit().diff ?? '').trim();
    if (diff === '' || actions.openDiffReview === undefined) {
      return;
    }
    actions.openDiffReview({
      title: edit().path,
      diff,
      repoPath: state.currentRepo ?? undefined,
      defaultScope: 'job',
      hasJob: true,
    });
  };
  const copyDiff = (): void => {
    const diff = (edit().diff ?? '').trim();
    if (diff !== '') {
      void copyTextBody(diff);
    }
  };
  return (
    <div class={cn('py-0.5')}>
      <CollapsibleRoot defaultOpen={isRunning()}>
        <FastTip label="Expand diff" triggerClass="block w-full min-w-0">
          <CollapsibleTrigger
            class={cn(
              'group flex w-full items-center gap-1.5 rounded-control px-1 py-0.5 text-left text-meta outline-none transition-colors hover:bg-panel/60 focus-visible:ring-2 focus-visible:ring-accent',
            )}
          >
            <Show
              when={!isRunning()}
              fallback={
                <span
                  class={cn('size-3.5 shrink-0 i-mdi-dots-horizontal text-accent')}
                  aria-hidden="true"
                />
              }
            >
              <span
                class={cn('size-3.5 shrink-0', editIconClass(edit().operation))}
                aria-hidden="true"
              />
            </Show>
            <span class={cn('min-w-0 flex-1 truncate')}>
              <TruncateTip title={edit().path} triggerClass="block truncate">
                <span class={cn('block truncate font-mono text-body-strong text-fg')}>
                  {edit().path || local.step.label}
                </span>
              </TruncateTip>
            </span>
            <Badge variant="info" class="shrink-0">
              {edit().operation || 'edit'}
            </Badge>
            <Show when={(edit().adds ?? 0) > 0}>
              <span class={cn('shrink-0 font-mono tabular-nums text-code text-success')}>
                +{edit().adds ?? 0}
              </span>
            </Show>
            <Show when={(edit().dels ?? 0) > 0}>
              <span class={cn('shrink-0 font-mono tabular-nums text-code text-danger')}>
                −{edit().dels ?? 0}
              </span>
            </Show>
            <Show when={local.step.duration !== undefined}>
              <span class={cn('shrink-0 tabular-nums text-code text-muted/80')}>
                {local.step.duration}
              </span>
            </Show>
            <IconButton label="Open file" icon="i-mdi-open-in-new" size="sm" onClick={openFile} />
            <span
              class={cn(
                'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform group-data-[expanded]:rotate-180',
              )}
              aria-hidden="true"
            />
          </CollapsibleTrigger>
        </FastTip>
        <CollapsibleContent class={cn('stream-collapsible-content pl-5 pt-1')}>
          <div class={cn('flex flex-col gap-1.5')}>
            <div class={cn('flex items-center gap-1.5')}>
              <Show
                when={(edit().diff ?? '').trim() !== '' && actions.openDiffReview !== undefined}
              >
                <Button variant="ghost" size="sm" onClick={inspectDiff}>
                  <span class={cn('i-mdi-file-compare size-3.5')} aria-hidden="true" />
                  <span>Inspect diff</span>
                </Button>
              </Show>
              <Show when={(edit().diff ?? '').trim() !== ''}>
                <IconButton
                  label="Copy diff"
                  icon="i-mdi-content-copy"
                  size="sm"
                  onClick={copyDiff}
                />
              </Show>
              <Show when={edit().truncated === true}>
                <span class={cn('text-code text-muted')}>Truncated</span>
              </Show>
            </div>
            <CompactDiffPreview diff={edit().diff} newText={edit().new_text} />
          </div>
        </CollapsibleContent>
      </CollapsibleRoot>
    </div>
  );
}
