import { isSessionWorking } from '../chats/chat-activity';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { activeFlowsByRepo } from '../../stores/flow-store-active-runs';
import { useTerminalStore } from '../../stores/terminal-store';

export interface ActiveWorkCounts {
  /** Chat sessions with an agent turn in progress, plus active flow runs. */
  readonly agentRuns: number;
  /** Terminal sessions running a task. */
  readonly terminalTasks: number;
}

/**
 * Work that a restart would interrupt. Reads reactive stores, so calling it inside JSX
 * re-evaluates when runs start or finish.
 */
export function activeWorkCounts(): ActiveWorkCounts {
  const activity = useChatActivityStore().activity();
  const chatRuns = Object.keys(activity.sessions).filter((sid) =>
    isSessionWorking(activity, sid),
  ).length;
  const flowRuns = Object.values(activeFlowsByRepo()).reduce((sum, count) => sum + count, 0);
  return {
    agentRuns: chatRuns + flowRuns,
    terminalTasks: useTerminalStore().totalRunningTasks(),
  };
}
