import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { Badge } from '../ui/badge';
import { IconButton } from '../ui/icon-button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import type { StreamWorkStep } from './stream-coalescer';
import { isRunningStatus } from './stream-coalescer';
import { copyTextBody } from './stream-console-helpers';
import { LivePulseDot } from './stream-step-rows';

export interface InlineExecProps {
  readonly step: StreamWorkStep;
  readonly streaming?: boolean;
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
      <CollapsibleRoot defaultOpen={isRunning()}>
        <FastTip label="Expand output" triggerClass="block w-full min-w-0">
          <CollapsibleTrigger
            class={cn(
              'group flex w-full items-center gap-1.5 rounded-control px-1 py-0.5 text-left text-meta outline-none transition-colors hover:bg-panel/60 focus-visible:ring-2 focus-visible:ring-accent',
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
            <Show when={exitCode() !== null}>
              <Badge variant={exitVariant()} class="shrink-0">
                exit {exitCode() ?? 0}
              </Badge>
            </Show>
            <Show when={local.step.duration !== undefined}>
              <span class={cn('shrink-0 tabular-nums text-code text-muted/80')}>
                {local.step.duration}
              </span>
            </Show>
            <IconButton
              label="Copy command"
              icon="i-mdi-content-copy"
              size="sm"
              onClick={copyCommand}
            />
            <span
              class={cn(
                'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform group-data-[expanded]:rotate-180',
              )}
              aria-hidden="true"
            />
          </CollapsibleTrigger>
        </FastTip>
        <Show when={output() !== ''}>
          <CollapsibleContent class={cn('stream-collapsible-content pl-5 pt-1')}>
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
          </CollapsibleContent>
        </Show>
      </CollapsibleRoot>
    </div>
  );
}
