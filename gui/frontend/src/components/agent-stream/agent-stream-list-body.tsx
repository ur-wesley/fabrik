import { For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { isAssistantTurn, type StreamDisplayItem, type TurnDisplayItem } from './stream-coalescer';
import {
  CenteredAssistantTurnView,
  CenteredUserTurnBubble,
  TerminalStreamItemRow,
} from './stream-display-rows';
import { EmptyState } from '../ui/empty-state';

export interface AgentStreamListBodyProps {
  readonly displayItems: readonly StreamDisplayItem[];
  readonly turnItems: readonly TurnDisplayItem[];
  readonly centered: boolean;
  readonly listClass: string;
  readonly emptyState?: JSX.Element;
  readonly streaming?: boolean;
  readonly terminalMode: boolean;
  readonly modelLabel?: string;
  readonly provider?: string;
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

export function AgentStreamListBody(props: AgentStreamListBodyProps): JSX.Element {
  const [local] = splitProps(props, [
    'displayItems',
    'turnItems',
    'centered',
    'listClass',
    'emptyState',
    'streaming',
    'terminalMode',
    'modelLabel',
    'provider',
    'appliedPatchIds',
    'actionsDisabled',
    'latestAssistantActionState',
    'onSuggestedAction',
    'onWidgetChatAction',
    'onApplyPatch',
    'onRefinePatch',
  ]);

  return (
    <Show
      when={local.displayItems.length > 0}
      fallback={
        local.emptyState ?? (
          <EmptyState icon="i-mdi-message-outline" title="No agent activity yet" />
        )
      }
    >
      <ul class={cn('min-w-0', local.listClass)}>
        <Show
          when={local.centered}
          fallback={
            <For each={local.displayItems}>
              {(item) => (
                <TerminalStreamItemRow
                  item={item}
                  provider={local.provider}
                  streaming={local.streaming}
                  terminalMode={local.terminalMode}
                  appliedPatchIds={local.appliedPatchIds}
                  actionsDisabled={local.actionsDisabled}
                  onApplyPatch={local.onApplyPatch}
                  onRefinePatch={local.onRefinePatch}
                />
              )}
            </For>
          }
        >
          <For each={local.turnItems}>
            {(item) => (
              <li data-turn-anchor={item.id} class="flex scroll-mt-20 flex-col">
                <Show
                  when={isAssistantTurn(item) ? item : undefined}
                  fallback={
                    <CenteredUserTurnBubble
                      event={isAssistantTurn(item) ? { id: item.id, kind: 'text', body: '' } : item}
                    />
                  }
                >
                  {(turn) => (
                    <CenteredAssistantTurnView
                      turn={turn()}
                      modelLabel={local.modelLabel}
                      provider={local.provider}
                      streaming={local.streaming}
                      appliedPatchIds={local.appliedPatchIds}
                      actionsDisabled={local.actionsDisabled}
                      latestAssistantActionState={local.latestAssistantActionState}
                      onSuggestedAction={local.onSuggestedAction}
                      onWidgetChatAction={local.onWidgetChatAction}
                      onApplyPatch={local.onApplyPatch}
                      onRefinePatch={local.onRefinePatch}
                    />
                  )}
                </Show>
              </li>
            )}
          </For>
        </Show>
      </ul>
    </Show>
  );
}
