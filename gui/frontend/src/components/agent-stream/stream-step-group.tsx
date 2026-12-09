import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { For, Show, createEffect, createSignal, onCleanup, type JSX } from 'solid-js';
import { CreatedEntitiesStrip } from '../entity-links';
import { extractCreatedEntitiesFromText } from '../../lib/entity-links';
import { cn, trackSignals } from '../../lib/utils';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { RichMarkdown } from '../markdown';
import { extractMCPAppResourceRef } from '../markdown/mcp-app-protocol';
import { McpAppResourceBlock } from '../markdown/mcp-app-resource-block';
import { useAppContext } from '../../context/app-context';
import { createSmoothScrollController } from './smooth-auto-scroll';
import type { StreamStepGroup, StreamWorkStep } from './stream-coalescer';
import {
  isBarePlaceholderStep,
  isLoneStepTitledLikeHeader,
} from './stream-coalescer/group-summary';
import { InlineEditStepView } from './inline-edit-step';
import { InlineExecStepView } from './inline-exec-step';
import { InlineReadSearchStepView } from './inline-read-search-step';
import {
  LivePulseDot,
  SplitStepLabel,
  StepRow,
  stepBadgeVariant,
  stepHasExpandableBody,
} from './stream-step-rows';
import { SubagentRosterCard } from './subagent-roster-card';
import { Badge } from '../ui/badge';
import { AgentGlyph, agentGlyphName } from '../ui/agent-glyph';
import { partitionSubagentSteps, subagentProviderIcon, type StepListItem } from './subagent-roster';
import { summaryKindIconClass, toolGroupSummaryKind, workStepIconClass } from './work-summary';

export interface StreamStepGroupViewProps {
  readonly group: StreamStepGroup;
  /** ACP provider running subagents; its brand glyph replaces the generic robot icon. */
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly inline?: boolean;
  readonly forceOpen?: boolean;
  readonly containInParentScroll?: boolean;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function groupStatusText(running: boolean, hasError: boolean): string {
  if (running) {
    return 'running';
  }
  if (hasError) {
    return 'failed';
  }
  return 'done';
}

function groupStatusIcon(hasError: boolean, singleThought: boolean): string {
  if (hasError) {
    return 'i-mdi-alert-circle-outline text-danger';
  }
  if (singleThought) {
    return 'i-mdi-brain text-purple';
  }
  return 'i-mdi-check-circle-outline text-success';
}

function groupBadgeStatus(group: StreamStepGroup): string {
  if (group.running) {
    return 'running';
  }
  if (group.hasError) {
    return 'error';
  }
  return 'done';
}

function firstStepBody(group: StreamStepGroup): string {
  const first = group.steps[0];
  if (first === undefined) {
    return '';
  }
  return first.body;
}

function flatGroupHeaderClass(isInline: boolean, running: boolean): string {
  if (!isInline) {
    return 'rounded-card px-2.5 py-1.5';
  }
  if (running) {
    return 'rounded-control bg-panel/50 px-1.5 py-1 text-fg';
  }
  return 'rounded-control px-1.5 py-1 text-muted';
}

function triggerGroupHeaderClass(isInline: boolean, running: boolean): string {
  if (!isInline) {
    return 'rounded-card px-2.5 py-1.5';
  }
  if (running) {
    return 'rounded-control bg-panel/50 px-1.5 py-1 text-fg transition-colors hover:bg-panel/70';
  }
  return 'rounded-control px-1.5 py-1 text-muted transition-colors hover:bg-panel/60 hover:text-fg';
}

function groupLeadTextClass(isInline: boolean, running: boolean, interactive: boolean): string {
  if (running || !isInline) {
    return 'font-medium text-fg';
  }
  return interactive ? 'font-medium text-muted group-hover:text-fg' : 'font-medium text-muted';
}

function groupContentScrollClass(isInline: boolean, containInParentScroll: boolean): string {
  if (!isInline) {
    return 'max-h-96 overflow-y-auto overscroll-y-contain px-2.5 pb-2';
  }
  if (containInParentScroll) {
    return 'pb-1 pt-0.5';
  }
  return 'max-h-80 overflow-y-auto overscroll-y-contain pb-1 pt-0.5 [-ms-overflow-style:none] [scrollbar-width:thin]';
}

export function StreamStepGroupView(props: StreamStepGroupViewProps): JSX.Element {
  const [appState] = useAppContext();
  const [manual, setManual] = createSignal<boolean | null>(null);

  const renderStepListItem = (item: StepListItem): JSX.Element => {
    if (item.kind === 'roster') {
      return (
        <SubagentRosterCard
          steps={item.steps}
          provider={props.provider}
          streaming={props.streaming}
          actionsDisabled={props.actionsDisabled}
          chatActionsDisabled={props.chatActionsDisabled}
          disabledMcpServers={props.disabledMcpServers}
          onWidgetChatAction={props.onWidgetChatAction}
        />
      );
    }
    return (
      <StepRow
        step={item.step}
        streaming={props.streaming}
        containInParentScroll={props.containInParentScroll}
        actionsDisabled={props.actionsDisabled}
        chatActionsDisabled={props.chatActionsDisabled}
        disabledMcpServers={props.disabledMcpServers}
        onWidgetChatAction={props.onWidgetChatAction}
      />
    );
  };

  const singleStep = (): StreamWorkStep | undefined =>
    props.group.steps.length === 1 ? props.group.steps[0] : undefined;

  const isSingleThought = (): boolean => {
    const only = singleStep();
    return only !== undefined && only.stepKind === 'thinking' && only.children.length === 0;
  };

  const isSingleTool = (): boolean => {
    const only = singleStep();
    return only !== undefined && only.stepKind === 'tool' && only.children.length === 0;
  };

  const singleToolStep = (): StreamWorkStep | undefined =>
    isSingleTool() ? singleStep() : undefined;

  const singleToolHasBody = (): boolean => {
    const only = singleToolStep();
    return only !== undefined && stepHasExpandableBody(only);
  };

  // A group made only of bare placeholder steps (e.g. the synthetic
  // "Starting agent" activity) already shows its label in the header, so
  // rendering the steps again would duplicate the row.
  const allStepsAreBarePlaceholders = (): boolean => {
    const steps = props.group.steps;
    return (
      steps.length > 0 &&
      steps.every((step) => step.children.length === 0 && isBarePlaceholderStep(step))
    );
  };

  const rendersFlatHeader = (): boolean =>
    (isSingleTool() && !singleToolHasBody()) ||
    allStepsAreBarePlaceholders() ||
    isLoneStepTitledLikeHeader(singleStep(), headerTitle());

  // Running groups stay collapsed; only a failed group opens by itself.
  const autoOpen = (): boolean => props.group.hasError;

  const isOpen = (): boolean => {
    if (props.forceOpen === true) {
      return true;
    }
    const current = manual();
    return current ?? autoOpen();
  };

  const statusLabel = (): string => groupStatusText(props.group.running, props.group.hasError);
  const statusIcon = (): string => {
    if (props.group.hasError) {
      return groupStatusIcon(true, isSingleThought());
    }
    if (isSingleThought()) {
      return groupStatusIcon(false, true);
    }
    const only = singleStep();
    if (only !== undefined && only.children.length === 0) {
      return workStepIconClass(only);
    }
    if (props.group.steps.length > 1) {
      return summaryKindIconClass(toolGroupSummaryKind(props.group.steps));
    }
    return groupStatusIcon(false, false);
  };
  const hasTokens = (): boolean => props.group.tokenSummary.trim() !== '';
  const isAgentActive = (name: string): boolean =>
    props.group.activeSubagents.some((active) => active.toLowerCase() === name.toLowerCase());
  const isInline = (): boolean => props.inline === true;
  const headerTitle = (): string =>
    props.group.running ? props.group.activeTitle : props.group.summaryHeadline;
  const liveTone = (): 'accent' | 'purple' =>
    isSingleThought() || props.group.phase === 'thinking' || props.group.phase === 'subagent'
      ? 'purple'
      : 'accent';

  let innerScrollRef: HTMLDivElement | undefined;
  let innerContentRef: HTMLDivElement | undefined;
  const innerScrollController = createSmoothScrollController({
    getElement: () => innerScrollRef,
    nearBottomPx: 32,
  });

  createEffect(() => {
    const host = innerContentRef;
    if (
      host === undefined ||
      props.containInParentScroll === true ||
      typeof ResizeObserver === 'undefined'
    ) {
      return;
    }
    const ro = new ResizeObserver(() => {
      if (props.group.running && isOpen() && innerScrollController.shouldStickToBottom()) {
        innerScrollController.smoothFollowToBottom();
      }
    });
    ro.observe(host);
    onCleanup(() => {
      ro.disconnect();
    });
  });

  createEffect(() => {
    trackSignals(props.group.steps, props.group.activePreview);
    if (
      props.containInParentScroll !== true &&
      props.group.running &&
      isOpen() &&
      innerScrollController.shouldStickToBottom()
    ) {
      innerScrollController.smoothFollowToBottom();
    }
  });

  onCleanup(() => {
    innerScrollController.dispose();
  });

  return (
    <div class={cn(isInline() ? 'min-w-0' : 'rounded-card border border-card-line bg-card/50')}>
      <Show
        when={!rendersFlatHeader()}
        fallback={
          <div
            class={cn(
              'flex w-full flex-wrap items-center gap-1.5 text-left text-meta',
              flatGroupHeaderClass(isInline(), props.group.running),
            )}
          >
            <Show
              when={props.group.running}
              fallback={<span class={cn('size-3.5 shrink-0', statusIcon())} aria-hidden="true" />}
            >
              <LivePulseDot tone={liveTone()} />
            </Show>
            <TruncateTooltip title={headerTitle()} triggerClass={cn('min-w-0 flex-1 truncate')}>
              <SplitStepLabel
                text={headerTitle()}
                leadClass={groupLeadTextClass(isInline(), props.group.running, false)}
                detailClass={cn('font-mono', props.group.running ? 'text-muted' : 'text-muted/80')}
              />
            </TruncateTooltip>
            <Show when={singleToolStep()?.duration !== undefined}>
              <span class={cn('shrink-0 text-code tabular-nums text-muted/80')}>
                {singleToolStep()?.duration}
              </span>
            </Show>
            <Show when={props.group.hasError}>
              <Badge variant={stepBadgeVariant(groupBadgeStatus(props.group))} class="shrink-0">
                {statusLabel()}
              </Badge>
            </Show>
          </div>
        }
      >
        <CollapsibleRoot
          open={isOpen()}
          onOpenChange={(next: boolean) => {
            setManual(next);
          }}
        >
          <FastTip label="Expand details" triggerClass="block w-full min-w-0">
            <CollapsibleTrigger
              class={cn(
                'group flex w-full cursor-pointer flex-wrap items-center gap-1.5 text-left text-meta outline-none focus-visible:ring-2 focus-visible:ring-accent',
                triggerGroupHeaderClass(isInline(), props.group.running),
              )}
            >
              <Show
                when={props.group.running}
                fallback={<span class={cn('size-3.5 shrink-0', statusIcon())} aria-hidden="true" />}
              >
                <LivePulseDot tone={liveTone()} />
              </Show>
              <TruncateTooltip title={headerTitle()} triggerClass={cn('min-w-0 flex-1 truncate')}>
                <SplitStepLabel
                  text={headerTitle()}
                  leadClass={groupLeadTextClass(isInline(), props.group.running, true)}
                  detailClass={cn(
                    isSingleTool() && 'font-mono',
                    props.group.running ? 'text-muted' : 'text-muted/80 group-hover:text-muted',
                  )}
                />
              </TruncateTooltip>
              <For each={props.group.subagents}>
                {(name) => (
                  <Badge variant="purple" class="shrink-0">
                    <Show
                      when={isAgentActive(name)}
                      fallback={
                        <Show
                          when={agentGlyphName(name)}
                          fallback={
                            <span
                              class={cn(subagentProviderIcon(props.provider), 'size-3 shrink-0')}
                              aria-hidden="true"
                            />
                          }
                        >
                          {(glyph) => <AgentGlyph name={glyph()} class="size-3 text-current" />}
                        </Show>
                      }
                    >
                      <span
                        class="size-1.5 shrink-0 animate-pulse rounded-pill bg-purple"
                        aria-hidden="true"
                      />
                    </Show>
                    <span>@{name}</span>
                  </Badge>
                )}
              </For>
              <Show when={hasTokens()}>
                <TruncateTooltip
                  title={props.group.tokenSummary}
                  triggerClass="hidden max-w-44 shrink-0 truncate text-code tabular-nums text-muted sm:inline-block"
                >
                  {props.group.tokenSummary}
                </TruncateTooltip>
              </Show>
              <Show when={singleToolStep()?.duration !== undefined}>
                <span class={cn('shrink-0 text-code tabular-nums text-muted/80')}>
                  {singleToolStep()?.duration}
                </span>
              </Show>
              <Show when={props.group.hasError}>
                <Badge variant={stepBadgeVariant(groupBadgeStatus(props.group))} class="shrink-0">
                  {statusLabel()}
                </Badge>
              </Show>
              <span
                class={cn(
                  'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform group-hover:text-muted group-data-[expanded]:rotate-180',
                )}
                aria-hidden="true"
              />
            </CollapsibleTrigger>
          </FastTip>
          <CollapsibleContent class="stream-collapsible-content">
            <div
              ref={(el) => {
                innerScrollRef = el;
              }}
              onScroll={() => {
                innerScrollController.handleScroll();
              }}
              onWheel={(event) => {
                innerScrollController.handleWheel(event);
              }}
              onPointerDown={(event) => {
                innerScrollController.handlePointerDown(event);
              }}
              onTouchStart={() => {
                innerScrollController.handleTouchStart();
              }}
              onKeyDown={(event) => {
                innerScrollController.handleKeyDown(event);
              }}
              class={groupContentScrollClass(isInline(), props.containInParentScroll === true)}
            >
              <div
                ref={(el) => {
                  innerContentRef = el;
                }}
                class="min-w-0 select-text"
              >
                <Show
                  when={!isSingleThought()}
                  fallback={
                    <div
                      class={cn(
                        'stream-thought-prose ml-3.5 border-l-2 border-purple/30 py-0.5 pl-3',
                      )}
                    >
                      <RichMarkdown
                        source={firstStepBody(props.group)}
                        streaming={props.streaming}
                        actionsDisabled={props.actionsDisabled}
                        chatActionsDisabled={props.chatActionsDisabled}
                        disabledMcpServers={props.disabledMcpServers}
                        onWidgetChatAction={props.onWidgetChatAction}
                      />
                    </div>
                  }
                >
                  <Show
                    when={singleToolStep()}
                    fallback={
                      <div
                        class={cn(
                          'ml-3.5 flex flex-col gap-0.5 border-l border-line/70 py-0.5 pl-3',
                        )}
                      >
                        <For each={partitionSubagentSteps(props.group.steps)}>
                          {(item) => renderStepListItem(item)}
                        </For>
                      </div>
                    }
                  >
                    {(only) => (
                      <div class={cn('ml-3.5 border-l border-line/70 py-1 pl-3')}>
                        <Show
                          when={only().edit !== undefined}
                          fallback={
                            <Show
                              when={only().exec !== undefined}
                              fallback={
                                <Show
                                  when={
                                    only().locations !== undefined &&
                                    (only().locations ?? []).length > 0
                                  }
                                  fallback={
                                    <pre
                                      class={cn(
                                        'min-w-0 max-w-full select-text whitespace-pre-wrap break-words rounded-control border border-line bg-panel p-2 text-code leading-relaxed text-fg',
                                        props.containInParentScroll !== true &&
                                          'max-h-52 overflow-auto',
                                      )}
                                    >
                                      {only().outputBody !== '' ? only().outputBody : only().body}
                                    </pre>
                                  }
                                >
                                  <InlineReadSearchStepView
                                    step={only()}
                                    streaming={props.streaming}
                                    containInParentScroll={props.containInParentScroll}
                                  />
                                </Show>
                              }
                            >
                              <InlineExecStepView step={only()} streaming={props.streaming} />
                            </Show>
                          }
                        >
                          <InlineEditStepView step={only()} streaming={props.streaming} />
                        </Show>
                        <Show when={extractMCPAppResourceRef(only())}>
                          {(appRef) => (
                            <div class="mt-1.5">
                              <McpAppResourceBlock
                                server={appRef().server}
                                uri={appRef().uri}
                                repoPath={appState.currentRepo}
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
                            only().tool ?? only().label,
                            only().outputBody !== '' ? only().outputBody : only().body,
                          )}
                        />
                      </div>
                    )}
                  </Show>
                </Show>
              </div>
            </div>
          </CollapsibleContent>
        </CollapsibleRoot>
      </Show>
    </div>
  );
}
