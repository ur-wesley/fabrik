import { Show, type JSX } from 'solid-js';
import type { StepListItem } from './subagent-roster';
import { SubagentRosterCard } from './subagent-roster-card';
import type { StreamWorkStep } from './stream-coalescer';
import { StepRow } from './stream-step-rows';

export interface StepListItemViewProps {
  readonly item: () => StepListItem;
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly containInParentScroll?: boolean;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

/**
 * Index-keyed row wrapper: the item accessor updates in place as steps stream,
 * so a row keeps its DOM, fold state and scroll position instead of remounting
 * whenever the coalescer rebuilds the group.
 */
export function StepListItemView(props: StepListItemViewProps): JSX.Element {
  const rosterSteps = (): readonly StreamWorkStep[] | undefined => {
    const current = props.item();
    return current.kind === 'roster' ? current.steps : undefined;
  };
  const step = (): StreamWorkStep | undefined => {
    const current = props.item();
    return current.kind === 'step' ? current.step : undefined;
  };
  return (
    <Show
      when={rosterSteps()}
      fallback={
        <Show when={step()}>
          {(current) => (
            <StepRow
              step={current()}
              streaming={props.streaming}
              containInParentScroll={props.containInParentScroll}
              actionsDisabled={props.actionsDisabled}
              chatActionsDisabled={props.chatActionsDisabled}
              disabledMcpServers={props.disabledMcpServers}
              onWidgetChatAction={props.onWidgetChatAction}
            />
          )}
        </Show>
      }
    >
      {(steps) => (
        <SubagentRosterCard
          steps={steps()}
          provider={props.provider}
          streaming={props.streaming}
          actionsDisabled={props.actionsDisabled}
          chatActionsDisabled={props.chatActionsDisabled}
          disabledMcpServers={props.disabledMcpServers}
          onWidgetChatAction={props.onWidgetChatAction}
        />
      )}
    </Show>
  );
}
