import { createEffect, createSignal, onCleanup, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { Badge } from '../ui/badge';
import { IconButton } from '../ui/icon-button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import type { StreamWorkStep } from './stream-coalescer';
import { isRunningStatus } from './stream-coalescer';
import { copyTextBody } from './stream-console-helpers';
import { LivePulseDot } from './stream-step-rows';
import { formatElapsed, stepStartMs } from './subagent-roster';

export interface InlineExecProps {
  readonly step: StreamWorkStep;
  readonly streaming?: boolean;
}

function formatDurationMs(ms: number | undefined): string | undefined {
  if (ms === undefined || !Number.isFinite(ms) || ms < 0) {
    return undefined;
  }
  if (ms < 1000) {
    return `${Math.round(ms)}ms`;
  }
  return formatElapsed(ms);
}

export function InlineExecStepView(props: InlineExecProps): JSX.Element {
  const [local] = splitProps(props, ['step', 'streaming']);
  const exec = (): NonNullable<StreamWorkStep['exec']> => local.step.exec ?? {};
  const command = (): string =>
    (exec().command ?? '').trim() || local.step.inputSummary.trim() || local.step.label.trim();
  const output = (): string => (exec().output ?? '').trim() || local.step.outputBody.trim();
  const exitCode = (): number | null => exec().exit_code ?? null;
  const exitVariant = (): 'danger' | 'success' | 'neutral' => {
    const code = exitCode();
    if (code === null) {
      return 'neutral';
    }
    return code === 0 ? 'success' : 'danger';
  };
  const isRunning = (): boolean => isRunningStatus(local.step.status) || exec().running === true;
  const canExpand = (): boolean => isRunning() || output() !== '';
  const [manualOpen, setManualOpen] = createSignal<boolean | null>(null);
  const isOpen = (): boolean => canExpand() && (manualOpen() ?? isRunning());
  const [now, setNow] = createSignal(Date.now());

  createEffect(() => {
    if (!isRunning()) {
      return;
    }
    setNow(Date.now());
    const timer = setInterval(() => {
      setNow(Date.now());
    }, 1000);
    onCleanup(() => {
      clearInterval(timer);
    });
  });

  const durationText = (): string | undefined => {
    if (isRunning()) {
      const start = stepStartMs(local.step);
      return start !== undefined ? formatElapsed(now() - start) : undefined;
    }
    return local.step.duration ?? formatDurationMs(exec().duration_ms);
  };

  const copyCommand = (): void => {
    if (command() !== '') {
      void copyTextBody(command());
    }
  };
  const copyOutput = (): void => {
    if (output() !== '') {
      void copyTextBody(output());
    }
  };
  return (
    <div class={cn('py-0.5')}>
      <CollapsibleRoot open={isOpen()} onOpenChange={setManualOpen} disabled={!canExpand()}>
        <div
          class={cn(
            'flex items-center gap-1 rounded-control px-1 py-0.5 transition-colors',
            isRunning() ? 'border border-accent/25 bg-accent/6' : 'hover:bg-panel/60',
          )}
        >
          <FastTip label={canExpand() ? 'Expand output' : command()} triggerClass="min-w-0 flex-1">
            <CollapsibleTrigger
              class={cn(
                'group flex w-full min-w-0 items-center gap-1.5 rounded-control py-0.5 text-left text-meta outline-none focus-visible:ring-2 focus-visible:ring-accent',
                canExpand() ? 'cursor-pointer' : 'cursor-default',
              )}
            >
              <Show when={!isRunning()} fallback={<LivePulseDot tone="accent" />}>
                <span
                  class={cn('i-mdi-console-line size-3.5 shrink-0 text-muted')}
                  aria-hidden="true"
                />
              </Show>
              <span class={cn('min-w-0 flex-1 truncate font-mono text-code text-fg')}>
                <TruncateTip title={command()} triggerClass="block truncate">
                  <span class={cn('block truncate')}>$ {command()}</span>
                </TruncateTip>
              </span>
              <Show when={(exec().cwd ?? '').trim() !== ''}>
                <span class={cn('shrink-0 truncate font-mono text-code text-muted/80')}>
                  {(exec().cwd ?? '').trim()}
                </span>
              </Show>
              <Show when={isRunning()}>
                <Badge variant="info" dot class="shrink-0">
                  {durationText() !== undefined ? `Running · ${durationText()}` : 'Running'}
                </Badge>
              </Show>
              <Show when={!isRunning() && exitCode() !== null}>
                <Badge variant={exitVariant()} class="shrink-0">
                  exit {exitCode() ?? 0}
                </Badge>
              </Show>
              <Show when={!isRunning() && durationText() !== undefined}>
                <span class={cn('shrink-0 tabular-nums text-code text-muted/80')}>
                  {durationText()}
                </span>
              </Show>
              <Show when={canExpand()}>
                <span
                  class={cn(
                    'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform duration-fast group-data-[expanded]:rotate-180',
                  )}
                  aria-hidden="true"
                />
              </Show>
            </CollapsibleTrigger>
          </FastTip>
          <IconButton
            label="Copy command"
            icon="i-mdi-content-copy"
            size="sm"
            onClick={copyCommand}
          />
        </div>
        <Show when={canExpand()}>
          <CollapsibleContent
            data-testid="exec-step-content"
            class={cn('stream-collapsible-content pl-5 pt-1')}
          >
            <Show
              when={output() !== ''}
              fallback={
                <div
                  data-testid="exec-pending-output"
                  class={cn(
                    'flex items-center gap-2 rounded-control border border-line/70 bg-panel/60 px-2.5 py-1.5 text-meta text-muted',
                  )}
                >
                  <LivePulseDot tone="accent" />
                  <span>Running command · waiting for output…</span>
                </div>
              }
            >
              <div class={cn('flex flex-col gap-1.5')}>
                <div class={cn('flex items-center gap-1.5')}>
                  <IconButton
                    label="Copy output"
                    icon="i-mdi-content-copy"
                    size="sm"
                    onClick={copyOutput}
                  />
                  <Show when={exec().truncated === true}>
                    <span class={cn('text-code text-muted')}>Truncated</span>
                  </Show>
                </div>
                <pre
                  class={cn(
                    'max-h-60 overflow-auto rounded-control border border-line bg-panel p-2 font-mono text-code leading-relaxed text-fg',
                  )}
                >
                  {output()}
                </pre>
              </div>
            </Show>
          </CollapsibleContent>
        </Show>
      </CollapsibleRoot>
    </div>
  );
}
