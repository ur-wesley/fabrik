import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SectionLabel } from '../../components/ui/section-label';
import { api } from '../../lib/api';
import type { CanvasThought } from '../../types/canvas';
import { parseFileRefs } from '../chats/chats-types';
import { emitGraphChanged } from './graph-view-helpers';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

function readStringField(fields: ReadonlyMap<string, unknown>, key: string): string {
  const val = fields.get(key);
  return typeof val === 'string' ? val.trim() : '';
}

function extractGraphCandidates(raw: unknown): readonly string[] {
  if (typeof raw !== 'object' || raw === null) {
    return [];
  }
  const nodesVal = new Map<string, unknown>(Object.entries(raw)).get('nodes');
  if (!Array.isArray(nodesVal)) {
    return [];
  }
  const candidates = new Set<string>();
  for (const rawEntry of nodesVal) {
    const item: unknown = rawEntry;
    if (typeof item !== 'object' || item === null) {
      continue;
    }
    const fields = new Map<string, unknown>(Object.entries(item));
    const fp = readStringField(fields, 'file_path');
    const lbl = readStringField(fields, 'label');
    if (fp !== '' && lbl !== '') {
      candidates.add(`${fp}#${lbl}`);
    } else if (fp !== '') {
      candidates.add(fp);
    }
  }
  return [...candidates];
}

export interface ContextFileRefsEditorProps {
  readonly thought: CanvasThought;
  readonly repoPath: string;
  readonly onBoardMutated?: () => void;
}

/** Editor for file/symbol references on `context` cards, with optional graph.db search. */
export function ContextFileRefsEditor(props: ContextFileRefsEditorProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, ['thought', 'repoPath', 'onBoardMutated']);
  const [draftRef, setDraftRef] = createSignal('');
  const [saving, setSaving] = createSignal(false);
  const [searching, setSearching] = createSignal(false);
  const [suggestions, setSuggestions] = createSignal<readonly string[]>([]);

  const refs = (): readonly string[] => parseFileRefs(local.thought.file_refs_json);

  const persistRefs = async (nextRefs: readonly string[]): Promise<void> => {
    setSaving(true);
    const res = await api.canvasUpdateThought(local.thought.id, {
      BranchID: local.thought.branch_id ?? '',
      Kind: local.thought.kind,
      Title: local.thought.title,
      Body: local.thought.body,
      FileRefsJSON: JSON.stringify(nextRefs),
      MetaJSON: local.thought.meta_json,
    });
    setSaving(false);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    emitGraphChanged();
    local.onBoardMutated?.();
  };

  const addRef = (raw: string): void => {
    const clean = raw.trim();
    if (clean === '') {
      return;
    }
    const existing = refs();
    if (existing.includes(clean)) {
      setDraftRef('');
      return;
    }
    setDraftRef('');
    void persistRefs([...existing, clean]);
  };

  const removeRef = (target: string): void => {
    const next = refs().filter((item) => item !== target);
    void persistRefs(next);
  };

  const searchGraphRefs = async (): Promise<void> => {
    const repo = local.repoPath.trim();
    const query = draftRef().trim();
    if (repo === '') {
      return;
    }
    setSearching(true);
    const res =
      query === ''
        ? await api.graphGodNodes(repo, 8)
        : await api.graphSmart(repo, query, { nodes: 8 });
    setSearching(false);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    setSuggestions(
      extractGraphCandidates(res.value)
        .filter((c) => !refs().includes(c))
        .slice(0, 6),
    );
  };

  return (
    <div class="mb-3 flex flex-col gap-2 rounded-card border border-card-line bg-card p-2.5">
      <div class="flex items-center justify-between gap-2">
        <SectionLabel>Context File &amp; Symbol Refs</SectionLabel>
        <Show when={local.repoPath.trim() !== ''}>
          <Button
            size="sm"
            variant="ghost"
            disabled={searching() || saving()}
            onClick={() => void searchGraphRefs()}
            class="h-6 px-1.5 text-meta"
          >
            <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
            <span>{searching() ? 'Searching…' : 'Lookup graph'}</span>
          </Button>
        </Show>
      </div>
      <Show when={refs().length > 0}>
        <ul class="flex flex-wrap gap-1">
          <For each={refs()}>
            {(refItem) => (
              <li class="inline-flex max-w-full items-center gap-1 rounded-pill border border-line bg-panel px-2 py-0.5 text-code text-fg">
                <span class="truncate font-mono">{refItem}</span>
                <IconButton
                  size="sm"
                  icon="i-mdi-close"
                  label={`Remove ${refItem}`}
                  disabled={saving() || !perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  onClick={() => removeRef(refItem)}
                  class="size-4"
                />
              </li>
            )}
          </For>
        </ul>
      </Show>
      <div class="flex items-center gap-1.5">
        <Input
          type="text"
          value={draftRef()}
          onInput={(e) => setDraftRef(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              addRef(draftRef());
            }
          }}
          placeholder="path/to/file.go or Symbol…"
          aria-label="Add context file or symbol ref"
          class="h-7 flex-1 text-code"
        />
        <Button
          size="sm"
          variant="outline"
          disabled={saving() || draftRef().trim() === '' || !perms.can(Capability.CapEdit)}
          onClick={() => addRef(draftRef())}
        >
          Add
        </Button>
      </div>
      <Show when={suggestions().length > 0}>
        <div class="flex flex-wrap gap-1 pt-0.5">
          <For each={suggestions()}>
            {(sug) => (
              <Button
                size="sm"
                variant="ghost"
                disabled={saving() || !perms.can(Capability.CapEdit)}
                onClick={() => {
                  setSuggestions((prev) => prev.filter((item) => item !== sug));
                  addRef(sug);
                }}
                class="h-6 max-w-full border border-line/70 px-1.5 font-mono text-code text-muted hover:text-fg"
              >
                + {sug}
              </Button>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
