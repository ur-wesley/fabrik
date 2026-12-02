import { createSignal, For, Show, type JSX } from 'solid-js';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { Checkbox } from '../../../components/ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../../components/ui/dialog';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../../../components/ui/dropdown-menu';
import { FormField } from '../../../components/ui/form-field';
import { IconButton } from '../../../components/ui/icon-button';
import { Input } from '../../../components/ui/input';
import { Spinner } from '../../../components/ui/spinner';
import type { GitWorkbench } from './use-git-workbench';
import { useRemotePermissions } from '../../environments/use-remote-permissions';
import { Capability } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface OverviewGitSyncBarProps {
  readonly wb: GitWorkbench;
}

const MENU_LIST_CLASS = 'max-h-80 overflow-y-auto';

/** Branch picker, ahead/behind counters and fetch / pull / push actions. */
export function OverviewGitSyncBar(props: OverviewGitSyncBarProps): JSX.Element {
  const perms = useRemotePermissions();
  const [createOpen, setCreateOpen] = createSignal(false);
  const [newName, setNewName] = createSignal('');
  const [startPoint, setStartPoint] = createSignal('');
  const [checkoutNew, setCheckoutNew] = createSignal(true);

  const st = () => props.wb.status();
  const disabled = () => props.wb.busy() !== null || st() === null;
  const branchLabel = (): string => {
    const s = st();
    if (s === null) {
      return '…';
    }
    if (s.detached) {
      return `detached @ ${s.head_sha.slice(0, 7)}`;
    }
    return s.branch === '' ? '(no branch)' : s.branch;
  };
  const localOthers = () => (props.wb.branches()?.local ?? []).filter((b) => !b.current);
  const remoteBranches = () => props.wb.branches()?.remote ?? [];
  const hasRemote = () => props.wb.remotes().length > 0;

  const openCreate = (): void => {
    setNewName('');
    setStartPoint('');
    setCheckoutNew(true);
    setCreateOpen(true);
  };

  const submitCreate = async (): Promise<void> => {
    const name = newName().trim();
    if (name === '') {
      return;
    }
    const ok = await props.wb.createBranch(name, startPoint().trim(), checkoutNew());
    if (ok) {
      setCreateOpen(false);
    }
  };

  return (
    <div
      role="group"
      aria-label="Git sync bar"
      class="flex min-h-10 shrink-0 flex-wrap items-center gap-2 border-b border-line bg-panel/30 px-4 py-1.5 sm:px-6"
    >
      <DropdownMenuRoot placement="bottom-start">
        <DropdownMenuTrigger
          as={Button}
          variant="secondary"
          size="sm"
          disabled={disabled() || !perms.can(Capability.CapGitWrite)}
          title={perms.deniedTitle(Capability.CapGitWrite)}
          aria-label="Branch"
          data-testid="git-branch-trigger"
        >
          <span class="i-mdi-source-branch size-4 shrink-0" aria-hidden="true" />
          <span class="max-w-60 truncate">{branchLabel()}</span>
          <span class="i-mdi-chevron-down size-4 shrink-0 text-muted" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent class={MENU_LIST_CLASS}>
          <DropdownMenuItem iconClass="i-mdi-plus" onSelect={openCreate}>
            New branch…
          </DropdownMenuItem>
          <Show when={localOthers().length > 0}>
            <DropdownMenuSeparator />
            <For each={localOthers()}>
              {(b) => (
                <DropdownMenuItem
                  iconClass="i-mdi-source-branch"
                  textValue={b.name}
                  onSelect={() => void props.wb.switchBranch(b.name)}
                >
                  <span class="truncate">{b.name}</span>
                </DropdownMenuItem>
              )}
            </For>
          </Show>
          <Show when={remoteBranches().length > 0}>
            <DropdownMenuSeparator />
            <DropdownMenuSub>
              <DropdownMenuSubTrigger iconClass="i-mdi-cloud-outline">
                Remote branches
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent class={MENU_LIST_CLASS}>
                <For each={remoteBranches()}>
                  {(b) => (
                    <DropdownMenuItem
                      iconClass="i-mdi-source-branch"
                      textValue={b.name}
                      onSelect={() => void props.wb.switchBranch(b.name)}
                    >
                      <span class="truncate">{b.name}</span>
                    </DropdownMenuItem>
                  )}
                </For>
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          </Show>
          <Show when={localOthers().length > 0}>
            <DropdownMenuSub>
              <DropdownMenuSubTrigger iconClass="i-mdi-delete-outline">
                Delete branch
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent class={MENU_LIST_CLASS}>
                <For each={localOthers()}>
                  {(b) => (
                    <DropdownMenuItem
                      variant="destructive"
                      textValue={b.name}
                      onSelect={() => props.wb.deleteBranch(b.name)}
                    >
                      <span class="truncate">{b.name}</span>
                    </DropdownMenuItem>
                  )}
                </For>
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          </Show>
        </DropdownMenuContent>
      </DropdownMenuRoot>

      <Show when={st()}>
        {(s) => (
          <div class="flex min-w-0 items-center gap-1.5 text-meta text-muted">
            <Show
              when={s().upstream !== ''}
              fallback={<span data-testid="git-no-upstream">no upstream</span>}
            >
              <span class="i-mdi-arrow-right size-3.5" aria-hidden="true" />
              <span class="truncate">{s().upstream}</span>
              <Badge variant={s().ahead > 0 ? 'info' : 'neutral'} title="Commits to push">
                ↑{s().ahead}
              </Badge>
              <Badge variant={s().behind > 0 ? 'warning' : 'neutral'} title="Commits to pull">
                ↓{s().behind}
              </Badge>
            </Show>
          </div>
        )}
      </Show>

      <div class="ml-auto flex items-center gap-1.5">
        <Show when={props.wb.busy()}>
          {(label) => (
            <span class="flex items-center gap-1.5 text-meta text-muted" aria-live="polite">
              <Spinner size="xs" />
              {label()}…
            </span>
          )}
        </Show>
        <Button
          variant="ghost"
          size="sm"
          disabled={disabled() || !hasRemote()}
          onClick={() => void props.wb.fetch()}
        >
          <span class="i-mdi-cloud-sync-outline size-4" aria-hidden="true" />
          Fetch
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={disabled() || (st()?.upstream ?? '') === ''}
          onClick={() => void props.wb.pull()}
        >
          <span class="i-mdi-arrow-down size-4" aria-hidden="true" />
          Pull
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={
            disabled() ||
            !hasRemote() ||
            (st()?.detached ?? true) ||
            !perms.can(Capability.CapGitWrite)
          }
          title={perms.deniedTitle(Capability.CapGitWrite)}
          onClick={() => void props.wb.push()}
        >
          <span class="i-mdi-arrow-up size-4" aria-hidden="true" />
          {(st()?.upstream ?? '') === '' ? 'Publish' : 'Push'}
        </Button>
        <DropdownMenuRoot placement="bottom-end">
          <DropdownMenuTrigger
            as={IconButton}
            icon="i-mdi-dots-horizontal"
            label="More git actions"
            disabled={disabled()}
          />
          <DropdownMenuContent>
            <DropdownMenuItem
              iconClass="i-mdi-arrow-up-bold"
              variant="destructive"
              disabled={
                !hasRemote() || (st()?.detached ?? true) || !perms.can(Capability.CapGitWrite)
              }
              onSelect={() => props.wb.forcePush()}
            >
              Force push (with lease)…
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>
        <IconButton
          icon="i-mdi-refresh"
          label="Refresh git status"
          disabled={props.wb.busy() !== null}
          onClick={() => void props.wb.refresh()}
        />
      </div>

      <Dialog open={createOpen()} onOpenChange={setCreateOpen}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>New branch</DialogTitle>
          </DialogHeader>
          <DialogBody class="flex flex-col gap-3">
            <FormField label="Name">
              <Input
                value={newName()}
                placeholder="feature/my-change"
                onInput={(e) => setNewName(e.currentTarget.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void submitCreate();
                  }
                }}
              />
            </FormField>
            <FormField label="Start point" helper="Branch, tag or commit. Empty = current HEAD.">
              <Input
                value={startPoint()}
                placeholder="HEAD"
                onInput={(e) => setStartPoint(e.currentTarget.value)}
              />
            </FormField>
            <Checkbox
              checked={checkoutNew()}
              onChange={setCheckoutNew}
              label="Switch to the new branch"
            />
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" size="sm" onClick={() => setCreateOpen(false)}>
              Cancel
            </Button>
            <Button
              variant="primary"
              size="sm"
              disabled={newName().trim() === '' || props.wb.busy() !== null}
              onClick={() => void submitCreate()}
            >
              Create branch
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
