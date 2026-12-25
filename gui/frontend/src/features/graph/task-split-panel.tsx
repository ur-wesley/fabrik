import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { api } from '../../lib/api';
import { isChatAvailable } from '../../lib/embed';
import { splitDraftSchema } from '../../schemas/forms';
import type { CanvasThought } from '../../types/canvas';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface SplitDraftRow {
  readonly id: string;
  readonly kind: 'task' | 'todo-draft';
  readonly title: string;
  readonly body: string;
}

export interface TaskSplitPanelProps {
  readonly thought: CanvasThought;
  readonly boardId: string;
  readonly onClose: () => void;
  readonly onCommitted: () => void | Promise<void>;
  readonly onRefineInChat: (thoughtId: string, seedPrompt: string) => void;
}

let draftSeq = 0;

function makeDraft(kind: 'task' | 'todo-draft', title: string, body: string): SplitDraftRow {
  draftSeq += 1;
  return { id: `split-${draftSeq}`, kind, title, body };
}

/**
 * Interactive Feature -> Buildable Tasks splitter. Supports AI suggestions
 * (SuggestSplit), manual editing/reordering, ping-pong refinement in chat,
 * and committing child Task cards onto the Canvas (`CanvasThinkSplit`).
 */
export function TaskSplitPanel(props: TaskSplitPanelProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'thought',
    'boardId',
    'onClose',
    'onCommitted',
    'onRefineInChat',
  ]);
  const [instruction, setInstruction] = createSignal('');
  const [suggesting, setSuggesting] = createSignal(false);
  const [committing, setCommitting] = createSignal(false);
  const [rows, setRows] = createSignal<readonly SplitDraftRow[]>([
    makeDraft('task', '', ''),
    makeDraft('task', '', ''),
  ]);

  const handleSuggest = (): void => {
    if (suggesting()) {
      return;
    }
    setSuggesting(true);
    void api
      .canvasThinkSuggestSplit(local.boardId, local.thought.id, {
        instruction: instruction().trim(),
      })
      .then((res) => {
        setSuggesting(false);
        if (!res.isOk()) {
          toast.error(`Suggest split failed: ${res.error.message}`);
          return;
        }
        if (res.value.length === 0) {
          toast.message('No tasks suggested — add or refine manually');
          return;
        }
        setRows(
          res.value.map((part) =>
            makeDraft(
              part.kind === 'todo-draft' ? 'todo-draft' : 'task',
              part.title,
              part.body ?? '',
            ),
          ),
        );
      });
  };

  const updateRow = (
    id: string,
    patch: Partial<Pick<SplitDraftRow, 'kind' | 'title' | 'body'>>,
  ): void => {
    setRows((prev) => prev.map((row) => (row.id === id ? { ...row, ...patch } : row)));
  };

  const removeRow = (id: string): void => {
    setRows((prev) => prev.filter((row) => row.id !== id));
  };

  const addRow = (): void => {
    setRows((prev) => [...prev, makeDraft('task', '', '')]);
  };

  const validParts = (): readonly {
    readonly kind: string;
    readonly title: string;
    readonly body: string;
  }[] => {
    const parts: { readonly kind: string; readonly title: string; readonly body: string }[] = [];
    for (const row of rows()) {
      if (row.title.trim() === '') {
        continue;
      }
      const parsed = splitDraftSchema.safeParse({
        kind: row.kind,
        title: row.title,
        body: row.body,
      });
      if (!parsed.success) {
        continue;
      }
      parts.push(parsed.data);
    }
    return parts;
  };

  const handleCommit = (): void => {
    if (committing()) {
      return;
    }
    const candidates = rows().filter((row) => row.title.trim() !== '');
    if (candidates.length === 0) {
      toast.error('Add at least one task with a title');
      return;
    }
    for (const row of candidates) {
      const parsed = splitDraftSchema.safeParse({
        kind: row.kind,
        title: row.title,
        body: row.body,
      });
      if (!parsed.success) {
        toast.error(parsed.error.issues[0]?.message ?? 'Invalid task row');
        return;
      }
    }
    const parts = validParts();
    setCommitting(true);
    void api.canvasThinkSplit(local.thought.id, JSON.stringify(parts)).then((res) => {
      setCommitting(false);
      if (!res.isOk()) {
        toast.error(`Split failed: ${res.error.message}`);
        return;
      }
      toast.success(`Created ${(res.value.children ?? []).length} task cards on Canvas`);
      void local.onCommitted();
      local.onClose();
    });
  };

  return (
    <div class="mb-3 flex flex-col gap-2 border-b border-line pb-3">
      <div class="flex items-center gap-2">
        <span class="i-mdi-source-branch size-4 shrink-0 text-accent" aria-hidden="true" />
        <p class="min-w-0 flex-1 text-label text-fg">Split into Buildable Tasks</p>
        <IconButton
          size="sm"
          label="Close split panel"
          icon="i-mdi-close"
          onClick={() => local.onClose()}
        />
      </div>

      <div class="flex items-center gap-1.5">
        <Input
          type="text"
          value={instruction()}
          onInput={(event) => setInstruction(event.currentTarget.value)}
          placeholder="Optional guidance (e.g. backend + tests + UI)…"
          aria-label="Split instruction"
          class="h-8 text-body"
        />
        <FastTip label="Suggest split with AI" disabled={suggesting()}>
          <Button
            size="md"
            variant="outline"
            disabled={suggesting()}
            onClick={handleSuggest}
            class="shrink-0 gap-1 text-body hover:border-accent"
          >
            <Show
              when={suggesting()}
              fallback={<span class="size-3.5 i-mdi-auto-fix" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
            <span>{suggesting() ? 'Thinking…' : 'AI Suggest'}</span>
          </Button>
        </FastTip>
      </div>

      <div class="flex flex-col gap-2">
        <For each={rows()}>
          {(row, index) => (
            <div class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2">
              <div class="flex items-center gap-1.5">
                <span class="text-code text-muted">#{index() + 1}</span>
                <Input
                  type="text"
                  value={row.title}
                  onInput={(event) => updateRow(row.id, { title: event.currentTarget.value })}
                  placeholder="Task title…"
                  aria-label={`Task ${index() + 1} title`}
                  class="h-7 text-body"
                />
                <IconButton
                  size="md"
                  label="Remove draft task"
                  icon="i-mdi-close"
                  class="shrink-0 hover:bg-danger-bg hover:text-danger"
                  onClick={() => removeRow(row.id)}
                />
              </div>
              <Textarea
                value={row.body}
                onInput={(event) => updateRow(row.id, { body: event.currentTarget.value })}
                placeholder="Acceptance criteria / implementation notes…"
                aria-label={`Task ${index() + 1} body`}
                rows={2}
                class="min-h-14 px-2 py-1 text-body"
              />
            </div>
          )}
        </For>
      </div>

      <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
        <FastTip label="Add task">
          <Button
            size="sm"
            variant="outline"
            onClick={addRow}
            class="gap-1 border-line bg-panel text-body text-muted hover:text-fg"
          >
            <span class="i-mdi-plus size-3.5" aria-hidden="true" />
            <span>Add task</span>
          </Button>
        </FastTip>
        <Show when={isChatAvailable()}>
          <FastTip label="Discuss split">
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                local.onRefineInChat(
                  local.thought.id,
                  `Help me split "${local.thought.title || local.thought.id}" into buildable tasks and review dependencies.`,
                )
              }
              class="gap-1 border-line bg-panel text-body text-muted hover:text-fg"
            >
              <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
              <span>Discuss split</span>
            </Button>
          </FastTip>
        </Show>
        <span class="flex-1" />
        <FastTip
          label={`Create ${validParts().length} tasks`}
          disabled={committing() || validParts().length === 0}
        >
          <Button
            size="sm"
            variant="primary"
            disabled={committing() || validParts().length === 0 || !perms.can(Capability.CapEdit)}
            title={perms.deniedTitle(Capability.CapEdit)}
            onClick={handleCommit}
            class="gap-1 text-body"
          >
            <Show
              when={committing()}
              fallback={<span class="i-mdi-check size-3.5" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
            <span>Create {validParts().length} Tasks</span>
          </Button>
        </FastTip>
      </div>
    </div>
  );
}
