/* oxlint-disable eslint/max-lines -- AssistantTurnParts owns the copy/action buttons, the part rows, the work folds and the interleaved segment builder in one cohesive module. */
import {
  For,
  createMemo,
  createRenderEffect,
  createSignal,
  onCleanup,
  Show,
  type JSX,
} from 'solid-js';
import { createStore, reconcile } from 'solid-js/store';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { FastTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { Spinner } from '../ui/spinner';
import { cn } from '../../lib/utils';
import { RichMarkdown } from '../markdown';
import { CanvasPatchProposalCard } from './canvas-patch-proposal-card';
import { htmlRenderRefsFromParts, type HtmlRenderRef } from './html-render-events';
import { isStepGroup, type AssistantTurn, type StreamDisplayItem } from './stream-coalescer';
import { copyTextBody, isStreamWorkPart } from './stream-console-helpers';
import { StreamStepGroupView } from './stream-step-group';
import { extractSuggestedActionsFromMarkdown } from './suggested-actions';
import { TurnArtifactsCard } from './turn-artifacts-card';
import { TurnChangesCard } from './turn-changes-card';
import { TurnHtmlRenders } from './turn-html-renders';
import { api } from '../../lib/api';
import type { TurnActions } from './turn-actions';
import { AssistantTurnWorkFold } from './assistant-turn-work-fold';
import { maxIsoTimestamp, minIsoTimestamp } from './work-summary';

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
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function AssistantTurnPartRows(props: AssistantTurnPartRowsProps): JSX.Element {
  return (
    <div
      class={cn(
        'flex min-w-0 select-text flex-col',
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
                  onFrameChatAction={props.onFrameChatAction}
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
                slashCommands={true}
                outlineScopeId={isStepGroup(part) ? undefined : part.id}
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
              <Show
                when={!isStepGroup(part) && part.status === 'running'}
                fallback={
                  <div class={cn('flex items-center gap-2 py-1 text-muted')} role="separator">
                    <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
                    <span class={cn('i-mdi-compress size-3.5 shrink-0')} aria-hidden="true" />
                    <span class={cn('shrink-0 text-meta')}>
                      {isStepGroup(part) ? '' : part.label || 'Context compacted'}
                    </span>
                    <Show when={!isStepGroup(part) && (part.body ?? '').trim() !== ''}>
                      <span class={cn('shrink-0 text-meta text-muted')}>
                        · {isStepGroup(part) ? '' : part.body}
                      </span>
                    </Show>
                    <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
                  </div>
                }
              >
                <div class={cn('flex items-center gap-2 py-1 text-muted')} role="status">
                  <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
                  <Spinner size="sm" label="Compacting context" />
                  <span class={cn('shrink-0 text-meta')}>
                    {isStepGroup(part) ? '' : part.label || 'Compacting context…'}
                  </span>
                  <span class={cn('h-px flex-1 bg-line')} aria-hidden="true" />
                </div>
              </Show>
            </Show>
          </>
        )}
      </For>
    </div>
  );
}

/** The turn a changes card belongs to: a finished turn whose session is on screen. */
interface TurnCardTarget {
  readonly sessionId: string;
  readonly userMessageId: string;
}

export interface AssistantTurnPartsProps {
  readonly turn: AssistantTurn;
  readonly sessionId?: string;
  readonly boardId?: string | null;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly repoPath?: string | null;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onReviewTurn?: (userMessageId: string) => void;
  readonly onVerifyTurn?: (userMessageId: string) => void;
}

function pinTitleFor(body: string): string {
  const first =
    body
      .split('\n')
      .find((line) => line.trim() !== '')
      ?.trim() ?? 'Pinned from chat';
  const clean = first.replace(/^#+\s*/u, '');
  return clean.slice(0, 80) || 'Pinned from chat';
}

export function PinToCanvasButton(props: {
  readonly boardId: string;
  readonly turn: AssistantTurn;
}): JSX.Element {
  const [busy, setBusy] = createSignal(false);
  const excerpt = (): string => {
    for (const part of props.turn.parts) {
      if (!isStepGroup(part) && part.kind === 'text' && (part.body ?? '').trim() !== '') {
        return (part.body ?? '').trim().slice(0, 2000);
      }
    }
    return '';
  };
  const handlePin = (): void => {
    const body = excerpt();
    if (body === '' || busy()) return;
    setBusy(true);
    void api
      .canvasCreateThought(props.boardId, {
        BranchID: '',
        Kind: 'idea',
        Title: pinTitleFor(body),
        Body: body,
        FileRefsJSON: '[]',
        MetaJSON: '{}',
      })
      .then((res) => {
        setBusy(false);
        if (res.isOk()) {
          toast.success('Pinned to Canvas');
        } else {
          toast.error(`Pin failed: ${res.error.message}`);
        }
      });
  };
  return (
    <FastTip label="Pin this response to the Canvas board">
      <Button
        variant="ghost"
        size="sm"
        aria-label="Pin to Canvas"
        disabled={busy()}
        onClick={handlePin}
        class="h-auto gap-1 px-1.5 py-0.5 text-code text-muted"
      >
        <span class="i-mdi-pin-outline size-3.5" aria-hidden="true" />
        <span>Pin to Canvas</span>
      </Button>
    </FastTip>
  );
}

/** One contiguous run of a turn: folded work (steps, activity) or visible output. */
interface TurnWorkSegment {
  readonly kind: 'work';
  readonly id: string;
  readonly parts: readonly StreamDisplayItem[];
  readonly startedAt?: string;
  readonly endedAt?: string;
}

interface TurnOutputSegment {
  readonly kind: 'output';
  readonly id: string;
  readonly parts: readonly StreamDisplayItem[];
}

export type TurnSegment = TurnWorkSegment | TurnOutputSegment;

/** A work segment's own span, so a fold settles the moment output follows it. */
function workSegmentSpan(parts: readonly StreamDisplayItem[]): {
  readonly startedAt?: string;
  readonly endedAt?: string;
} {
  let startedAt: string | undefined;
  let endedAt: string | undefined;
  for (const part of parts) {
    const start = isStepGroup(part) ? part.startedAt : part.timestamp;
    const end = isStepGroup(part) ? part.endedAt : part.timestamp;
    startedAt = minIsoTimestamp(startedAt, start);
    endedAt = maxIsoTimestamp(endedAt, end);
  }
  return { startedAt, endedAt };
}

/**
 * Splits a turn into contiguous work and output runs so every work fold and every reply
 * block renders in the order the provider produced them. The coalescer already flushes a
 * step group before each text, patch or compaction, so a run is already one fold.
 */
export function buildTurnSegments(parts: readonly StreamDisplayItem[]): readonly TurnSegment[] {
  const segments: TurnSegment[] = [];
  let run: StreamDisplayItem[] = [];
  let runIsWork = false;
  const flush = (): void => {
    const first = run[0];
    if (first !== undefined) {
      segments.push(
        runIsWork
          ? { kind: 'work', id: first.id, parts: run, ...workSegmentSpan(run) }
          : { kind: 'output', id: first.id, parts: run },
      );
    }
    run = [];
  };
  for (const part of parts) {
    const isWork = isStreamWorkPart(part);
    if (run.length > 0 && isWork !== runIsWork) {
      flush();
    }
    runIsWork = isWork;
    run.push(part);
  }
  flush();
  return segments;
}

export function AssistantTurnParts(props: AssistantTurnPartsProps): JSX.Element {
  const segments = createMemo((): readonly TurnSegment[] => buildTurnSegments(props.turn.parts));

  /**
   * Pages the turn published, named by its `html_render` parts in production order. The
   * reference list is compared by content: a streamed token rebuilds every part, and a fresh
   * array identity would remount the mounted frames on every delta.
   */
  const htmlRenderRefs = createMemo(
    (): readonly HtmlRenderRef[] => htmlRenderRefsFromParts(props.turn.parts),
    undefined,
    {
      equals: (previous, next) =>
        previous.length === next.length &&
        previous.every((ref, index) => {
          const other = next[index];
          return (
            other !== undefined &&
            ref.id === other.id &&
            ref.title === other.title &&
            ref.height === other.height
          );
        }),
    },
  );

  /** The reply the pages belong above; a turn that ends on work alone has none yet. */
  const lastTextPartId = createMemo((): string | undefined => {
    const parts = props.turn.parts;
    for (let index = parts.length - 1; index >= 0; index -= 1) {
      const part = parts[index];
      if (part !== undefined && !isStepGroup(part) && part.kind === 'text') {
        return part.id;
      }
    }
    return undefined;
  });

  const anchorSegmentId = createMemo((): string | undefined => {
    const anchor = lastTextPartId();
    if (anchor === undefined) {
      return undefined;
    }
    return segments().find((segment) => segment.parts.some((part) => part.id === anchor))?.id;
  });

  // Reconcile by segment id so a streaming update grows the same fold and row nodes
  // instead of remounting them and collapsing what the user expanded.
  const [segmentStore, setSegmentStore] = createStore<{ list: TurnSegment[] }>({ list: [] });
  createRenderEffect(() => {
    setSegmentStore('list', reconcile([...segments()], { key: 'id' }));
  });

  /**
   * Split the segments around the page slot so the slot itself stays a single stable DOM
   * node for the life of the turn. Without pages the slot is empty, so everything stays in
   * one list and folds keep their mounted nodes across streaming updates.
   */
  const segmentSplit = createMemo(
    (): {
      readonly before: readonly TurnSegment[];
      readonly after: readonly TurnSegment[];
    } => {
      const list = segmentStore.list;
      if (htmlRenderRefs().length === 0) {
        return { before: list, after: [] };
      }
      const anchor = anchorSegmentId();
      if (anchor === undefined) {
        return { before: list, after: [] };
      }
      const index = list.findIndex((segment) => segment.id === anchor);
      if (index < 0) {
        return { before: list, after: [] };
      }
      return { before: list.slice(0, index), after: list.slice(index) };
    },
  );

  // Each fold keeps its own toggle state, so opening one leaves the others alone.
  const [openSegments, setOpenSegments] = createSignal<Record<string, boolean>>({});
  const segmentOpen = (id: string): boolean => openSegments()[id] === true;
  const setSegmentOpen = (id: string, next: boolean): void => {
    setOpenSegments((prev) => ({ ...prev, [id]: next }));
  };

  /** Only the trailing work run of a live turn keeps the ticking timer and activity. */
  const trailingWorkId = (): string | undefined => {
    const list = segmentStore.list;
    const last = list[list.length - 1];
    return last !== undefined && last.kind === 'work' ? last.id : undefined;
  };

  const rowProps = (): Omit<AssistantTurnPartRowsProps, 'parts' | 'forceOpenGroups'> => ({
    provider: props.provider,
    streaming: props.streaming,
    appliedPatchIds: props.appliedPatchIds,
    actionsDisabled: props.actionsDisabled,
    chatActionsDisabled: props.chatActionsDisabled,
    disabledMcpServers: props.disabledMcpServers,
    onApplyPatch: props.onApplyPatch,
    onRefinePatch: props.onRefinePatch,
    onFrameChatAction: props.onFrameChatAction,
  });

  const renderSegment = (segment: TurnSegment): JSX.Element => (
    <Show
      when={segment.kind === 'work' ? segment : undefined}
      fallback={<AssistantTurnPartRows parts={segment.parts} {...rowProps()} />}
    >
      {(work) => (
        <AssistantTurnWorkFold
          parts={work().parts}
          isLive={props.turn.isLive && work().id === trailingWorkId()}
          hasWork={work().parts.length > 0}
          startedAt={work().startedAt}
          endedAt={work().endedAt}
          open={segmentOpen(work().id)}
          onOpenChange={(next: boolean) => setSegmentOpen(work().id, next)}
        >
          <AssistantTurnPartRows
            parts={work().parts}
            forceOpenGroups={segmentOpen(work().id)}
            containInParentScroll={true}
            {...rowProps()}
          />
        </AssistantTurnWorkFold>
      )}
    </Show>
  );

  const trailingLiveFold = (): JSX.Element => (
    <AssistantTurnWorkFold
      parts={[]}
      isLive={true}
      hasWork={false}
      startedAt={props.turn.startedAt}
      endedAt={props.turn.endedAt}
      open={false}
      onOpenChange={() => {}}
    >
      {null}
    </AssistantTurnWorkFold>
  );

  /** A finished turn shows what its checkpoint changed, as long as that is still on disk. */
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
      <div class="flex flex-col gap-2">
        <For each={segmentSplit().before}>{(segment) => renderSegment(segment)}</For>
        {/* A live turn with no reply text yet keeps its ticking line before the pages. */}
        <Show
          when={
            lastTextPartId() === undefined && props.turn.isLive && trailingWorkId() === undefined
          }
        >
          {trailingLiveFold()}
        </Show>
        {/* The one stable slot for pages: it never moves between reply/no-reply trees. */}
        <Show when={(props.sessionId ?? '').trim() !== '' && htmlRenderRefs().length > 0}>
          <TurnHtmlRenders
            sessionId={props.sessionId ?? ''}
            refs={htmlRenderRefs()}
            streaming={props.streaming === true}
            repoPath={props.repoPath}
            actionsDisabled={props.actionsDisabled}
            chatActionsDisabled={props.chatActionsDisabled}
            disabledMcpServers={props.disabledMcpServers}
            onChatAction={props.onFrameChatAction}
          />
        </Show>
        <For each={segmentSplit().after}>{(segment) => renderSegment(segment)}</For>
        {/* A live turn with no work at the tail still ticks; the line goes on completion. */}
        <Show
          when={
            lastTextPartId() !== undefined && props.turn.isLive && trailingWorkId() === undefined
          }
        >
          {trailingLiveFold()}
        </Show>
      </div>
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
            onVerify={
              props.onVerifyTurn !== undefined
                ? (userMessageId) => props.onVerifyTurn?.(userMessageId)
                : undefined
            }
          />
        )}
      </Show>
      <Show when={(props.boardId ?? '') !== '' && !props.turn.isLive}>
        <div class="mt-1 flex items-center gap-1.5">
          <PinToCanvasButton boardId={props.boardId ?? ''} turn={props.turn} />
        </div>
      </Show>
    </>
  );
}
