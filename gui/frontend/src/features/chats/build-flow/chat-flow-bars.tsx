import { Show, type JSX } from 'solid-js';
import { FlowDoneStrip } from './flow-done-strip';
import { FlowStageBar } from './flow-stage-bar';
import type { ChatFlow } from './use-chat-flow';

export interface ChatFlowBarsProps {
  readonly chatFlow: ChatFlow;
  readonly busy: boolean;
}

/** The row under the chat header for the thread's flow tier: the stage bar, the shipped strip, or nothing. */
export function ChatFlowBars(props: ChatFlowBarsProps): JSX.Element {
  const state = () => props.chatFlow.flow.state();
  return (
    <>
      <Show when={props.chatFlow.tier() === 'full'}>
        <FlowStageBar
          view={props.chatFlow.view()}
          pending={props.chatFlow.autopilot.pending()}
          busy={props.busy}
          notes={props.chatFlow.flowPrefs.prefs().notes}
          hasRoot={state().rootId !== null}
          hasRuns={state().jobs.length > 0}
          {...props.chatFlow.stageBar}
          whyOpen={props.chatFlow.whyOpen()}
        />
      </Show>
      <Show when={props.chatFlow.tier() === 'done'}>
        <FlowDoneStrip
          hasRoot={state().rootId !== null}
          onOpenCanvas={props.chatFlow.stageBar.onOpenCanvas}
          onDismiss={props.chatFlow.dismissDone}
        />
      </Show>
    </>
  );
}
