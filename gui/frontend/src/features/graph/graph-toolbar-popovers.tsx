import { createSignal, For, Show, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import { LOOP_CARD_TYPES, type CanvasBranch, type CanvasThought } from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

function branchLabel(branch: CanvasBranch): string {
  return branch.name !== '' ? branch.name : branch.id;
}

function isMainBranch(branch: CanvasBranch): boolean {
  return branch.name.toLowerCase() === 'main';
}

export interface NodeTypesPopoverProps {
  readonly filters: ReadonlySet<string>;
  readonly triggerClass: string;
  readonly popoverClass: string;
  readonly onToggleFilter: (kind: string) => void;
  readonly onClearFilters: () => void;
}

export function NodeTypesPopover(props: NodeTypesPopoverProps): JSX.Element {
  const totalCount = LOOP_CARD_TYPES.length;
  const hiddenCount = (): number => props.filters.size;
  const visibleCount = (): number => totalCount - hiddenCount();

  return (
    <FastTip label="Filter node types">
      <PopoverRoot>
        <PopoverTrigger
          class={cn(props.triggerClass, hiddenCount() > 0 ? 'text-accent-text' : undefined)}
          aria-label="Filter node types"
        >
          <span class="i-mdi-filter-variant size-4" aria-hidden="true" />
          Types
          <Show when={hiddenCount() > 0}>
            <span class="rounded-pill bg-accent-bg px-1.5 py-0.5 text-dense font-medium text-accent-text">
              {hiddenCount()} hidden
            </span>
          </Show>
          <Show when={hiddenCount() === 0}>
            <span class="rounded-pill bg-panel px-1.5 py-0.5 text-dense text-muted">
              {visibleCount()}/{totalCount}
            </span>
          </Show>
        </PopoverTrigger>
        <PopoverContent class={props.popoverClass}>
          <PopoverHeader
            title="Node types"
            description="Toggle which card kinds stay visible on the canvas."
          />
          <div class="flex flex-wrap gap-1.5">
            <For each={LOOP_CARD_TYPES}>
              {(kind) => (
                <FastTip label={`Toggle ${kind} visibility`}>
                  <Button
                    variant={!props.filters.has(kind) ? 'secondary' : 'outline'}
                    size="sm"
                    onClick={() => props.onToggleFilter(kind)}
                    aria-pressed={!props.filters.has(kind)}
                    class="h-6 rounded-pill px-2 text-dense capitalize"
                  >
                    {kind}
                  </Button>
                </FastTip>
              )}
            </For>
          </div>
          <PopoverFooter class="flex-col items-stretch">
            <FastTip label="Show all" triggerClass="w-full">
              <Button
                variant="outline"
                size="sm"
                onClick={props.onClearFilters}
                class="h-8 w-full px-3"
              >
                Show all
              </Button>
            </FastTip>
          </PopoverFooter>
        </PopoverContent>
      </PopoverRoot>
    </FastTip>
  );
}

export interface BranchesPopoverProps {
  readonly branches: readonly CanvasBranch[];
  readonly activeBranchId: string | null;
  readonly triggerClass: string;
  readonly popoverClass: string;
  readonly onSelectBranch: (id: string | null) => void;
  readonly onCreateBranch: (name: string) => void;
  readonly onDeleteBranch: (id: string) => void;
  readonly onMergeBranch: (id: string) => void;
}

export function BranchesPopover(props: BranchesPopoverProps): JSX.Element {
  const perms = useRemotePermissions();
  const [branchName, setBranchName] = createSignal('');
  const deleteBranchGate = createConfirmGatePreset({
    id: 'graph-toolbar-delete-branch',
    timeoutMs: 3000,
    onConfirm: (id: string) => {
      props.onDeleteBranch(id);
    },
  });
  const confirmDeleteId = (): string | null => deleteBranchGate.armedKey();
  const branchCount = (): number => props.branches.length;
  const activeLabel = (): string => {
    const id = props.activeBranchId;
    if (id === null) {
      return 'All';
    }
    const found = props.branches.find((item) => item.id === id);
    return found === undefined ? 'All' : branchLabel(found);
  };
  const canDeleteBranch = (branch: CanvasBranch): boolean =>
    branchCount() > 1 && !isMainBranch(branch);
  const submitBranch = (): void => {
    const name = branchName().trim();
    if (name === '') {
      return;
    }
    props.onCreateBranch(name);
    setBranchName('');
  };

  return (
    <FastTip label="Filter by branch">
      <PopoverRoot>
        <PopoverTrigger class={props.triggerClass} aria-label="Branch filter">
          <span class="i-mdi-source-branch size-4" aria-hidden="true" />
          {activeLabel()}
          <Show when={branchCount() > 0}>
            <span class="rounded-pill bg-panel px-1.5 py-0.5 text-dense text-muted">
              {branchCount()}
            </span>
          </Show>
        </PopoverTrigger>
        <PopoverContent class={props.popoverClass}>
          <PopoverHeader title="Branches" description="Filter canvas by solution branch." />
          <div class="mt-3 flex flex-col gap-1.5">
            <FastTip label="Show all branches" triggerClass="w-full">
              <Button
                variant={props.activeBranchId === null ? 'secondary' : 'outline'}
                size="sm"
                onClick={() => props.onSelectBranch(null)}
                aria-pressed={props.activeBranchId === null}
                class="h-8 w-full justify-between px-2"
              >
                <span>All branches</span>
                <span class="i-mdi-check size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <For each={props.branches}>
              {(branch) => (
                <div class="flex items-center gap-1 rounded-control border border-card-line bg-card px-1.5 py-1">
                  <FastTip label={branchLabel(branch)} triggerClass="min-w-0 flex-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => props.onSelectBranch(branch.id)}
                      aria-pressed={props.activeBranchId === branch.id}
                      class="h-auto min-w-0 flex-1 justify-start truncate rounded-control px-1 py-1 text-left text-body"
                    >
                      {branchLabel(branch)}
                    </Button>
                  </FastTip>
                  <Show when={props.activeBranchId === branch.id}>
                    <span
                      class="i-mdi-check size-3.5 shrink-0 text-accent-text"
                      aria-hidden="true"
                    />
                  </Show>
                  <FastTip label="Merge branch">
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={() => props.onMergeBranch(branch.id)}
                      aria-label={`Merge branch ${branchLabel(branch)}`}
                      class="size-7 shrink-0"
                    >
                      <span class="i-mdi-call-merge size-3.5" aria-hidden="true" />
                    </Button>
                  </FastTip>
                  <FastTip
                    label={
                      canDeleteBranch(branch)
                        ? 'Delete branch'
                        : 'Cannot delete main or last branch'
                    }
                    disabled={!canDeleteBranch(branch)}
                  >
                    <Button
                      variant={confirmDeleteId() === branch.id ? 'danger' : 'outline'}
                      size="sm"
                      onClick={() => deleteBranchGate.trigger(branch.id)}
                      disabled={!canDeleteBranch(branch) || !perms.can(Capability.CapEdit)}
                      title={perms.deniedTitle(Capability.CapEdit)}
                      aria-label={
                        confirmDeleteId() === branch.id
                          ? 'Confirm delete branch'
                          : `Delete branch ${branchLabel(branch)}`
                      }
                      class="h-7 shrink-0 gap-1 px-1.5 text-body"
                    >
                      <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
                      {confirmDeleteId() === branch.id ? 'Sure?' : ''}
                    </Button>
                  </FastTip>
                </div>
              )}
            </For>
          </div>
          <form
            class="mt-3 flex gap-1.5 border-t border-line pt-3"
            onSubmit={(event: SubmitEvent) => {
              event.preventDefault();
              submitBranch();
            }}
          >
            <Input
              type="text"
              value={branchName()}
              onInput={(event) => setBranchName(event.currentTarget.value)}
              placeholder="New branch name"
              aria-label="New branch name"
              class="h-8 text-body"
            />
            <FastTip label="Add branch">
              <Button
                variant="primary"
                size="sm"
                type="submit"
                disabled={!perms.can(Capability.CapEdit)}
                title={perms.deniedTitle(Capability.CapEdit)}
                class="h-8 shrink-0 px-2.5"
              >
                Add
              </Button>
            </FastTip>
          </form>
        </PopoverContent>
      </PopoverRoot>
    </FastTip>
  );
}

export interface ArchivedNodesPopoverProps {
  readonly archivedThoughts: readonly CanvasThought[];
  readonly triggerClass: string;
  readonly popoverClass: string;
  readonly onRestoreThought: (id: string, includeSubtree: boolean) => void;
  readonly onDeleteArchivedThought?: (id: string) => void;
}

export function ArchivedNodesPopover(props: ArchivedNodesPopoverProps): JSX.Element {
  const purgeGate = createConfirmGatePreset({
    id: 'graph-toolbar-purge-node',
    timeoutMs: 3000,
    onConfirm: (id: string) => {
      props.onDeleteArchivedThought?.(id);
    },
  });
  const confirmPurgeId = (): string | null => purgeGate.armedKey();
  const archivedCount = (): number => props.archivedThoughts.length;

  return (
    <FastTip label="Archived nodes">
      <PopoverRoot>
        <PopoverTrigger class={props.triggerClass} aria-label="Archived nodes">
          <span class="i-mdi-archive-outline size-4" aria-hidden="true" />
          Archived
          <span class="tnum rounded-pill bg-panel px-1.5 py-0.5 text-dense text-muted">
            {archivedCount()}
          </span>
        </PopoverTrigger>
        <PopoverContent size="lg" class={cn(props.popoverClass, 'w-96 max-w-[min(24rem,92vw)]')}>
          <PopoverHeader
            title={`Archived Nodes (${archivedCount()})`}
            description="Restore a node or subtree back onto the canvas, or delete it permanently."
          />
          <PopoverBody class="max-h-72 pr-0.5">
            <For each={props.archivedThoughts}>
              {(item) => (
                <div class="flex items-center gap-1.5 rounded-control border border-card-line bg-card px-2 py-1.5">
                  <div class="min-w-0 flex-1">
                    <TruncateTooltip
                      title={item.title !== '' ? item.title : item.id}
                      triggerClass="block truncate"
                    >
                      <span class="block truncate text-body-strong text-fg">
                        {item.title !== '' ? item.title : item.id}
                      </span>
                    </TruncateTooltip>
                    <TruncateTooltip
                      title={
                        item.issue_id !== null && item.issue_id !== ''
                          ? `${item.kind} · ${item.issue_id}`
                          : item.kind
                      }
                      triggerClass="block truncate"
                    >
                      <span class="block truncate text-meta capitalize">
                        {item.kind}
                        {item.issue_id !== null && item.issue_id !== ''
                          ? ` · ${item.issue_id}`
                          : ''}
                      </span>
                    </TruncateTooltip>
                  </div>
                  <FastTip label="Restore this node">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => props.onRestoreThought(item.id, false)}
                      class="h-7 shrink-0 px-2 text-body"
                    >
                      Restore
                    </Button>
                  </FastTip>
                  <FastTip label="Restore this node and downstream tree">
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => props.onRestoreThought(item.id, true)}
                      class="h-7 shrink-0 px-2 text-body"
                    >
                      Tree
                    </Button>
                  </FastTip>
                  <Show when={props.onDeleteArchivedThought !== undefined}>
                    <FastTip
                      label={
                        confirmPurgeId() === item.id
                          ? 'Click again to delete permanently'
                          : 'Delete permanently'
                      }
                    >
                      <Button
                        variant={confirmPurgeId() === item.id ? 'danger' : 'ghost'}
                        size="icon"
                        onClick={() => {
                          purgeGate.trigger(item.id);
                        }}
                        aria-label={
                          confirmPurgeId() === item.id
                            ? 'Confirm permanent delete'
                            : `Delete archived node ${item.title || item.id}`
                        }
                        class="size-7 shrink-0"
                      >
                        <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
                      </Button>
                    </FastTip>
                  </Show>
                </div>
              )}
            </For>
          </PopoverBody>
        </PopoverContent>
      </PopoverRoot>
    </FastTip>
  );
}
