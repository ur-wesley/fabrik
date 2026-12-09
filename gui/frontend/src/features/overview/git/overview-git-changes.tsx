import { createSignal, For, Show, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { Checkbox } from '../../../components/ui/checkbox';
import { EmptyState } from '../../../components/ui/empty-state';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import { Spinner } from '../../../components/ui/spinner';
import { Textarea } from '../../../components/ui/textarea';
import { STORAGE_GIT_COMMIT_MODEL_PREFS_KEY } from '../../../core/constants';
import {
  createACPModelSelection,
  type ACPModelSelection,
} from '../../../lib/use-acp-model-selection';
import { repoFileDragAttrs } from '../../../lib/launcher';
import { diffStatusTone, toneTextClass } from '../../../lib/status-tone';
import { cn } from '../../../lib/utils';
import { ModelPickerPopover } from '../../chats/model-picker-popover';
import { buildChangeEntries, overallSelection, type GitChangeEntry } from './git-change-entries';
import { GitHunkView } from './git-hunk-view';
import { findDiffFile, type GitDiffFile, type GitDiffHunk } from './git-hunks';
import { createCommitDraft, type CommitDraft } from './use-commit-draft';
import type { GitWorkbench } from './use-git-workbench';
import { useRemotePermissions } from '../../environments/use-remote-permissions';
import { Capability } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface OverviewGitChangesProps {
  readonly wb: GitWorkbench;
  readonly onOpenFile: (path: string) => void;
  readonly onReviewDiff?: () => void;
  /** Debounce before an automatic AI draft (tests shorten it). */
  readonly draftDebounceMs?: number;
  /** False while the workbench is mounted but hidden; no AI draft is generated while hidden. */
  readonly active?: boolean;
}

function statusTone(letter: string): string {
  return toneTextClass(diffStatusTone(letter));
}

const STATUS_TITLE: Record<string, string> = {
  M: 'Modified',
  A: 'Added',
  D: 'Deleted',
  R: 'Renamed',
  C: 'Copied',
  T: 'Type changed',
  U: 'Untracked',
  '!': 'Conflict',
};

function splitPath(path: string): { name: string; dir: string } {
  const idx = path.lastIndexOf('/');
  return idx < 0 ? { name: path, dir: '' } : { name: path.slice(idx + 1), dir: path.slice(0, idx) };
}

interface HunkListProps {
  readonly wb: GitWorkbench;
  readonly title: string;
  readonly diff: GitDiffFile;
  readonly included: boolean;
}

/** Hunks on one side of the index: included (staged) or not (working tree). */
function HunkList(props: HunkListProps): JSX.Element {
  const perms = useRemotePermissions();
  const busy = () => props.wb.busy() !== null;
  const actions = (hunk: GitDiffHunk): JSX.Element => (
    <Show
      when={props.included}
      fallback={
        <>
          <Button
            size="sm"
            variant="ghost"
            disabled={busy() || !perms.can(Capability.CapGitWrite)}
            onClick={() => props.wb.discardHunk(props.diff, hunk)}
          >
            Discard
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={busy() || !perms.can(Capability.CapGitWrite)}
            onClick={() => void props.wb.stageHunk(props.diff, hunk)}
          >
            Include hunk
          </Button>
        </>
      }
    >
      <Button
        size="sm"
        variant="secondary"
        disabled={busy() || !perms.can(Capability.CapGitWrite)}
        onClick={() => void props.wb.unstageHunk(props.diff, hunk)}
      >
        Exclude hunk
      </Button>
    </Show>
  );
  return (
    <Show when={props.diff.hunks.length > 0}>
      <div class="flex flex-col gap-1.5">
        <span class="text-meta text-muted">{props.title}</span>
        <For each={props.diff.hunks}>
          {(hunk) => <GitHunkView hunk={hunk} actions={actions(hunk)} />}
        </For>
      </div>
    </Show>
  );
}

interface ChangeRowProps {
  readonly wb: GitWorkbench;
  readonly entry: GitChangeEntry;
  /** Expanded state lives in the list so it survives status refreshes. */
  readonly open: boolean;
  readonly onToggleOpen: () => void;
  readonly onOpenFile: (path: string) => void;
}

function ChangeRow(props: ChangeRowProps): JSX.Element {
  const perms = useRemotePermissions();
  const open = () => props.open;
  const parts = () => splitPath(props.entry.path);
  const busy = () => props.wb.busy() !== null;
  const stagedDiff = () => findDiffFile(props.wb.stagedDiff(), props.entry.path);
  const workDiff = () => findDiffFile(props.wb.unstagedDiff(), props.entry.path);
  const hasHunks = () => (stagedDiff()?.hunks.length ?? 0) + (workDiff()?.hunks.length ?? 0) > 0;
  const isBinary = () => stagedDiff()?.binary === true || workDiff()?.binary === true;

  const toggle = (): void => {
    if (props.entry.selection === 'all') {
      void props.wb.unstageFile(props.entry.path);
    } else {
      void props.wb.stageFile(props.entry.path);
    }
  };

  return (
    <li
      class="flex flex-col"
      data-testid="git-change-row"
      data-path={props.entry.path}
      data-selection={props.entry.selection}
    >
      <div class="group flex items-center gap-1 rounded-control pl-2 pr-1 hover:bg-fg/6">
        <Checkbox
          size="sm"
          checked={props.entry.selection === 'all'}
          indeterminate={props.entry.selection === 'partial'}
          disabled={busy()}
          aria-label={`Include ${props.entry.path} in commit`}
          onChange={toggle}
        />
        <RowButton
          class="min-w-0 flex-1 gap-2 px-1.5 py-1 hover:bg-transparent"
          {...repoFileDragAttrs(props.wb.repo(), props.entry.path, false)}
          aria-expanded={open()}
          title={
            props.entry.origPath === ''
              ? props.entry.path
              : `${props.entry.origPath} → ${props.entry.path}`
          }
          onClick={() => props.onToggleOpen()}
        >
          <span class="truncate text-body text-fg">{parts().name}</span>
          <Show when={parts().dir !== ''}>
            <span class="min-w-0 truncate text-meta text-muted">{parts().dir}</span>
          </Show>
        </RowButton>
        <div class="flex shrink-0 items-center gap-0.5 opacity-60 transition-fast group-hover:opacity-100 group-focus-within:opacity-100">
          <IconButton
            icon="i-mdi-file-document-outline"
            label="Open file"
            size="sm"
            onClick={() => props.onOpenFile(props.entry.path)}
          />
          <Show when={!props.entry.conflicted}>
            <IconButton
              icon="i-mdi-undo-variant"
              label="Discard changes"
              size="sm"
              variant="danger"
              disabled={busy() || !perms.can(Capability.CapGitWrite)}
              title={perms.deniedTitle(Capability.CapGitWrite)}
              onClick={() => props.wb.discardEntry(props.entry)}
            />
          </Show>
        </div>
        <span
          class={cn(
            'w-4 shrink-0 text-center text-code font-semibold',
            statusTone(props.entry.letter),
          )}
          title={STATUS_TITLE[props.entry.letter] ?? props.entry.letter}
        >
          {props.entry.letter}
        </span>
      </div>
      <Show when={open()}>
        <div class="flex flex-col gap-3 py-2 pl-8 pr-1">
          <Show
            when={hasHunks()}
            fallback={
              <p class="m-0 text-meta text-muted">
                {isBinary() ? 'Binary file' : 'No textual changes to show.'}
              </p>
            }
          >
            <Show when={stagedDiff()}>
              {(diff) => (
                <HunkList wb={props.wb} title="In this commit" diff={diff()} included={true} />
              )}
            </Show>
            <Show when={workDiff()}>
              {(diff) => (
                <HunkList
                  wb={props.wb}
                  title={props.entry.untracked ? 'New file' : 'Not in this commit'}
                  diff={diff()}
                  included={false}
                />
              )}
            </Show>
          </Show>
        </div>
      </Show>
    </li>
  );
}

function CommitBox(props: {
  readonly draft: CommitDraft;
  readonly acp: ACPModelSelection;
}): JSX.Element {
  const perms = useRemotePermissions();
  const commitLabel = (): string => {
    if (props.draft.amend()) {
      return 'Amend';
    }
    const n = props.draft.stagedCount();
    return n === 0 ? 'Commit' : `Commit ${n} ${n === 1 ? 'file' : 'files'}`;
  };
  const placeholder = (): string => {
    if (props.draft.amend()) {
      return 'Message (empty keeps the last message)';
    }
    if (props.draft.stagedCount() === 0) {
      return 'Select files below to commit';
    }
    return props.draft.autoGenerate()
      ? 'The AI drafts a message from your selection; type to write your own'
      : 'Commit message, or press ✨ to draft one (Ctrl+Enter commits)';
  };

  return (
    <section aria-label="Commit" class="flex flex-col gap-2 border-b border-line p-4">
      <div class="relative">
        <Textarea
          value={props.draft.message()}
          rows={4}
          placeholder={placeholder()}
          aria-label="Commit message"
          aria-busy={props.draft.generating()}
          class={cn(props.draft.generating() && 'opacity-70')}
          onInput={(e) => props.draft.setUserMessage(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
              e.preventDefault();
              void props.draft.submit();
            }
          }}
        />
        <Show when={props.draft.origin() === 'ai' && !props.draft.generating()}>
          <span
            class="pointer-events-none absolute right-2 bottom-2 flex items-center gap-1 text-meta text-accent-text"
            data-testid="git-ai-badge"
          >
            <span class="i-mdi-creation size-3.5" aria-hidden="true" />
            AI draft
          </span>
        </Show>
      </div>
      <Show when={props.draft.aiError()}>
        {(err) => (
          <p class="m-0 text-meta text-danger" role="alert">
            AI draft failed: {err()}
          </p>
        )}
      </Show>
      <div class="flex flex-wrap items-center gap-2">
        <Show
          when={props.draft.generating()}
          fallback={
            <Button
              size="sm"
              variant="default"
              disabled={props.draft.stagedCount() === 0 || props.draft.amend()}
              onClick={() => props.draft.generate()}
              data-testid="git-ai-generate"
              title="Draft a commit message from the selected changes with the chosen model"
            >
              <span class="i-mdi-creation size-4" aria-hidden="true" />
              {props.draft.origin() === 'ai' ? 'Regenerate' : 'Generate'}
            </Button>
          }
        >
          <span class="flex items-center gap-1.5 text-meta text-muted" aria-live="polite">
            <Spinner size="xs" />
            Writing message…
          </span>
          <Button size="sm" variant="ghost" onClick={() => props.draft.cancelGeneration()}>
            Stop
          </Button>
        </Show>
        <div data-testid="git-ai-model">
          <ModelPickerPopover
            provider={props.acp.provider()}
            onProviderChange={props.acp.setProvider}
            providerOptions={props.acp.providerOptions()}
            providerLocked={props.acp.providerOptions().length <= 1}
            model={props.acp.model()}
            onModelChange={props.acp.setModel}
            modelOptions={props.acp.modelOptions()}
            loading={props.acp.modelsLoading()}
            disabled={props.acp.allProvidersDisabled()}
            placement="bottom"
            shortcut={false}
            size="sm"
          />
        </div>
        <Checkbox
          size="sm"
          checked={props.draft.autoGenerate()}
          onChange={(v) => props.draft.setAutoGenerate(v)}
          label="Auto"
          title="Draft a message automatically when the selection changes"
        />
        <Checkbox
          size="sm"
          checked={props.draft.amend()}
          onChange={(v) => void props.draft.setAmend(v)}
          label="Amend"
        />
        <Button
          class="ml-auto"
          variant="primary"
          size="sm"
          disabled={!props.draft.canCommit() || !perms.can(Capability.CapGitWrite)}
          title={perms.deniedTitle(Capability.CapGitWrite)}
          onClick={() => void props.draft.submit()}
          data-testid="git-commit"
        >
          <span class="i-mdi-check size-4" aria-hidden="true" />
          {commitLabel()}
        </Button>
      </div>
    </section>
  );
}

/** AI-assisted commit box above one selectable list of changed files. */
export function OverviewGitChanges(props: OverviewGitChangesProps): JSX.Element {
  // Remembered across sessions: the last picked model is the default next time.
  const acp = createACPModelSelection({ storageKey: STORAGE_GIT_COMMIT_MODEL_PREFS_KEY });
  const draft = createCommitDraft(() => props.wb, {
    debounceMs: () => props.draftDebounceMs,
    model: () => ({ provider: acp.provider(), model: acp.model() }),
    active: () => props.active ?? true,
  });
  const entries = () => buildChangeEntries(props.wb.status());
  const overall = () => overallSelection(entries());
  const selectedCount = () => entries().filter((e) => e.selection !== 'none').length;
  const busy = () => props.wb.busy() !== null;
  const perms = useRemotePermissions();
  const [expanded, setExpanded] = createSignal<ReadonlySet<string>>(new Set());
  const toggleExpanded = (path: string): void => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (!next.delete(path)) {
        next.add(path);
      }
      return next;
    });
  };

  const toggleAll = (): void => {
    if (overall() === 'all') {
      void props.wb.unstageAll();
    } else {
      void props.wb.stageAll();
    }
  };

  return (
    <section aria-label="Changes" class="flex min-h-0 flex-col">
      <CommitBox draft={draft} acp={acp} />
      <div class="flex items-center gap-2 px-4 pt-3 pb-1">
        <Show when={entries().length > 0}>
          <Checkbox
            size="sm"
            checked={overall() === 'all'}
            indeterminate={overall() === 'partial'}
            disabled={busy()}
            aria-label="Include all changes in commit"
            onChange={toggleAll}
          />
        </Show>
        <h2 class="m-0 flex-1 text-body-strong text-fg">
          Changes
          <Show when={entries().length > 0}>
            <span class="ml-1.5 text-meta font-normal text-muted">
              {selectedCount()} of {entries().length} selected
            </span>
          </Show>
        </h2>
        <Show when={entries().some((e) => !e.conflicted)}>
          <Button
            variant="ghost"
            size="sm"
            data-testid="git-discard-all"
            disabled={busy() || !perms.can(Capability.CapGitWrite)}
            title={perms.deniedTitle(Capability.CapGitWrite)}
            onClick={() => props.wb.discardAll()}
          >
            <span class="i-mdi-undo-variant size-4" aria-hidden="true" />
            Discard all
          </Button>
        </Show>
        <Show when={props.onReviewDiff}>
          {(review) => (
            <Button variant="ghost" size="sm" onClick={() => review()()}>
              <span class="i-mdi-file-compare size-4" aria-hidden="true" />
              Review diff
            </Button>
          )}
        </Show>
      </div>
      <Show when={props.wb.diffTruncated()}>
        <p class="m-0 px-4 pt-1 text-meta text-warning">
          The diff is very large and was truncated; hunks near the end may be incomplete.
        </p>
      </Show>
      <Show when={(props.wb.status()?.conflicted.length ?? 0) > 0}>
        <p class="m-0 px-4 pt-1 text-meta text-danger">
          Resolve merge conflicts (marked !) in your editor, then include the files.
        </p>
      </Show>
      <div class="flex flex-col p-2">
        <Show
          when={entries().length > 0}
          fallback={
            <Show when={props.wb.status()?.clean === true}>
              <EmptyState
                variant="compact"
                icon="i-mdi-check-circle-outline"
                title="Working tree clean"
              />
            </Show>
          }
        >
          <ul class="m-0 flex list-none flex-col p-0" aria-label="Changed files">
            <For each={entries()}>
              {(entry) => (
                <ChangeRow
                  wb={props.wb}
                  entry={entry}
                  open={expanded().has(entry.path)}
                  onToggleOpen={() => toggleExpanded(entry.path)}
                  onOpenFile={props.onOpenFile}
                />
              )}
            </For>
          </ul>
        </Show>
      </div>
    </section>
  );
}
