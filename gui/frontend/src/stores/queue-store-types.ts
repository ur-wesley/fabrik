import type { AgentStreamEvent } from '../components/agent-stream/agent-stream-console';
import type { CanvasQueueStreamEnvelope } from '../types/canvas';
import type {
  CanvasQueueJob,
  CanvasQueueJobInput,
  CanvasQueueUpdate,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { QueueUpdatedPayload } from './queue-live-events';

export interface QueueStoreState {
  readonly boardId: () => string | null;
  readonly paused: () => boolean;
  readonly jobs: () => readonly CanvasQueueJob[];
  readonly runningByRepo: () => Readonly<Record<string, number>>;
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly activeJob: () => CanvasQueueJob | null;
  readonly runningJobs: () => readonly CanvasQueueJob[];
  readonly runningSequential: () => readonly CanvasQueueJob[];
  readonly runningParallel: () => readonly CanvasQueueJob[];
  readonly sequential: () => readonly CanvasQueueJob[];
  readonly parallel: () => readonly CanvasQueueJob[];
  readonly liveStreams: () => Readonly<Record<string, readonly AgentStreamEvent[]>>;
  readonly livePhases: () => Readonly<Record<string, string>>;
  readonly liveDiffs: () => Readonly<Record<string, string>>;
  readonly liveTokens: () => Readonly<
    Record<string, { readonly in: number; readonly out: number }>
  >;
}

export interface QueueStoreActions {
  readonly setBoardId: (boardID: string | null) => void;
  readonly refresh: (boardID: string, repoPath?: string | null) => Promise<void>;
  readonly scheduleRefresh: (boardID: string) => void;
  readonly clearLiveForBoardSwitch: () => void;
  readonly enqueue: (boardID: string, input: Partial<CanvasQueueJobInput>) => Promise<boolean>;
  readonly patch: (id: string, update: Partial<CanvasQueueUpdate>) => Promise<boolean>;
  readonly remove: (id: string) => Promise<boolean>;
  readonly reorder: (boardID: string, orderedIDs: readonly string[]) => Promise<boolean>;
  readonly cancel: (id: string) => Promise<boolean>;
  readonly pauseBoard: (boardID: string, cancelActive?: boolean) => Promise<boolean>;
  readonly resumeBoard: (boardID: string) => Promise<boolean>;
  readonly patchJobTokens: (jobId: string, tokensIn: number, tokensOut: number) => void;
  readonly patchJobInList: (job: CanvasQueueJob) => void;
  readonly setJobs: (next: readonly CanvasQueueJob[]) => void;
  readonly mergeJobsOrder: (ordered: readonly CanvasQueueJob[]) => void;
  readonly removeJobLocal: (jobId: string) => void;
  readonly handleQueueUpdatedEvent: (
    data: QueueUpdatedPayload,
    activeBoardId: string | null,
  ) => boolean;
  readonly handleQueueStreamEvent: (
    data: CanvasQueueStreamEnvelope,
    activeBoardId: string | null,
  ) => boolean;
}

export interface QueueStore {
  readonly state: QueueStoreState;
  readonly actions: QueueStoreActions;
}

export interface QueueCanvasListenersOptions {
  readonly getActiveBoardId: () => string | null;
  readonly onQueueUpdated?: (boardId: string) => void;
}
