import { Show, createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Badge } from '../../components/ui/badge';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSub,
  DropdownMenuSubTrigger,
  DropdownMenuSubContent,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
import type { ThreadWorktreeStatus } from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';

export interface ChatWorktreeMenuProps {
  readonly boardId: string | null;
  readonly sessionId: string | null;
  /** Home/Scratch boards have no repo: the chip degrades gracefully. */
  readonly homeMode?: boolean;
}

/** Shortens a branch like `fabrik/chat-my-change-a1b2` to `my-change`. */
export function shortWorktreeBranch(branch: string): string {
  const trimmed = branch.trim();
  const withoutPrefix = trimmed.startsWith('fabrik/chat-')
    ? trimmed.slice('fabrik/chat-'.length)
    : trimmed;
  const withoutHash = withoutPrefix.replace(/-[0-9a-f]{4}$/iu, '');
  return withoutHash === '' ? trimmed : withoutHash;
}

/**
 * Worktree / branch chip with isolated-worktree actions. Disabled gracefully on
 * Home/Scratch boards (no repo) or without remote edit permission.
 */
export function createChatWorktreeMenu(props: ChatWorktreeMenuProps) {
  const perms = useRemotePermissions();
  const [status, setStatus] = createSignal<ThreadWorktreeStatus | null>(null);
  const [confirmRemove, setConfirmRemove] = createSignal(false);

  const ready = (): boolean =>
    props.homeMode !== true && (props.boardId ?? '') !== '' && (props.sessionId ?? '') !== '';
  const canEdit = (): boolean => perms.can(Capability.CapEdit);
  const canMerge = (): boolean => perms.can(Capability.CapGitWrite);

  let refreshSeq = 0;

  const refresh = (): void => {
    const seq = ++refreshSeq;
    if (!ready()) {
      setStatus(null);
      return;
    }
    void api.getChatWorktreeStatus(props.boardId ?? '', props.sessionId ?? '').then((res) => {
      if (seq !== refreshSeq) {
        return;
      }
      if (res.isErr()) {
        setStatus(null);
        return;
      }
      setStatus(res.value);
    });
  };

  createEffect(() => {
    // Tracked so a thread switch re-reads the worktree state (`refresh` reads board/session/home).
    refresh();
  });

  const isolated = (): boolean => (status()?.path ?? '') !== '';
  const branch = (): string => status()?.branch ?? '';
  const dirty = (): boolean => status()?.dirty === true;
  const ahead = (): number => status()?.ahead_count ?? 0;

  const disabledReason = (): string | undefined => {
    if (props.homeMode === true) {
      return 'Link a repository to this project first';
    }
    if (!ready()) {
      return 'Open a thread to manage its worktree';
    }
    return perms.deniedTitle(Capability.CapEdit);
  };

  const createWorktree = (): void => {
    if (!ready()) {
      return;
    }
    void api
      .createChatWorktree(props.boardId ?? '', props.sessionId ?? '', 'thread')
      .then((res) => {
        if (res.isErr()) {
          toast.error(res.error.message || 'Worktree create failed');
          return;
        }
        toast.success(`Worktree ready on ${res.value.branch}`);
        refresh();
      });
  };

  const mergeWorktree = (): void => {
    if (!ready()) {
      return;
    }
    void api
      .shipChatMergeWorktree(props.boardId ?? '', props.sessionId ?? '', false)
      .then((res) => {
        if (res.isErr()) {
          toast.error(res.error.message || 'Worktree merge failed');
          return;
        }
        toast.success(res.value.merged ? 'Worktree merged' : 'Nothing to merge');
        refresh();
      });
  };

  const removeWorktree = (): void => {
    if (!ready()) {
      return;
    }
    if (!confirmRemove()) {
      setConfirmRemove(true);
      return;
    }
    setConfirmRemove(false);
    void api.removeChatWorktree(props.boardId ?? '', props.sessionId ?? '', false).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message || 'Worktree remove failed');
        return;
      }
      toast.success('Worktree removed');
      refresh();
    });
  };

  const items = (): JSX.Element => (
    <>
      <DropdownMenuItem iconClass="i-mdi-source-branch-plus" onSelect={createWorktree}>
        New isolated worktree
      </DropdownMenuItem>
      <DropdownMenuItem
        iconClass="i-mdi-source-merge"
        disabled={!isolated() || dirty() || !canMerge()}
        onSelect={mergeWorktree}
      >
        {status()?.base_branch !== '' ? `Merge into ${status()?.base_branch}` : 'Merge worktree'}
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem
        variant="destructive"
        iconClass="i-mdi-source-branch-remove"
        disabled={!isolated()}
        closeOnSelect={false}
        onSelect={removeWorktree}
      >
        {confirmRemove() ? 'Click again to confirm remove' : 'Remove worktree'}
      </DropdownMenuItem>
    </>
  );
  return {
    toolbar: (): JSX.Element => (
      <DropdownMenuRoot
        placement="bottom-start"
        onOpenChange={(open) => {
          if (!open) {
            setConfirmRemove(false);
          }
        }}
      >
        <FastTip
          label={
            disabledReason() ?? (isolated() ? `Isolated worktree · ${branch()}` : 'Thread worktree')
          }
          triggerClass="inline-flex shrink-0"
        >
          <DropdownMenuTrigger
            aria-label="Thread worktree actions"
            disabled={!ready() || !canEdit()}
            class={cn(
              'flex h-7 max-w-52 cursor-pointer items-center gap-1.5 rounded-control border border-line-subtle bg-panel/60 px-2 text-meta font-medium text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
            )}
          >
            <span class="i-mdi-source-branch size-3.5 shrink-0" aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate text-code">
              {branch() !== '' ? shortWorktreeBranch(branch()) : 'Worktree'}
            </span>
            <Show when={isolated()}>
              <Badge variant="info" dot={false} class="shrink-0">
                isolated
              </Badge>
            </Show>
            <Show when={dirty()}>
              <span
                class="size-1.5 shrink-0 rounded-pill bg-warning"
                aria-label="Uncommitted changes"
                role="img"
              />
            </Show>
            <Show when={ahead() > 0}>
              <span class="shrink-0 tabular-nums text-muted">+{ahead()}</span>
            </Show>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </DropdownMenuTrigger>
        </FastTip>
        <DropdownMenuContent class="min-w-56" aria-label="Thread worktree">
          {items()}
        </DropdownMenuContent>
      </DropdownMenuRoot>
    ),
    submenu: (): JSX.Element => (
      <DropdownMenuSub
        onOpenChange={(open) => {
          if (!open) setConfirmRemove(false);
        }}
      >
        <DropdownMenuSubTrigger disabled={!ready() || !canEdit()}>
          Worktree{' '}
          <Show when={branch() !== ''}>
            <span class="max-w-32 truncate">{shortWorktreeBranch(branch())}</span>
          </Show>
        </DropdownMenuSubTrigger>
        <DropdownMenuSubContent class="min-w-52">{items()}</DropdownMenuSubContent>
      </DropdownMenuSub>
    ),
  };
}

export function ChatWorktreeMenu(props: ChatWorktreeMenuProps): JSX.Element {
  const menu = createChatWorktreeMenu(props);
  return <> {menu.toolbar()}</>;
}
