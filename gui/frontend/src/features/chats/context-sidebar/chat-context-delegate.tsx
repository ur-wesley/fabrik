import { Events } from '@wailsio/runtime';
import {
  For,
  Show,
  createEffect,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { ActionTipButton } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { StatusDot } from '../../../components/ui/status-dot';
import { api } from '../../../lib/api';
import { isPlainRecord } from '../../../lib/record-utils';
import { runStatusTone, toneBadgeVariant } from '../../../lib/status-tone';
import { useRemotePermissions } from '../../environments/use-remote-permissions';
import { CANVAS_EVENT_DELEGATE_UPDATED } from '../../../types/canvas';
import type { DelegatedTask } from '../../../types/canvas/control-plane';

export interface ChatContextDelegateProps {
  readonly boardId: string;
  readonly task: DelegatedTask;
  readonly busy?: boolean;
  readonly onClose: () => void;
  readonly onCancelled?: (taskId: string) => void;
}

export interface DelegateTranscriptLine {
  readonly role: string;
  readonly body: string;
}

function isRunningStatus(status: string): boolean {
  return status.trim().toLowerCase() === 'running';
}

function providerLabel(task: DelegatedTask): string {
  const provider = task.provider.trim();
  const model = task.model.trim();
  if (provider === '' && model === '') {
    return 'subagent';
  }
  return model !== '' ? `${provider} · ${model}` : provider;
}

/** Task id from a `canvas-delegate-updated` envelope; undefined when it is not one. */
function parseDelegateTaskId(raw: unknown): string | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const taskId: unknown = raw['task_id'];
  return typeof taskId === 'string' && taskId !== '' ? taskId : undefined;
}

/**
 * Compact workbench inspector for one delegated subagent task opened as a
 * closeable peer tab: status, isolation, summary and a bounded child
 * transcript with Cancel / Close controls.
 */
export function ChatContextDelegate(props: ChatContextDelegateProps): JSX.Element {
  const [local] = splitProps(props, ['boardId', 'task', 'busy', 'onClose', 'onCancelled']);
  const perms = useRemotePermissions();
  const canRun = (): boolean => perms.can(Capability.CapRun);

  const [summary, setSummary] = createSignal(untrack(() => (local.task.summary ?? '').trim()));
  const [status, setStatus] = createSignal(untrack(() => local.task.status));
  const [messages, setMessages] = createSignal<readonly DelegateTranscriptLine[]>([]);
  const [cancelling, setCancelling] = createSignal(false);

  const reload = async (bid: string, tid: string): Promise<void> => {
    if (bid === '' || tid === '') {
      return;
    }
    const [taskRes, transcriptRes] = await Promise.all([
      api.getChatDelegate(bid, tid),
      api.readChatDelegateTranscript(bid, tid, 50),
    ]);
    if (taskRes.isOk()) {
      setStatus(taskRes.value.status);
      setSummary((taskRes.value.summary ?? '').trim());
    }
    if (transcriptRes.isOk()) {
      if ((transcriptRes.value.summary ?? '').trim() !== '') {
        setSummary(transcriptRes.value.summary.trim());
      }
      setMessages(
        (transcriptRes.value.messages ?? []).map((message) => ({
          role: message.role,
          body: message.body,
        })),
      );
    }
  };

  createEffect(() => {
    const bid = local.boardId;
    const tid = local.task.id;
    if (bid.trim() === '' || tid === '') {
      return;
    }
    untrack(() => {
      void reload(bid, tid);
    });
  });

  createEffect(() => {
    const bid = local.boardId;
    const tid = local.task.id;
    if (tid === '') {
      return;
    }
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_DELEGATE_UPDATED, (payload) => {
        const updatedId = parseDelegateTaskId(payload.data);
        if (updatedId !== undefined && updatedId !== tid) {
          return;
        }
        void reload(bid, tid);
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        off?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  const handleCancel = (): void => {
    const bid = local.boardId;
    const tid = local.task.id;
    const notify = local.onCancelled;
    if (!isRunningStatus(status()) || cancelling() || !canRun()) {
      return;
    }
    setCancelling(true);
    void api.cancelChatDelegate(bid, tid).then((res) => {
      setCancelling(false);
      if (!res.isOk()) {
        toast.error(`Cancel failed: ${res.error.message}`);
        return;
      }
      notify?.(tid);
      void reload(bid, tid);
    });
  };

  const isolated = (): boolean => local.task.isolation.trim().toLowerCase() === 'worktree';
  const activity = (): string => {
    if (summary() !== '') {
      return summary();
    }
    const error = (local.task.error_text ?? '').trim();
    return error !== '' ? error : 'No activity yet.';
  };

  return (
    <section aria-label={`Delegated task ${local.task.agent}`} class="flex flex-col gap-2">
      <div class="flex items-center gap-1.5">
        <StatusDot tone={runStatusTone(status())} pulse={isRunningStatus(status())} />
        <span class="min-w-0 flex-1 truncate text-body-strong text-fg">{local.task.agent}</span>
        <Badge variant={toneBadgeVariant(runStatusTone(status()))} class="shrink-0">
          {status()}
        </Badge>
        <Show when={isRunningStatus(status())}>
          <ActionTipButton
            label={
              canRun()
                ? 'Cancel delegated task'
                : (perms.deniedTitle(Capability.CapRun) ?? 'Cancel delegated task')
            }
            ariaLabel={`Cancel delegated task ${local.task.agent}`}
            disabled={local.busy === true || cancelling() || !canRun()}
            onClick={handleCancel}
          >
            <span class="i-mdi-close size-3.5" aria-hidden="true" />
          </ActionTipButton>
        </Show>
        <ActionTipButton
          label="Close delegate tab"
          ariaLabel={`Close delegate tab ${local.task.agent}`}
          onClick={() => local.onClose()}
        >
          <span class="i-mdi-close-box-outline size-3.5" aria-hidden="true" />
        </ActionTipButton>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <Badge variant="neutral" class="shrink-0">
          {providerLabel(local.task)}
        </Badge>
        <Badge variant={isolated() ? 'purple' : 'neutral'} class="shrink-0">
          {isolated() ? 'Worktree' : 'Shared'}
        </Badge>
      </div>

      <p class="rounded-card border border-card-line bg-card px-2.5 py-2 text-body text-fg">
        {activity()}
      </p>

      <Show
        when={messages().length > 0}
        fallback={<p class="px-1 text-meta text-muted">No child transcript yet.</p>}
      >
        <ul aria-label="Delegate transcript" class="flex max-h-72 flex-col gap-1 overflow-y-auto">
          <For each={messages()}>
            {(message) => (
              <li class="rounded-card border border-card-line bg-card px-2 py-1.5">
                <p class="text-code capitalize text-muted">{message.role}</p>
                <p class="whitespace-pre-wrap break-words text-body text-fg">{message.body}</p>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </section>
  );
}
