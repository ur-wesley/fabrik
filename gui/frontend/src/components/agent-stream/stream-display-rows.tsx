import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { For, Show, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { repoFileDragAttrs } from '../../lib/launcher';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { cn } from '../../lib/utils';
import { attachmentPreviewUrl, formatAttachmentBytes } from '../../features/chats/chat-attachments';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { CreatedEntitiesStrip } from '../entity-links';
import { extractCreatedEntities } from '../../lib/entity-links';
import { RichMarkdown } from '../markdown';
import {
  AssistantTurnLiveDuration,
  AssistantTurnParts,
  CopyMessageButton,
  CopyTurnFooterButton,
} from './assistant-turn-parts';
import { CanvasPatchProposalCard } from './canvas-patch-proposal-card';
import { isStepGroup, type AssistantTurn, type StreamDisplayItem } from './stream-coalescer';
import {
  cleanedAssistantCopyText,
  eventTimeLabel,
  formatTimeLabel,
  isCopyableKind,
  kindBadge,
  streamEventsForEntityScan,
  toolIcon,
  type AgentStreamEvent,
} from './stream-console-helpers';
import { StreamStepGroupView } from './stream-step-group';
import { SuggestedActionChips } from './suggested-action-chips';

export interface TerminalStreamItemRowProps {
  readonly item: StreamDisplayItem;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly terminalMode: boolean;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
}

function thinkingItemLabel(terminalMode: boolean, item: StreamDisplayItem): string {
  if (terminalMode || item.kind === 'step_group') {
    return 'Thinking';
  }
  return item.label ?? 'Thinking';
}

export function TerminalStreamItemRow(props: TerminalStreamItemRowProps): JSX.Element {
  return (
    <li data-turn-anchor={props.item.id} class="min-w-0 scroll-mt-20">
      <Show when={props.item.kind === 'step_group' ? props.item : undefined}>
        {(group) => (
          <StreamStepGroupView
            group={group()}
            provider={props.provider}
            streaming={props.streaming}
            inline={props.terminalMode}
          />
        )}
      </Show>
      <Show when={props.item.kind !== 'step_group'}>
        <div
          class={cn(
            'group relative min-w-0',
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
                    <span
                      class={cn(
                        'inline-flex items-center rounded-pill border px-1.5 py-px text-meta',
                        kindBadge(props.item.kind === 'step_group' ? 'thinking' : props.item.kind),
                      )}
                    >
                      {props.item.kind === 'step_group'
                        ? 'reasoning'
                        : (props.item.label ?? 'reasoning')}
                    </span>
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
                <span
                  class={cn(
                    'inline-flex shrink-0 items-center rounded-pill border px-1.5 py-px text-meta',
                    kindBadge(props.item.kind === 'step_group' ? 'tool_end' : props.item.kind),
                  )}
                >
                  {props.item.kind !== 'step_group' && props.item.kind === 'tool_start'
                    ? 'running'
                    : 'done'}
                </span>
              </Show>
            </div>
            <Show when={props.item.kind !== 'step_group' && props.item.body.trim() !== ''}>
              <pre class="mt-1 max-h-48 overflow-auto rounded-control border border-line bg-panel/70 p-2 text-code leading-relaxed text-fg">
                {props.item.kind === 'step_group' ? '' : props.item.body}
              </pre>
            </Show>
          </Show>
          <Show when={props.item.kind !== 'step_group' && props.item.kind === 'text'}>
            <RichMarkdown
              source={props.item.kind === 'step_group' ? '' : props.item.body}
              streaming={props.streaming}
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
              rawPatchJSON={props.item.kind === 'step_group' ? '' : (props.item.rawPatchJSON ?? '')}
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
              <pre class="mt-1 overflow-x-auto rounded-control border border-line bg-danger-bg p-2 text-code leading-relaxed text-danger">
                {props.item.kind === 'step_group' ? '' : props.item.body}
              </pre>
            </Show>
          </Show>
        </div>
      </Show>
    </li>
  );
}

export function CenteredUserTurnBubble(props: { readonly event: AgentStreamEvent }): JSX.Element {
  const [state] = useAppContext();
  return (
    <div class="group relative ml-auto max-w-[85%] rounded-dialog border border-accent/25 bg-accent/10 px-3.5 py-2.5 text-fg">
      <Show when={(props.event.attachments?.length ?? 0) > 0}>
        <div class="mb-2 flex flex-wrap gap-1.5">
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
                          att.kind === 'pasted'
                            ? 'i-mdi-text-box-outline'
                            : 'i-mdi-file-document-outline',
                          'size-3.5 shrink-0 text-muted',
                        )}
                        aria-hidden="true"
                      />
                      <TruncateTooltip title={att.name} triggerClass="max-w-44 truncate font-mono">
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
        <RichMarkdown class="text-body leading-relaxed" source={props.event.body} />
      </Show>
      <div class="mt-1 flex items-center justify-between gap-2 text-code text-muted">
        <span class="font-mono tabular-nums">{eventTimeLabel(props.event)}</span>
        <Show when={props.event.body.trim() !== ''}>
          <CopyMessageButton body={props.event.body} variant="inline" />
        </Show>
      </div>
    </div>
  );
}

export interface CenteredAssistantTurnViewProps {
  readonly turn: AssistantTurn;
  readonly modelLabel?: string;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly latestAssistantActionState: {
    readonly eventId: string | null;
    readonly actions: readonly CanvasSuggestedAction[];
  };
  readonly onSuggestedAction?: (action: CanvasSuggestedAction, mode: 'send' | 'draft') => void;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
}

export function CenteredAssistantTurnView(props: CenteredAssistantTurnViewProps): JSX.Element {
  return (
    <div class="group relative py-1 text-fg">
      <div class="mb-2 flex items-center gap-1.5 text-meta">
        <span class="i-mdi-robot-happy-outline size-3.5 shrink-0 text-accent" aria-hidden="true" />
        <span class="font-semibold text-fg">Assistant</span>
        <Show when={(props.modelLabel ?? '').trim() !== ''}>
          <span>·</span>
          <TruncateTooltip
            title={props.modelLabel ?? ''}
            triggerClass="max-w-48 truncate font-mono"
          >
            {props.modelLabel}
          </TruncateTooltip>
        </Show>
        <span>·</span>
        <span class="font-mono">{formatTimeLabel(props.turn.timestamp)}</span>
        <Show when={props.turn.isLive}>
          <span
            data-testid="turn-live-indicator"
            class="ml-1 inline-flex items-center gap-1.5 rounded-pill border border-accent/25 bg-accent/10 px-2 py-px text-code tabular-nums text-accent-text"
          >
            <span class="size-1.5 animate-pulse rounded-pill bg-accent" aria-hidden="true" />
            <AssistantTurnLiveDuration startedAt={props.turn.startedAt} />
          </span>
        </Show>
      </div>
      <AssistantTurnParts
        turn={props.turn}
        provider={props.provider}
        streaming={props.turn.isLive}
        appliedPatchIds={props.appliedPatchIds}
        actionsDisabled={props.actionsDisabled}
        onApplyPatch={props.onApplyPatch}
        onRefinePatch={props.onRefinePatch}
        onWidgetChatAction={props.onWidgetChatAction}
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
      <Show when={!props.turn.isLive && cleanedAssistantCopyText(props.turn.copyText) !== ''}>
        <CopyTurnFooterButton body={cleanedAssistantCopyText(props.turn.copyText)} />
      </Show>
    </div>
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
      class={cn(
        'surface-floating absolute right-4 z-20 flex size-8 items-center justify-center rounded-pill text-accent-fg',
        props.centered ? 'bottom-32' : 'bottom-3',
      )}
    >
      <span class="i-mdi-arrow-down size-4" aria-hidden="true" />
    </IconButton>
  );
}
