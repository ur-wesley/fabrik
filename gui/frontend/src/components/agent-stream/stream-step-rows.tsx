import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { Badge, type BadgeVariant } from '../ui/badge';
import { For, Show, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { CreatedEntitiesStrip } from '../entity-links';
import { extractCreatedEntitiesFromText } from '../../lib/entity-links';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { FastTip, TruncateTip, TruncateTooltip } from '../ui/action-tooltip';
import { RichMarkdown } from '../markdown';
import { extractMCPAppResourceRef } from '../markdown/mcp-app-protocol';
import { McpAppResourceBlock } from '../markdown/mcp-app-resource-block';
import { isRunningStatus, type StreamWorkStep } from './stream-coalescer';
import { InlineEditStepView } from './inline-edit-step';
import { InlineExecStepView } from './inline-exec-step';
import { InlineReadSearchStepView } from './inline-read-search-step';
import { extractToolStepPath } from './stream-step-path';
import { parseMCPToolIdentity, workStepDisplayLabel, workStepIconClass } from './work-summary';

export interface StepViewProps {
  readonly step: StreamWorkStep;
  readonly streaming?: boolean;
  readonly containInParentScroll?: boolean;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

export function stepStatusText(status: string | undefined, stepKind: string): string {
  if (stepKind === 'error') {
    return 'error';
  }
  const s = (status ?? '').trim().toLowerCase();
  if (s === 'done' || s === 'completed' || s === 'complete' || s === 'success') {
    return 'done';
  }
  if (s === 'cancelled' || s === 'canceled' || s === 'stopped' || s === 'interrupted') {
    return 'cancelled';
  }
  if (s === 'error' || s === 'failed' || s === 'failure') {
    return 'error';
  }
  return 'running';
}

export function stepBadgeVariant(statusText: string): BadgeVariant {
  if (statusText === 'error') {
    return 'danger';
  }
  if (statusText === 'cancelled') {
    return 'neutral';
  }
  if (statusText === 'done') {
    return 'success';
  }
  return 'info';
}

function stepIconClass(step: StreamWorkStep, status: string): string {
  if (step.stepKind === 'activity') {
    return 'i-mdi-information-outline text-muted';
  }
  if (status === 'error') {
    return 'i-mdi-alert-circle-outline text-danger';
  }
  if (status === 'cancelled') {
    return 'i-mdi-stop-circle-outline text-muted';
  }
  return workStepIconClass(step);
}

export function LivePulseDot(props: { readonly tone?: 'accent' | 'purple' }): JSX.Element {
  return (
    <span class="inline-flex size-3.5 shrink-0 items-center justify-center" aria-hidden="true">
      <span
        class={cn(
          'size-1.5 animate-pulse rounded-pill',
          props.tone === 'purple' ? 'bg-purple' : 'bg-accent',
        )}
      />
    </span>
  );
}

export function SplitStepLabel(props: {
  readonly text: string;
  readonly leadClass?: string;
  readonly detailClass?: string;
}): JSX.Element {
  const split = (): { readonly lead: string; readonly detail: string | null } => {
    const idx = props.text.indexOf(' · ');
    if (idx <= 0) {
      return { lead: props.text, detail: null };
    }
    return {
      lead: props.text.slice(0, idx),
      detail: props.text.slice(idx + 3),
    };
  };
  return (
    <Show
      when={split().detail !== null}
      fallback={<span class={props.leadClass}>{props.text}</span>}
    >
      <span class={props.leadClass}>{split().lead}</span>
      <span class={cn('opacity-50', props.detailClass)}> · </span>
      <span class={props.detailClass}>{split().detail}</span>
    </Show>
  );
}

export function stepHasExpandableBody(step: StreamWorkStep): boolean {
  if (step.edit !== undefined || step.exec !== undefined) {
    return true;
  }
  if (step.locations !== undefined && step.locations.length > 0) {
    return step.outputBody.trim() !== '' || step.body.trim() !== '';
  }
  if (step.stepKind === 'thinking') {
    return step.body.trim() !== '';
  }
  if (step.stepKind === 'activity') {
    const body = step.body.trim();
    const label = step.label.trim().toLowerCase();
    return body !== '' && body.toLowerCase() !== label;
  }
  return (step.outputBody !== '' ? step.outputBody : step.body).trim() !== '';
}

function UniformWorkStepView(props: StepViewProps): JSX.Element {
  const [state] = useAppContext();
  const status = (): string => stepStatusText(props.step.status, props.step.stepKind);
  const hasBody = (): boolean => stepHasExpandableBody(props.step);
  const displayLabel = (): string => workStepDisplayLabel(props.step);
  const stepPath = () => extractToolStepPath(props.step);
  const mcpId = () =>
    props.step.stepKind === 'tool' ? parseMCPToolIdentity(props.step.tool, props.step.label) : null;
  const canDragStep = (): boolean => stepPath() !== null && (state.currentRepo ?? '').trim() !== '';
  const stepDragAttrs = () => {
    const ref = stepPath();
    return ref === null ? {} : repoFileDragAttrs(state.currentRepo, ref.path, ref.isDir);
  };
  const defaultOpen = (): boolean =>
    props.step.stepKind === 'thinking' &&
    props.streaming === true &&
    isRunningStatus(props.step.status);
  return (
    <div class={cn('py-0.5')}>
      <CollapsibleRoot defaultOpen={defaultOpen()}>
        <FastTip label={hasBody() ? 'Expand details' : ''} triggerClass="block w-full min-w-0">
          <CollapsibleTrigger
            class={cn(
              'group flex w-full items-center gap-1.5 rounded-control px-1 py-0.5 text-left text-meta outline-none transition-colors focus-visible:ring-2 focus-visible:ring-accent',
              canDragStep() && 'select-none cursor-grab active:cursor-grabbing',
              !canDragStep() && (hasBody() ? 'cursor-pointer hover:bg-panel/60' : 'cursor-default'),
              canDragStep() && hasBody() && 'hover:bg-panel/60',
            )}
          >
            <Show
              when={status() === 'running'}
              fallback={
                <span
                  class={cn('size-3.5 shrink-0', stepIconClass(props.step, status()))}
                  aria-hidden="true"
                />
              }
            >
              <LivePulseDot tone={props.step.stepKind === 'thinking' ? 'purple' : 'accent'} />
            </Show>
            <span {...stepDragAttrs()} class={cn('min-w-0 flex-1 truncate')}>
              <TruncateTip title={displayLabel()} triggerClass="block truncate">
                <SplitStepLabel
                  text={displayLabel()}
                  leadClass="font-medium text-fg/85"
                  detailClass={cn('text-muted', props.step.stepKind === 'tool' && 'font-mono')}
                />
              </TruncateTip>
            </span>
            <Show when={mcpId()}>
              {(id) => (
                <Badge variant="info" class="shrink-0">
                  {id().server}
                </Badge>
              )}
            </Show>
            <Show when={props.step.duration !== undefined}>
              <span class={cn('shrink-0 text-code tabular-nums text-muted/80')}>
                {props.step.duration}
              </span>
            </Show>
            <Show when={hasBody()}>
              <span
                class={cn(
                  'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform group-hover:text-muted group-data-[expanded]:rotate-180',
                )}
                aria-hidden="true"
              />
            </Show>
          </CollapsibleTrigger>
        </FastTip>
        <Show when={hasBody()}>
          <CollapsibleContent class={cn('stream-collapsible-content pl-5 pt-1')}>
            <Show
              when={props.step.stepKind === 'thinking'}
              fallback={
                <pre
                  class={cn(
                    'min-w-0 max-w-full select-text whitespace-pre-wrap break-words rounded-control border border-line bg-panel p-2 text-code leading-relaxed text-fg',
                    props.containInParentScroll !== true && 'max-h-52 overflow-auto',
                  )}
                >
                  {props.step.outputBody !== '' ? props.step.outputBody : props.step.body}
                </pre>
              }
            >
              <div class={cn('stream-thought-prose select-text')}>
                <RichMarkdown
                  source={props.step.body}
                  streaming={props.streaming}
                  actionsDisabled={props.actionsDisabled}
                  chatActionsDisabled={props.chatActionsDisabled}
                  disabledMcpServers={props.disabledMcpServers}
                  onWidgetChatAction={props.onWidgetChatAction}
                />
              </div>
            </Show>
            <Show when={props.step.stepKind === 'tool'}>
              <Show when={extractMCPAppResourceRef(props.step)}>
                {(appRef) => (
                  <div class="mt-1.5">
                    <McpAppResourceBlock
                      server={appRef().server}
                      uri={appRef().uri}
                      repoPath={state.currentRepo}
                      initialToolInput={appRef().toolInput}
                      initialToolResult={appRef().toolResult}
                      actionsDisabled={props.actionsDisabled}
                      chatActionsDisabled={props.chatActionsDisabled}
                      disabledMcpServers={props.disabledMcpServers}
                      onChatAction={props.onWidgetChatAction}
                    />
                  </div>
                )}
              </Show>
              <CreatedEntitiesStrip
                entities={extractCreatedEntitiesFromText(
                  props.step.tool ?? props.step.label,
                  props.step.outputBody !== '' ? props.step.outputBody : props.step.body,
                )}
              />
            </Show>
          </CollapsibleContent>
        </Show>
      </CollapsibleRoot>
    </div>
  );
}

function SubagentChildren(props: StepViewProps): JSX.Element {
  return (
    <Show when={props.step.children.length > 0}>
      <div class={cn('mt-1.5 flex flex-col gap-1.5 border-l border-purple/30 pl-2.5')}>
        <For each={props.step.children}>
          {(child) => (
            <StepRow
              step={child}
              streaming={props.streaming}
              actionsDisabled={props.actionsDisabled}
              chatActionsDisabled={props.chatActionsDisabled}
              disabledMcpServers={props.disabledMcpServers}
              onWidgetChatAction={props.onWidgetChatAction}
            />
          )}
        </For>
      </div>
    </Show>
  );
}

function SubagentStepView(props: StepViewProps): JSX.Element {
  const status = (): string => stepStatusText(props.step.status, props.step.stepKind);
  const agentBadge = (): string => {
    const raw = (props.step.agent ?? '').trim();
    if (raw !== '') {
      return raw;
    }
    const tool = (props.step.tool ?? '').trim();
    return tool !== '' ? tool : 'subagent';
  };
  return (
    <div class={cn('rounded-card border border-purple/30 bg-purple-bg/30 px-2.5 py-2')}>
      <div class={cn('flex flex-wrap items-center gap-2')}>
        <span class={cn('i-mdi-robot-outline size-4 shrink-0 text-purple')} aria-hidden="true" />
        <Badge variant="purple" class="shrink-0">
          @{agentBadge()}
        </Badge>
        <span class={cn('min-w-0 flex-1 truncate text-body-strong text-fg')}>
          <TruncateTip title={props.step.label} triggerClass="block truncate">
            {props.step.label}
          </TruncateTip>
        </span>
        <Show when={props.step.children.length > 0}>
          <Badge variant="neutral" class="shrink-0">
            {props.step.children.length} {props.step.children.length === 1 ? 'op' : 'ops'}
          </Badge>
        </Show>
        <Show when={props.step.duration !== undefined}>
          <span class={cn('shrink-0 text-code tabular-nums text-muted')}>
            {props.step.duration}
          </span>
        </Show>
        <Badge variant={stepBadgeVariant(status())} class="shrink-0">
          <Show when={status() === 'running'}>
            <span class="size-1.5 animate-pulse rounded-pill bg-purple" aria-hidden="true" />
          </Show>
          <span>{status()}</span>
        </Badge>
      </div>
      <Show when={props.step.inputSummary !== ''}>
        <p class={cn('mt-1 line-clamp-2 text-code text-muted')}>
          <TruncateTip title={props.step.inputSummary} triggerClass="block">
            {props.step.inputSummary}
          </TruncateTip>
        </p>
      </Show>
      <SubagentStepDetails
        step={props.step}
        streaming={props.streaming}
        actionsDisabled={props.actionsDisabled}
        chatActionsDisabled={props.chatActionsDisabled}
        disabledMcpServers={props.disabledMcpServers}
        onWidgetChatAction={props.onWidgetChatAction}
      />
    </div>
  );
}

/** Children tree plus the collapsible subagent report. Shared by the inline
 *  SubagentStepView card and the roster card's expanded row. */
export function SubagentStepDetails(props: StepViewProps): JSX.Element {
  const status = (): string => stepStatusText(props.step.status, props.step.stepKind);
  const outputText = (): string =>
    props.step.outputBody.trim() !== '' ? props.step.outputBody : props.step.body;
  const hasOutput = (): boolean => outputText().trim() !== '';
  return (
    <>
      <SubagentChildren
        step={props.step}
        streaming={props.streaming}
        actionsDisabled={props.actionsDisabled}
        chatActionsDisabled={props.chatActionsDisabled}
        disabledMcpServers={props.disabledMcpServers}
        onWidgetChatAction={props.onWidgetChatAction}
      />
      <Show when={hasOutput()}>
        <CollapsibleRoot defaultOpen={status() === 'running'}>
          <FastTip label="Expand details" triggerClass="block w-full min-w-0">
            <CollapsibleTrigger
              class={cn(
                'group mt-1.5 flex w-full cursor-pointer items-center gap-1.5 rounded-control text-left text-code text-muted outline-none focus-visible:ring-2 focus-visible:ring-accent',
              )}
            >
              <span class={cn('shrink-0 font-medium text-fg')}>Subagent report</span>
              <Show when={props.step.preview !== ''}>
                <span class={cn('min-w-0 flex-1 truncate text-muted')}>
                  <TruncateTip title={props.step.preview} triggerClass="block truncate">
                    · {props.step.preview}
                  </TruncateTip>
                </span>
              </Show>
              <Show when={props.step.preview === ''}>
                <span class={cn('flex-1')} />
              </Show>
              <span
                class={cn(
                  'i-mdi-chevron-down size-3.5 shrink-0 transition-transform group-data-[expanded]:rotate-180',
                )}
                aria-hidden="true"
              />
            </CollapsibleTrigger>
          </FastTip>
          <CollapsibleContent class={cn('stream-collapsible-content pt-1.5 select-text')}>
            <div class={cn('rounded-control border border-line bg-card/80 px-2.5 py-2')}>
              <RichMarkdown
                source={outputText()}
                streaming={props.streaming}
                actionsDisabled={props.actionsDisabled}
                chatActionsDisabled={props.chatActionsDisabled}
                disabledMcpServers={props.disabledMcpServers}
                onWidgetChatAction={props.onWidgetChatAction}
              />
            </div>
          </CollapsibleContent>
        </CollapsibleRoot>
      </Show>
    </>
  );
}

function ErrorStepView(props: StepViewProps): JSX.Element {
  const hasBody = (): boolean => props.step.body.trim() !== '';
  const agentName = (): string => (props.step.agent ?? '').trim();
  return (
    <div class={cn('rounded-card border border-danger/30 bg-danger-bg/40 px-2.5 py-1.5')}>
      <CollapsibleRoot defaultOpen={true}>
        <FastTip label="Expand details" triggerClass="block w-full min-w-0">
          <CollapsibleTrigger
            class={cn('group flex w-full cursor-pointer items-center gap-2 text-left outline-none')}
          >
            <span
              class={cn('i-mdi-alert-circle-outline size-4 shrink-0 text-danger')}
              aria-hidden="true"
            />
            <Show when={agentName() !== ''}>
              <Badge variant="purple" class="shrink-0">
                @{agentName()}
              </Badge>
            </Show>
            <TruncateTooltip
              title={props.step.label}
              triggerClass="min-w-0 flex-1 truncate text-body-strong text-danger"
            >
              {props.step.label}
            </TruncateTooltip>
            <Show when={props.step.duration !== undefined}>
              <span class={cn('shrink-0 text-code tabular-nums text-muted')}>
                {props.step.duration}
              </span>
            </Show>
            <Badge variant="danger" class="shrink-0">
              error
            </Badge>
            <Show when={hasBody()}>
              <span
                class={cn(
                  'i-mdi-chevron-down size-3.5 shrink-0 text-danger transition-transform group-data-[expanded]:rotate-180',
                )}
                aria-hidden="true"
              />
            </Show>
          </CollapsibleTrigger>
        </FastTip>
        <Show when={hasBody()}>
          <CollapsibleContent class={cn('stream-collapsible-content pt-1.5')}>
            <pre
              class={cn(
                'max-h-48 min-w-0 max-w-full select-text overflow-auto whitespace-pre-wrap break-words rounded-control border border-line bg-panel p-2 text-code leading-relaxed text-danger',
              )}
            >
              {props.step.body}
            </pre>
          </CollapsibleContent>
        </Show>
      </CollapsibleRoot>
    </div>
  );
}

export function StepRow(props: StepViewProps): JSX.Element {
  return (
    <div class={cn('min-w-0')}>
      <Show when={props.step.stepKind === 'subagent'}>
        <SubagentStepView
          step={props.step}
          streaming={props.streaming}
          actionsDisabled={props.actionsDisabled}
          chatActionsDisabled={props.chatActionsDisabled}
          disabledMcpServers={props.disabledMcpServers}
          onWidgetChatAction={props.onWidgetChatAction}
        />
      </Show>
      <Show when={props.step.stepKind !== 'subagent' && props.step.stepKind !== 'error'}>
        <Show
          when={props.step.edit !== undefined}
          fallback={
            <Show
              when={props.step.exec !== undefined}
              fallback={
                <Show
                  when={props.step.locations !== undefined && props.step.locations.length > 0}
                  fallback={
                    <UniformWorkStepView
                      step={props.step}
                      streaming={props.streaming}
                      containInParentScroll={props.containInParentScroll}
                      actionsDisabled={props.actionsDisabled}
                      chatActionsDisabled={props.chatActionsDisabled}
                      disabledMcpServers={props.disabledMcpServers}
                      onWidgetChatAction={props.onWidgetChatAction}
                    />
                  }
                >
                  <InlineReadSearchStepView
                    step={props.step}
                    streaming={props.streaming}
                    containInParentScroll={props.containInParentScroll}
                  />
                </Show>
              }
            >
              <InlineExecStepView step={props.step} streaming={props.streaming} />
            </Show>
          }
        >
          <InlineEditStepView step={props.step} streaming={props.streaming} />
        </Show>
      </Show>
      <Show when={props.step.stepKind === 'error'}>
        <ErrorStepView step={props.step} streaming={props.streaming} />
      </Show>
    </div>
  );
}
