import { Show, createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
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
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { FastTip } from '../../components/ui/action-tooltip';
import { api } from '../../lib/api';
import { cn } from '../../lib/utils';
import type { ShipCapabilities } from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';

export interface ChatShipMenuProps {
  readonly boardId: string | null;
  readonly sessionId: string | null;
  /** Home/Scratch boards have no repo: the menu degrades gracefully. */
  readonly homeMode?: boolean;
}

function emptyCapabilities(): ShipCapabilities {
  return {
    has_repo: false,
    has_worktree: false,
    gh_available: false,
    dirty: false,
    branch: '',
    base_branch: '',
    ahead_count: 0,
  };
}

/**
 * Ship dropdown (commit / push / PR / merge worktree) gated by live
 * `ShipCapabilities` and remote edit/git-write permissions.
 */
export function createChatShipMenu(props: ChatShipMenuProps) {
  const perms = useRemotePermissions();
  const [caps, setCaps] = createSignal<ShipCapabilities>(emptyCapabilities());
  const [commitOpen, setCommitOpen] = createSignal(false);
  const [prOpen, setPrOpen] = createSignal(false);
  const [message, setMessage] = createSignal('');
  const [stageAll, setStageAll] = createSignal(true);
  const [prTitle, setPrTitle] = createSignal('');
  const [prBody, setPrBody] = createSignal('');
  const [busy, setBusy] = createSignal(false);

  const ready = (): boolean =>
    props.homeMode !== true && (props.boardId ?? '') !== '' && (props.sessionId ?? '') !== '';
  const canEdit = (): boolean => perms.can(Capability.CapEdit);
  const canShip = (): boolean => perms.can(Capability.CapGitWrite);

  createEffect(() => {
    // Tracked so a thread switch re-reads ship capabilities (`ready()` reads board/session/home).
    if (!ready()) {
      setCaps(emptyCapabilities());
      return;
    }
    void api.getChatShipCapabilities(props.boardId ?? '', props.sessionId ?? '').then((res) => {
      if (res.isOk()) {
        setCaps(res.value);
      }
    });
  });

  const disabledReason = (): string | undefined => {
    if (props.homeMode === true || !caps().has_repo) {
      return 'Link a repository to this project first';
    }
    if (!ready()) {
      return 'Open a thread to ship its work';
    }
    return perms.deniedTitle(Capability.CapGitWrite);
  };

  const submitCommit = (): void => {
    const text = message().trim();
    if (text === '' || !ready() || busy()) {
      return;
    }
    setBusy(true);
    void api
      .shipChatCommit(props.boardId ?? '', props.sessionId ?? '', text, stageAll())
      .then((res) => {
        setBusy(false);
        if (res.isErr()) {
          toast.error(res.error.message || 'Ship commit failed');
          return;
        }
        setCommitOpen(false);
        setMessage('');
        toast.success(`Committed ${res.value.commit_sha.slice(0, 7)} on ${res.value.branch}`);
      });
  };

  const submitPush = (): void => {
    if (!ready() || busy()) {
      return;
    }
    setBusy(true);
    void api.shipChatPush(props.boardId ?? '', props.sessionId ?? '', true).then((res) => {
      setBusy(false);
      if (res.isErr()) {
        toast.error(res.error.message || 'Ship push failed');
        return;
      }
      toast.success(`Pushed ${res.value.pushed_branch}`);
    });
  };

  const submitPR = (): void => {
    const title = prTitle().trim();
    if (title === '' || !ready() || busy()) {
      return;
    }
    setBusy(true);
    void api
      .shipChatCreatePR({
        boardID: props.boardId ?? '',
        sessionID: props.sessionId ?? '',
        title,
        body: prBody().trim(),
        base: caps().base_branch,
        draft: false,
      })
      .then((res) => {
        setBusy(false);
        if (res.isErr()) {
          toast.error(res.error.message || 'Ship PR failed');
          return;
        }
        setPrOpen(false);
        setPrTitle('');
        setPrBody('');
        toast.success(`PR opened: ${res.value.url}`);
      });
  };

  const submitMerge = (): void => {
    if (!ready() || busy()) {
      return;
    }
    setBusy(true);
    void api.shipChatMergeWorktree(props.boardId ?? '', props.sessionId ?? '', true).then((res) => {
      setBusy(false);
      if (res.isErr()) {
        toast.error(res.error.message || 'Worktree merge failed');
        return;
      }
      toast.success(res.value.merged ? 'Worktree merged' : 'Nothing to merge');
    });
  };

  const items = (): JSX.Element => (
    <>
      <DropdownMenuItem
        iconClass="i-mdi-content-save-outline"
        disabled={!canEdit()}
        onSelect={() => setCommitOpen(true)}
      >
        Commit…
      </DropdownMenuItem>
      <DropdownMenuItem iconClass="i-mdi-cloud-upload-outline" onSelect={submitPush}>
        Push
      </DropdownMenuItem>
      <DropdownMenuItem
        iconClass="i-mdi-source-pull"
        disabled={!caps().gh_available}
        onSelect={() => setPrOpen(true)}
      >
        Create PR…
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem
        iconClass="i-mdi-source-merge"
        disabled={!caps().has_worktree || caps().dirty}
        onSelect={submitMerge}
      >
        Merge worktree
      </DropdownMenuItem>
    </>
  );
  return {
    toolbar: (): JSX.Element => (
      <DropdownMenuRoot placement="bottom-start">
        <FastTip label={disabledReason() ?? 'Ship thread work'} triggerClass="inline-flex shrink-0">
          <DropdownMenuTrigger
            aria-label="Ship thread work"
            disabled={!ready() || !caps().has_repo || !canShip()}
            class={cn(
              'flex h-7 cursor-pointer items-center gap-1 rounded-control border border-line-subtle bg-panel/60 px-2 text-meta font-medium text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
            )}
          >
            <span class="i-mdi-upload-outline size-3.5 shrink-0" aria-hidden="true" />
            <span>Ship</span>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </DropdownMenuTrigger>
        </FastTip>
        <DropdownMenuContent class="min-w-52" aria-label="Ship thread work">
          {items()}
        </DropdownMenuContent>
      </DropdownMenuRoot>
    ),
    submenu: (): JSX.Element => (
      <DropdownMenuSub>
        <DropdownMenuSubTrigger disabled={!ready() || !caps().has_repo || !canShip()}>
          Ship thread work
        </DropdownMenuSubTrigger>
        <DropdownMenuSubContent class="min-w-52">{items()}</DropdownMenuSubContent>
      </DropdownMenuSub>
    ),
    dialogs: (): JSX.Element => (
      <>
        <Dialog open={commitOpen()} onOpenChange={setCommitOpen}>
          <DialogContent size="sm">
            <DialogHeader>
              <DialogTitle>Commit thread work</DialogTitle>
            </DialogHeader>
            <DialogBody class="flex flex-col gap-3">
              <FormField label="Message">
                <Textarea
                  rows={3}
                  value={message()}
                  placeholder="Summarize the thread's changes"
                  onInput={(event) => setMessage(event.currentTarget.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
                      event.preventDefault();
                      submitCommit();
                    }
                  }}
                />
              </FormField>
              <Checkbox
                checked={stageAll()}
                onChange={setStageAll}
                label="Stage all tracked changes"
              />
            </DialogBody>
            <DialogFooter>
              <Button variant="ghost" size="sm" onClick={() => setCommitOpen(false)}>
                Cancel
              </Button>
              <Button
                variant="primary"
                size="sm"
                disabled={message().trim() === '' || busy()}
                onClick={submitCommit}
              >
                Commit
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <Dialog open={prOpen()} onOpenChange={setPrOpen}>
          <DialogContent size="sm">
            <DialogHeader>
              <DialogTitle>Create pull request</DialogTitle>
            </DialogHeader>
            <DialogBody class="flex flex-col gap-3">
              <Show when={!caps().gh_available}>
                <p class="rounded-control border border-warning/30 bg-warning-bg px-2 py-1 text-meta text-warning">
                  The `gh` CLI is unavailable or unauthenticated, so opening a PR may fail.
                </p>
              </Show>
              <FormField label="Title">
                <Input
                  value={prTitle()}
                  placeholder="Ship thread work"
                  onInput={(event) => setPrTitle(event.currentTarget.value)}
                />
              </FormField>
              <FormField label="Body">
                <Textarea
                  rows={3}
                  value={prBody()}
                  placeholder="What changed and why"
                  onInput={(event) => setPrBody(event.currentTarget.value)}
                />
              </FormField>
            </DialogBody>
            <DialogFooter>
              <Button variant="ghost" size="sm" onClick={() => setPrOpen(false)}>
                Cancel
              </Button>
              <Button
                variant="primary"
                size="sm"
                disabled={prTitle().trim() === '' || busy()}
                onClick={submitPR}
              >
                Create PR
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </>
    ),
  };
}

export function ChatShipMenu(props: ChatShipMenuProps): JSX.Element {
  const menu = createChatShipMenu(props);
  return (
    <>
      {menu.toolbar()}
      {menu.dialogs()}
    </>
  );
}
