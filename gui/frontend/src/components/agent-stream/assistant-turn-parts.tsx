import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { createEffect, createSignal, For, onCleanup, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { cn } from '../../lib/utils';
import { RichMarkdown } from '../markdown';
import { CanvasPatchProposalCard } from './canvas-patch-proposal-card';
import { isStepGroup, type AssistantTurn, type StreamDisplayItem } from './stream-coalescer';
import { copyTextBody, isStreamWorkPart } from './stream-console-helpers';
import { StreamStepGroupView } from './stream-step-group';
import { extractSuggestedActionsFromMarkdown } from './suggested-actions';
import { TurnArtifactsCard } from './turn-artifacts-card';
import { TurnChangesCard } from './turn-changes-card';
import type { TurnActions } from './turn-actions';
import { formatElapsedBetween, summarizeTurnWorkParts } from './work-summary';

export function CopyMessageButton(props: {
  readonly body: string;
  /** `overlay` floats top-right and reveals on group hover; `inline` stays visible in flow (e.g. the meta row). */
  readonly variant?: 'overlay' | 'inline';
}): JSX.Element {
  const [copied, setCopied] = createSignal(false);
  let timer: number | undefined;

  onCleanup(() => {
    if (timer !== undefined) {
      window.clearTimeout(timer);
    }
  });

  const handleCopy = (): void => {
    void copyTextBody(props.body).then(() => {
      setCopied(true);
      if (timer !== undefined) {
        window.clearTimeout(timer);
      }
      timer = window.setTimeout(() => {
        setCopied(false);
        timer = undefined;
      }, 1500);
    });
  };

  return (
    <IconButton
      label={copied() ? 'Copied' : 'Copy message'}
      aria-label="Copy message"
      onClick={() => {
        handleCopy();
      }}
      class={cn(
        'inline-flex size-6 cursor-pointer items-center justify-center rounded-control border border-transparent bg-transparent font-medium text-muted outline-hidden transition-fast hover:text-fg focus-visible:ring-2 focus-visible:ring-accent',
        props.variant === 'inline'
          ? 'opacity-100'
          : 'absolute right-2 top-2 opacity-0 focus-visible:opacity-100 group-hover:opacity-100',
      )}
    >
      <span
        class={cn(copied() ? 'i-mdi-check size-3.5 text-success' : 'i-mdi-content-copy size-3.5')}
        aria-hidden="true"
      />
    </IconButton>
  );
}

export function CopyTurnFooterButton(props: { readonly body: string }): JSX.Element {
  const [copied, setCopied] = createSignal(false);
  let timer: number | undefined;

  onCleanup(() => {
    if (timer !== undefined) {
      window.clearTimeout(timer);
    }
  });

  const handleCopy = (): void => {
    void copyTextBody(props.body).then((ok) => {
      if (!ok) {
        toast.error('Copy failed');
        return;
      }
      toast.success('Copied');
      setCopied(true);
      if (timer !== undefined) {
        window.clearTimeout(timer);
      }
      timer = window.setTimeout(() => {
        setCopied(false);
        timer = undefined;
      }, 1500);
    });
  };

  return (
    <FastTip label={copied() ? 'Copied' : 'Copy response'}>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Copy response"
        onClick={() => {
          handleCopy();
        }}
        class="mt-2 h-auto gap-1.5 px-1.5 py-1 text-meta"
      >
        <span
          class={cn(copied() ? 'i-mdi-check size-3.5 text-success' : 'i-mdi-content-copy size-3.5')}
          aria-hidden="true"
        />
        <span class={cn(copied() && 'text-success')}>{copied() ? 'Copied' : 'Copy'}</span>
      </Button>
    </FastTip>
  );
}

/** Edit / rewind / fork under a user bubble, next to its copy button. */
export function UserTurnActions(props: {
  readonly turnActions?: TurnActions;
  readonly messageId: string;
  readonly body: string;
  readonly disabled?: boolean;
}): JSX.Element {
  return (
    <Show when={props.turnActions !== undefined && props.messageId !== ''}>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Edit message"
        disabled={props.disabled === true}
        onClick={() => props.turnActions?.onEdit(props.messageId, props.body)}
        class="h-auto gap-1 px-1.5 py-0.5 text-code"
      >
        <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
        <span>Edit</span>
      </Button>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Rewind to here"
        disabled={props.disabled === true}
        onClick={() => props.turnActions?.onRewind(props.messageId, props.body)}
        class="h-auto gap-1 px-1.5 py-0.5 text-code"
      >
        <span class="i-mdi-history size-3.5" aria-hidden="true" />
        <span>Rewind</span>
      </Button>
      <Button
        variant="ghost"
        size="sm"
        aria-label="Fork from here"
        disabled={props.disabled === true}
        onClick={() => props.turnActions?.onFork(props.messageId)}
        class="h-auto gap-1 px-1.5 py-0.5 text-code"
      >
        <span class="i-mdi-source-branch size-3.5" aria-hidden="true" />
        <span>Fork</span>
      </Button>
    </Show>
  );
}

/** Retry / fork for a finished turn, next to its copy button. */
export function TurnFooterActions(props: {
  readonly onRetry?: () => void;
  readonly onFork?: () => void;
  readonly disabled?: boolean;
}): JSX.Element {
  return (
    <>
      <Show when={props.onRetry !== undefined}>
        <FastTip label="Ask this turn again">
          <Button
            variant="ghost"
            size="sm"
            aria-label="Retry turn"
            disabled={props.disabled === true}
            onClick={() => props.onRetry?.()}
            class="h-auto gap-1.5 px-1.5 py-1 text-meta"
          >
            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            <span>Retry</span>
          </Button>
        </FastTip>
      </Show>
      <Show when={props.onFork !== undefined}>
        <FastTip label="Branch a new thread from here">
          <Button
            variant="ghost"
            size="sm"
            aria-label="Fork from here"
            disabled={props.disabled === true}
            onClick={() => props.onFork?.()}
            class="h-auto gap-1.5 px-1.5 py-1 text-meta"
          >
            <span class="i-mdi-source-branch size-3.5" aria-hidden="true" />
            <span>Fork</span>
          </Button>
        </FastTip>
      </Show>
    </>
  );
}

interface AssistantTurnPartRowsProps {
  readonly parts: readonly StreamDisplayItem[];
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly forceOpenGroups?: boolean;
  readonly containInParentScroll?: boolean;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function AssistantTurnPartRows(props: AssistantTurnPartRowsProps): JSX.Element {
  return (
    <div
      class={cn(
        'flex min-w-0 flex-col',
        props.containInParentScroll === true ? 'gap-1.5' : 'gap-2.5',
      )}
    >
      <For each={props.parts}>
        {(part) => (
          <>
            <Show when={isStepGroup(part) ? part : undefined}>
              {(group) => (
                <StreamStepGroupView
                  group={group()}
                  provider={props.provider}
                  streaming={props.streaming}
                  inline={true}
                  forceOpen={props.forceOpenGroups === true}
                  containInParentScroll={props.containInParentScroll === true}
                  actionsDisabled={props.actionsDisabled}
                  chatActionsDisabled={props.chatActionsDisabled}
                  disabledMcpServers={props.disabledMcpServers}
                  onWidgetChatAction={props.onWidgetChatAction}
                />
              )}
            </Show>
            <Show when={!isStepGroup(part) && part.kind === 'text'}>
              <RichMarkdown
                source={
                  isStepGroup(part)
                    ? ''
                    : extractSuggestedActionsFromMarkdown(part.body).cleanedMarkdown
                }
                streaming={props.streaming}
                outlineScopeId={isStepGroup(part) ? undefined : part.id}
                actionsDisabled={props.actionsDisabled}
                chatActionsDisabled={props.chatActionsDisabled}
                disabledMcpServers={props.disabledMcpServers}
                onWidgetChatAction={props.onWidgetChatAction}
              />
            </Show>
            <Show
              when={!isStepGroup(part) && part.kind === 'patch' && (part.rawPatchJSON ?? '') !== ''}
            >
              <CanvasPatchProposalCard
                eventId={part.id}
                patchOp={isStepGroup(part) ? undefined : part.patchOp}
                label={isStepGroup(part) ? undefined : part.label}
                body={isStepGroup(part) ? '' : part.body}
                rawPatchJSON={isStepGroup(part) ? '' : (part.rawPatchJSON ?? '')}
                applied={props.appliedPatchIds?.has(part.id) === true}
                disabled={props.actionsDisabled}
                onApply={props.onApplyPatch}
                onRefine={props.onRefinePatch}
              />
            </Show>
            <Show when={!isStepGroup(part) && (part.kind === 'error' || part.kind === 'activity')}>
              <div class="flex items-start gap-2 px-1.5 py-1 text-meta">
                <span
                  class={cn(
                    'mt-0.5 size-3.5 shrink-0',
                    part.kind === 'error'
                      ? 'i-mdi-alert-circle-outline text-danger'
                      : 'i-mdi-information-outline text-muted',
                  )}
                  aria-hidden="true"
                />
                <span
                  class={cn(
                    'whitespace-pre-wrap',
                    part.kind === 'error' ? 'text-danger' : 'text-muted',
                  )}
                >
                  {isStepGroup(part) ? '' : part.body || part.label || ''}
                </span>
              </div>
            </Show>
            <Show when={!isStepGroup(part) && part.kind === 'compaction'}>
              <div class={cn('flex items-center gap-2 py-1 text-muted')} role="separator">
                <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
                <span class={cn('i-mdi-compress size-3.5 shrink-0')} aria-hidden="true" />
                <span class={cn('shrink-0 text-meta')}>
                  {isStepGroup(part) ? '' : part.label || 'Context compacted'}
                </span>
                <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
              </div>
            </Show>
          </>
        )}
      </For>
    </div>
  );
}

export function AssistantTurnLiveDuration(props: { readonly startedAt?: string }): JSX.Element {
  const [nowIso, setNowIso] = createSignal(new Date().toISOString());
  createEffect(() => {
    if (props.startedAt === undefined) {
      return;
    }
    const timer = window.setInterval(() => {
      setNowIso(new Date().toISOString());
    }, 1000);
    onCleanup(() => {
      window.clearInterval(timer);
    });
  });
  const label = (): string => {
    const span = formatElapsedBetween(props.startedAt, nowIso());
    return span === null ? 'Working' : `Working · ${span}`;
  };
  return <span class="tabular-nums">{label()}</span>;
}

/** The turn a changes card belongs to: a finished turn whose session is on screen. */
interface TurnCardTarget {
  readonly sessionId: string;
  readonly userMessageId: string;
}

export interface AssistantTurnPartsProps {
  readonly turn: AssistantTurn;
  readonly sessionId?: string;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onReviewTurn?: (userMessageId: string) => void;
}

export function AssistantTurnParts(props: AssistantTurnPartsProps): JSX.Element {
  const useWorkFold = (): boolean =>
    !props.turn.isLive && props.turn.parts.some((part) => isStepGroup(part));
  const workParts = (): readonly StreamDisplayItem[] =>
    props.turn.parts.filter((part) => isStreamWorkPart(part));
  const replyParts = (): readonly StreamDisplayItem[] =>
    props.turn.parts.filter((part) => !isStreamWorkPart(part));
  const [workOpen, setWorkOpen] = createSignal(false);
  let seenLive = false;
  let userToggled = false;
  let autoCloseRaf = 0;

  createEffect(() => {
    if (props.turn.isLive) {
      seenLive = true;
      userToggled = false;
      if (autoCloseRaf !== 0) {
        window.cancelAnimationFrame(autoCloseRaf);
        autoCloseRaf = 0;
      }
      return;
    }
    if (seenLive && !userToggled && useWorkFold()) {
      seenLive = false;
      // Mount open for 1 frame so Kobalte measures height and animates shut smoothly.
      setWorkOpen(true);
      autoCloseRaf = window.requestAnimationFrame(() => {
        autoCloseRaf = 0;
        if (!userToggled) {
          setWorkOpen(false);
        }
      });
    }
  });

  onCleanup(() => {
    if (autoCloseRaf !== 0) {
      window.cancelAnimationFrame(autoCloseRaf);
      autoCloseRaf = 0;
    }
  });

  const workFoldLabel = (): string =>
    summarizeTurnWorkParts(props.turn.parts, props.turn.startedAt, props.turn.endedAt);
  const rowProps = (): Omit<AssistantTurnPartRowsProps, 'parts' | 'forceOpenGroups'> => ({
    provider: props.provider,
    streaming: props.streaming,
    appliedPatchIds: props.appliedPatchIds,
    actionsDisabled: props.actionsDisabled,
    chatActionsDisabled: props.chatActionsDisabled,
    disabledMcpServers: props.disabledMcpServers,
    onApplyPatch: props.onApplyPatch,
    onRefinePatch: props.onRefinePatch,
    onWidgetChatAction: props.onWidgetChatAction,
  });

  // A finished turn shows what its checkpoint changed, as long as that is still on disk.
  const changesCard = (): TurnCardTarget | undefined => {
    const sessionId = props.sessionId;
    const userMessageId = props.turn.userMessageId;
    if (props.turn.isLive || sessionId === undefined || userMessageId === undefined) {
      return undefined;
    }
    return { sessionId, userMessageId };
  };

  // An artifact card pops in as soon as the turn records one, even mid-turn while live.
  const artifactsCard = (): TurnCardTarget | undefined => {
    const sessionId = props.sessionId;
    const userMessageId = props.turn.userMessageId;
    if (sessionId === undefined || userMessageId === undefined) {
      return undefined;
    }
    return { sessionId, userMessageId };
  };

  return (
    <>
      <Show
        when={useWorkFold()}
        fallback={<AssistantTurnPartRows parts={props.turn.parts} {...rowProps()} />}
      >
        <div class="flex flex-col gap-2">
          <CollapsibleRoot
            defaultOpen={false}
            open={workOpen()}
            onOpenChange={(next: boolean) => {
              userToggled = true;
              if (autoCloseRaf !== 0) {
                window.cancelAnimationFrame(autoCloseRaf);
                autoCloseRaf = 0;
              }
              setWorkOpen(next);
            }}
          >
            <FastTip label="Expand details" triggerClass="block w-full min-w-0">
              <CollapsibleTrigger
                class={cn(
                  'group flex w-full cursor-pointer items-center gap-1.5 rounded-control px-1.5 py-1 text-left text-meta outline-none transition-colors hover:bg-panel/60 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent',
                )}
              >
                <span
                  class={cn(
                    'i-mdi-chevron-down size-3.5 shrink-0 transition-transform group-data-[expanded]:rotate-180',
                  )}
                  aria-hidden="true"
                />
                <TruncateTooltip
                  title={workFoldLabel()}
                  triggerClass="min-w-0 flex-1 truncate font-medium text-muted group-hover:text-fg"
                >
                  {workFoldLabel()}
                </TruncateTooltip>
              </CollapsibleTrigger>
            </FastTip>
            <CollapsibleContent class="stream-collapsible-content">
              <div class="max-h-80 overflow-x-hidden overflow-y-auto overscroll-y-contain pt-1 [-ms-overflow-style:none] [scrollbar-width:thin]">
                <AssistantTurnPartRows
                  parts={workParts()}
                  forceOpenGroups={workOpen()}
                  containInParentScroll={true}
                  {...rowProps()}
                />
              </div>
            </CollapsibleContent>
          </CollapsibleRoot>
          <AssistantTurnPartRows parts={replyParts()} {...rowProps()} />
        </div>
      </Show>
      <Show when={artifactsCard()}>
        {(card) => (
          <TurnArtifactsCard sessionId={card().sessionId} userMessageId={card().userMessageId} />
        )}
      </Show>
      <Show when={changesCard()}>
        {(card) => (
          <TurnChangesCard
            sessionId={card().sessionId}
            userMessageId={card().userMessageId}
            onReview={(userMessageId) => props.onReviewTurn?.(userMessageId)}
          />
        )}
      </Show>
    </>
  );
}
