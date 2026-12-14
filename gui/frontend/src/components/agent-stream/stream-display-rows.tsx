import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { For, Show, type JSX } from 'solid-js';
import { useAppContext, useOptionalAppContext } from '../../context/app-context';
import { repoFileDragAttrs } from '../../lib/launcher';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { glassSurfaceClass } from '../ui/glass-surface';
import { IconButton } from '../ui/icon-button';
import { cn } from '../../lib/utils';
import { attachmentPreviewUrl, formatAttachmentBytes } from '../../lib/chat-attachments';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { CreatedEntitiesStrip } from '../entity-links';
import { extractCreatedEntities } from '../../lib/entity-links';
import { RichMarkdown } from '../markdown';
import {
  AssistantTurnParts,
  CopyMessageButton,
  CopyTurnFooterButton,
  TurnFooterActions,
  UserTurnActions,
} from './assistant-turn-parts';
import { CanvasPatchProposalCard } from './canvas-patch-proposal-card';
import { isStepGroup, type AssistantTurn, type StreamDisplayItem } from './stream-coalescer';
import {
  cleanedAssistantCopyText,
  formatTimeLabel,
  isCopyableKind,
  streamEventsForEntityScan,
  toolIcon,
  type AgentStreamEvent,
  type AgentStreamKind,
} from './stream-console-helpers';
import { StreamStepGroupView } from './stream-step-group';
import { StreamMessageContextMenu } from './stream-message-context-menu';
import { SentTime } from './sent-time';
import { userMessageMenuItems, type TurnActions } from './turn-actions';
import { SuggestedActionChips } from './suggested-action-chips';
import { UserTurnAgentBadges } from './user-turn-agent-badges';
import { Badge, type BadgeVariant } from '../ui/badge';

/** Tone for a stream kind badge; mirrors the tones previously in stream-console-helpers `kindBadge`. */
function kindBadgeVariant(kind: AgentStreamKind): BadgeVariant {
  if (kind === 'error') return 'danger';
  if (kind === 'tool_end') return 'success';
  if (kind === 'thinking') return 'purple';
  return 'neutral';
}

export interface TerminalStreamItemRowProps {
  readonly item: StreamDisplayItem;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly terminalMode: boolean;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly itemRef?: (el: HTMLLIElement) => void;
}

function thinkingItemLabel(terminalMode: boolean, item: StreamDisplayItem): string {
  if (terminalMode || item.kind === 'step_group') {
    return 'Thinking';
  }
  return item.label ?? 'Thinking';
}

export function TerminalStreamItemRow(props: TerminalStreamItemRowProps): JSX.Element {
  return (
    <li ref={props.itemRef} data-turn-anchor={props.item.id} class="min-w-0 scroll-mt-20">
      <Show when={props.item.kind === 'step_group' ? props.item : undefined}>
        {(group) => (
          <StreamStepGroupView
            group={group()}
            provider={props.provider}
            streaming={props.streaming}
            inline={props.terminalMode}
            containInParentScroll={props.terminalMode}
          />
        )}
      </Show>
      {/* A published page has no row of its own; the turn renders its frame above the reply. */}
      <Show when={props.item.kind !== 'step_group' && props.item.kind !== 'html_render'}>
        <StreamMessageContextMenu
          copyBody={props.item.kind === 'step_group' ? '' : props.item.body}
          copyLabel="Message"
        >
          <div
            class={cn(
              'group relative min-w-0 select-text',
              props.terminalMode
                ? 'py-0.5 text-fg'
                : 'rounded-card border border-card-line bg-card px-2.5 py-2 text-card-fg',
            )}
          >
            <Show
              when={
                props.item.kind !== 'step_group' &&
                isCopyableKind(props.item.kind) &&
                props.item.body.trim() !== ''
              }
            >
              <CopyMessageButton body={props.item.kind === 'step_group' ? '' : props.item.body} />
            </Show>
            <Show when={props.item.kind !== 'step_group' && props.item.kind === 'thinking'}>
              <CollapsibleRoot defaultOpen={false}>
                <FastTip label="Expand details" triggerClass="block w-full min-w-0">
                  <CollapsibleTrigger class="group flex w-full cursor-pointer items-center gap-1.5 rounded-control py-0.5 text-left text-meta outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent">
                    <span class="i-mdi-brain size-3.5 shrink-0 text-purple" aria-hidden="true" />
                    <TruncateTooltip
                      title={
                        props.item.kind === 'step_group'
                          ? 'Thinking'
                          : (props.item.label ?? 'Thinking')
                      }
                      triggerClass="min-w-0 flex-1 truncate font-medium"
                    >
                      {thinkingItemLabel(props.terminalMode, props.item)}
                    </TruncateTooltip>
                    <Show when={!props.terminalMode}>
                      <Badge
                        variant={kindBadgeVariant(
                          props.item.kind === 'step_group' ? 'thinking' : props.item.kind,
                        )}
                      >
                        {props.item.kind === 'step_group'
                          ? 'reasoning'
                          : (props.item.label ?? 'reasoning')}
                      </Badge>
                    </Show>
                    <span
                      class="i-mdi-chevron-down size-3.5 shrink-0 transition-transform group-data-[expanded]:rotate-180"
                      aria-hidden="true"
                    />
                  </CollapsibleTrigger>
                </FastTip>
                <CollapsibleContent
                  class={cn(
                    'stream-collapsible-content pt-1',
                    props.terminalMode && 'ml-1.5 border-l-2 border-purple/30 pl-2.5 text-meta',
                  )}
                >
                  <RichMarkdown
                    source={props.item.kind === 'step_group' ? '' : props.item.body}
                    streaming={props.streaming}
                  />
                </CollapsibleContent>
              </CollapsibleRoot>
            </Show>
            <Show
              when={
                props.item.kind !== 'step_group' &&
                (props.item.kind === 'tool_start' || props.item.kind === 'tool_end')
              }
            >
              <div class="flex items-center gap-1.5 text-meta">
                <span
                  class={cn(
                    'size-3.5 shrink-0 text-muted',
                    toolIcon(props.item.kind === 'step_group' ? undefined : props.item.label),
                  )}
                  aria-hidden="true"
                />
                <TruncateTooltip
                  title={props.item.kind === 'step_group' ? 'tool' : (props.item.label ?? 'tool')}
                  triggerClass="min-w-0 flex-1 truncate font-mono text-fg"
                >
                  {props.item.kind === 'step_group' ? 'tool' : (props.item.label ?? 'tool')}
                </TruncateTooltip>
                <Show when={!props.terminalMode || props.item.kind === 'tool_start'}>
                  <Badge
                    variant={kindBadgeVariant(
                      props.item.kind === 'step_group' ? 'tool_end' : props.item.kind,
                    )}
                    class="shrink-0"
                  >
                    {props.item.kind !== 'step_group' && props.item.kind === 'tool_start'
                      ? 'running'
                      : 'done'}
                  </Badge>
                </Show>
              </div>
              <Show when={props.item.kind !== 'step_group' && props.item.body.trim() !== ''}>
                <pre class="mt-1 max-h-48 select-text overflow-auto rounded-control border border-line bg-panel/70 p-2 text-code leading-relaxed text-fg">
                  {props.item.kind === 'step_group' ? '' : props.item.body}
                </pre>
              </Show>
            </Show>
            <Show when={props.item.kind !== 'step_group' && props.item.kind === 'text'}>
              {props.item.kind !== 'step_group' && props.item.role === 'user' ? (
                <UserTurnAgentBadges
                  text={props.item.body}
                  agent={props.item.agent}
                  class="mb-1.5"
                />
              ) : null}
              <RichMarkdown
                source={props.item.kind === 'step_group' ? '' : props.item.body}
                streaming={props.streaming}
                slashCommands={true}
                outlineScopeId={props.item.kind === 'step_group' ? undefined : props.item.id}
              />
            </Show>
            <Show
              when={
                props.item.kind !== 'step_group' &&
                props.item.kind === 'patch' &&
                (props.item.rawPatchJSON ?? '') !== ''
              }
            >
              <CanvasPatchProposalCard
                eventId={props.item.id}
                patchOp={props.item.kind === 'step_group' ? undefined : props.item.patchOp}
                label={props.item.kind === 'step_group' ? undefined : props.item.label}
                body={props.item.kind === 'step_group' ? '' : props.item.body}
                rawPatchJSON={
                  props.item.kind === 'step_group' ? '' : (props.item.rawPatchJSON ?? '')
                }
                applied={props.appliedPatchIds?.has(props.item.id) === true}
                disabled={props.actionsDisabled}
                onApply={props.onApplyPatch}
                onRefine={props.onRefinePatch}
              />
            </Show>
            <Show when={props.item.kind !== 'step_group' && props.item.kind === 'activity'}>
              <div class="flex items-center gap-2 text-body text-muted">
                <span class="size-1.5 shrink-0 rounded-pill bg-success" aria-hidden="true" />
                <TruncateTooltip
                  title={props.item.kind === 'step_group' ? '' : props.item.body}
                  triggerClass="min-w-0 flex-1 truncate"
                >
                  {props.item.kind === 'step_group' ? '' : props.item.body}
                </TruncateTooltip>
              </div>
            </Show>
            <Show when={props.item.kind !== 'step_group' && props.item.kind === 'error'}>
              <div class="flex items-center gap-2">
                <span
                  class="i-mdi-alert-circle-outline size-4 shrink-0 text-danger"
                  aria-hidden="true"
                />
                <span class="flex-1 text-body-strong text-danger">
                  {props.item.kind === 'step_group' ? 'Error' : (props.item.label ?? 'Error')}
                </span>
              </div>
              <Show when={props.item.kind !== 'step_group' && props.item.body.trim() !== ''}>
                <pre class="mt-1 select-text overflow-x-auto rounded-control border border-line bg-danger-bg p-2 text-code leading-relaxed text-danger">
                  {props.item.kind === 'step_group' ? '' : props.item.body}
                </pre>
              </Show>
            </Show>
          </div>
        </StreamMessageContextMenu>
      </Show>
    </li>
  );
}

function attachmentFallbackIcon(kind: string): string {
  if (kind === 'pasted') {
    return 'i-mdi-text-box-outline';
  }
  if (kind === 'image') {
    return 'i-mdi-image-outline';
  }
  return 'i-mdi-file-document-outline';
}

export function CenteredUserTurnBubble(props: {
  readonly event: AgentStreamEvent;
  readonly actionsDisabled?: boolean;
  /** Edit / rewind / fork for this message; omitted where the pane offers none. */
  readonly turnActions?: TurnActions;
}): JSX.Element {
  const [state] = useAppContext();
  const messageId = (): string => (props.event.messageId ?? '').trim();
  return (
    <StreamMessageContextMenu
      copyBody={props.event.body}
      copyLabel="Message"
      triggerClass="ml-auto max-w-[85%]"
      extraItems={userMessageMenuItems(
        props.turnActions,
        messageId(),
        props.event.body,
        props.actionsDisabled === true,
      )}
    >
      <div class="group relative select-text rounded-dialog border border-accent/25 bg-accent/10 px-3 py-1.5 text-fg">
        <Show when={(props.event.attachments?.length ?? 0) > 0}>
          <div class="mb-1.5 flex flex-wrap gap-1.5">
            <For each={props.event.attachments ?? []}>
              {(att) => {
                const preview = (): string | null => attachmentPreviewUrl(att);
                const attPath = (): string => (att.path ?? '').trim();
                const canDrag = (): boolean => attPath() !== '';
                return (
                  <Show
                    when={preview() !== null}
                    fallback={
                      <span
                        {...repoFileDragAttrs(state.currentRepo, attPath(), false)}
                        class={cn(
                          'inline-flex items-center gap-1.5 rounded-card border border-line bg-panel/80 px-2 py-1 text-body text-fg',
                          canDrag() && 'cursor-grab active:cursor-grabbing',
                        )}
                      >
                        <span
                          class={cn(
                            attachmentFallbackIcon(att.kind),
                            'size-3.5 shrink-0 text-muted',
                          )}
                          aria-hidden="true"
                        />
                        <TruncateTooltip
                          title={att.name}
                          triggerClass="max-w-44 truncate font-mono"
                        >
                          {att.name}
                        </TruncateTooltip>
                        <span class="font-mono text-muted">{formatAttachmentBytes(att.size)}</span>
                      </span>
                    }
                  >
                    <FastTip label={`${att.name} (${formatAttachmentBytes(att.size)})`}>
                      <img
                        src={preview() ?? ''}
                        alt={att.name}
                        {...repoFileDragAttrs(state.currentRepo, attPath(), false)}
                        class={cn(
                          'size-16 rounded-card border border-line object-cover',
                          canDrag() && 'cursor-grab active:cursor-grabbing',
                        )}
                      />
                    </FastTip>
                  </Show>
                );
              }}
            </For>
          </div>
        </Show>
        <Show when={props.event.body.trim() !== ''}>
          <UserTurnAgentBadges text={props.event.body} agent={props.event.agent} class="mb-1.5" />
          <RichMarkdown
            class="text-body leading-relaxed"
            source={props.event.body}
            slashCommands={true}
          />
        </Show>
        <div class="mt-0.5 flex items-center justify-between gap-2 text-code text-muted">
          <SentTime timestamp={props.event.timestamp} />
          <div class="flex items-center gap-1 opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100">
            <UserTurnActions
              turnActions={props.turnActions}
              messageId={messageId()}
              body={props.event.body}
              disabled={props.actionsDisabled === true}
            />
            <Show when={props.event.body.trim() !== ''}>
              <CopyMessageButton body={props.event.body} variant="inline" />
            </Show>
          </div>
        </div>
      </div>
    </StreamMessageContextMenu>
  );
}

export interface CenteredAssistantTurnViewProps {
  readonly turn: AssistantTurn;
  readonly sessionId?: string;
  readonly boardId?: string | null;
  readonly modelLabel?: string;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly repoPath?: string | null;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly latestAssistantActionState: {
    readonly eventId: string | null;
    readonly actions: readonly CanvasSuggestedAction[];
  };
  readonly onSuggestedAction?: (action: CanvasSuggestedAction, mode: 'send' | 'draft') => void;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onReviewTurn?: (userMessageId: string) => void;
  /** Edit / rewind / retry / fork offered by the pane for this thread. */
  readonly turnActions?: TurnActions;
}

export function CenteredAssistantTurnView(props: CenteredAssistantTurnViewProps): JSX.Element {
  const appContext = useOptionalAppContext();
  const repoPath = (): string | undefined =>
    props.repoPath ?? appContext?.[0].currentRepo ?? undefined;
  const userMessageId = (): string | undefined => {
    const id = props.turn.userMessageId;
    return id === undefined || id.trim() === '' ? undefined : id;
  };
  const retryAction = (): (() => void) | undefined => {
    if (props.turnActions === undefined || userMessageId() === undefined) {
      return undefined;
    }
    return () => props.turnActions?.onRetry(userMessageId() ?? '');
  };
  const forkAction = (): (() => void) | undefined => {
    if (props.turnActions === undefined || userMessageId() === undefined) {
      return undefined;
    }
    return () => props.turnActions?.onFork(userMessageId() ?? '');
  };
  return (
    <StreamMessageContextMenu
      copyBody={cleanedAssistantCopyText(props.turn.copyText)}
      copyLabel="Response"
    >
      <div class="group relative select-text py-1 text-fg">
        <div class="mb-2 flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 text-meta">
          <span
            class="i-mdi-robot-happy-outline size-3.5 shrink-0 text-accent"
            aria-hidden="true"
          />
          <span class="shrink-0 font-semibold text-fg">Assistant</span>
          <Show when={(props.modelLabel ?? '').trim() !== ''}>
            <span>·</span>
            <span data-testid="assistant-model-label" class="min-w-0 break-words font-mono">
              {props.modelLabel}
            </span>
          </Show>
          <span>·</span>
          <span class="shrink-0 font-mono">{formatTimeLabel(props.turn.timestamp)}</span>
        </div>
        <AssistantTurnParts
          turn={props.turn}
          sessionId={props.sessionId}
          boardId={props.boardId ?? null}
          provider={props.provider}
          streaming={props.turn.isLive}
          repoPath={repoPath()}
          appliedPatchIds={props.appliedPatchIds}
          actionsDisabled={props.actionsDisabled}
          chatActionsDisabled={props.chatActionsDisabled}
          disabledMcpServers={props.disabledMcpServers}
          onApplyPatch={props.onApplyPatch}
          onRefinePatch={props.onRefinePatch}
          onFrameChatAction={props.onFrameChatAction}
          onReviewTurn={props.onReviewTurn}
          onVerifyTurn={() => props.onFrameChatAction?.('/verify', 'send')}
        />
        <CreatedEntitiesStrip
          entities={extractCreatedEntities(streamEventsForEntityScan(props.turn))}
        />
        <Show
          when={
            props.streaming !== true &&
            props.onSuggestedAction !== undefined &&
            props.turn.parts.some(
              (p) => !isStepGroup(p) && p.id === props.latestAssistantActionState.eventId,
            ) &&
            props.latestAssistantActionState.actions.length > 0
          }
        >
          <SuggestedActionChips
            actions={props.latestAssistantActionState.actions}
            disabled={props.actionsDisabled}
            onAction={(action, mode) => {
              props.onSuggestedAction?.(action, mode);
            }}
          />
        </Show>
        <Show when={!props.turn.isLive}>
          <div class="mt-2 flex items-center gap-1.5">
            <Show when={cleanedAssistantCopyText(props.turn.copyText) !== ''}>
              <CopyTurnFooterButton body={cleanedAssistantCopyText(props.turn.copyText)} />
            </Show>
            <TurnFooterActions
              onRetry={retryAction()}
              onFork={forkAction()}
              disabled={props.chatActionsDisabled === true}
            />
          </div>
        </Show>
      </div>
    </StreamMessageContextMenu>
  );
}

export function JumpToBottomButton(props: {
  readonly centered: boolean;
  readonly onClick: () => void;
}): JSX.Element {
  return (
    <IconButton
      label="Jump to bottom (resume auto-scroll)"
      aria-label="Jump to bottom"
      onClick={() => {
        props.onClick();
      }}
      class={glassSurfaceClass({
        radius: 'pill',
        class: cn(
          'absolute right-4 z-20 flex size-8 items-center justify-center text-accent-fg',
          props.centered ? 'bottom-32' : 'bottom-3',
        ),
      })}
    >
      <span class="i-mdi-arrow-down size-4" aria-hidden="true" />
    </IconButton>
  );
}
