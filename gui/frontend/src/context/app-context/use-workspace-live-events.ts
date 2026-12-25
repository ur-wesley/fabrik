import { Events } from '@wailsio/runtime';
import { createEffect, onCleanup, untrack, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { repoDisplayName } from '../../lib/canvas-project';
import { eventBool, eventDataRecord, eventString } from '../../lib/event-payload';
import { normalizeRepoPath } from '../../lib/repo';
import {
  CANVAS_EVENT_CHAT_SESSION_MOVED,
  CANVAS_EVENT_WORKSPACE_PROJECT_ADDED,
} from '../../types/canvas';

export interface ChatSessionMovedInfo {
  readonly boardId: string;
  readonly sessionId: string;
  readonly repoPath: string;
  readonly switchTo: boolean;
}

export interface WorkspaceLiveEventsOptions {
  readonly pushTab: (path: string) => void;
  readonly pushRecent: (path: string) => void;
  readonly refreshRepos: () => Promise<void>;
  readonly setCurrentRepo: (repo: string) => void;
  /** The chat session currently open in the chat viewer, used to follow moved chats. */
  readonly activeChatSessionId?: Accessor<string | null | undefined>;
  /** Restores the moved chat selection after a moved-session event switched the repo. */
  readonly onChatSessionMoved?: (info: ChatSessionMovedInfo) => void;
}

/**
 * Live workspace/chat control-plane events: a new project folder created anywhere adds
 * its workspace tab (and switches when asked), and a moved chat follows its session to the
 * target project's tab so the chat viewer keeps showing it.
 */
export function useWorkspaceLiveEvents(opts: WorkspaceLiveEventsOptions): void {
  createEffect(() => {
    const offs: (() => void)[] = [];
    try {
      offs.push(
        // oxlint-disable-next-line solid/reactivity -- Wails event callbacks run outside a tracking scope
        Events.On(CANVAS_EVENT_WORKSPACE_PROJECT_ADDED, (payload: unknown) => {
          const data = eventDataRecord(payload);
          const repo = normalizeRepoPath(
            eventString(data, 'repo_path') || eventString(data, 'path'),
          );
          if (repo === '') {
            return;
          }
          opts.pushTab(repo);
          opts.pushRecent(repo);
          void opts.refreshRepos();
          const title = eventString(data, 'title') || repoDisplayName(repo);
          toast.success(`Created project ${title}`);
          if (eventBool(data, 'switch_to')) {
            opts.setCurrentRepo(repo);
          }
        }),
      );
      offs.push(
        // oxlint-disable-next-line solid/reactivity -- Wails event callbacks run outside a tracking scope
        Events.On(CANVAS_EVENT_CHAT_SESSION_MOVED, (payload: unknown) => {
          const data = eventDataRecord(payload);
          const repo = normalizeRepoPath(eventString(data, 'repo_path'));
          if (repo === '') {
            return;
          }
          const sessionId = eventString(data, 'session_id');
          const boardId = eventString(data, 'board_id');
          const switchTo = eventBool(data, 'switch_to');
          const active = untrack(() => opts.activeChatSessionId?.() ?? null);
          const followsActive = sessionId !== '' && active === sessionId;
          opts.pushTab(repo);
          opts.pushRecent(repo);
          void opts.refreshRepos();
          const title =
            eventString(data, 'project_title') ||
            eventString(data, 'title') ||
            repoDisplayName(repo);
          toast.success(`Moved chat to ${title}`);
          if (switchTo || followsActive) {
            opts.setCurrentRepo(repo);
            opts.onChatSessionMoved?.({ boardId, sessionId, repoPath: repo, switchTo });
          }
        }),
      );
    } catch {
      /* vite dev: no Wails event bus */
    }
    onCleanup(() => {
      for (const off of offs) {
        try {
          off();
        } catch {
          /* already unsubscribed */
        }
      }
    });
  });
}
