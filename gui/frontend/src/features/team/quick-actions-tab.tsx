import { For, Show, createEffect, createSignal, on, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Card, CardContent } from '../../components/ui/card';
import { EmptyState } from '../../components/ui/empty-state';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
import { Textarea } from '../../components/ui/textarea';
import { api, type QuickAction } from '../../lib/api';

export interface QuickActionsTabProps {
  readonly revision: number;
}

interface DraftState {
  readonly id: string | null;
  readonly name: string;
  readonly targetType: string;
  readonly targetID: string;
  readonly prompt: string;
}

const EMPTY_DRAFT: DraftState = {
  id: null,
  name: '',
  targetType: 'none',
  targetID: '',
  prompt: '',
};

const TARGET_OPTIONS = [
  { value: 'none', label: 'No target (prompt only)' },
  { value: 'agent', label: 'Agent' },
  { value: 'squad', label: 'Squad' },
];

/** Quick Action management: create/edit/archive/restore 1-click issue prompts. */
export function QuickActionsTab(props: QuickActionsTabProps): JSX.Element {
  const [local] = splitProps(props, ['revision']);
  const [actions, setActions] = createSignal<readonly QuickAction[]>([]);
  const [loading, setLoading] = createSignal(true);
  const [busy, setBusy] = createSignal(false);
  const [draft, setDraft] = createSignal<DraftState>(EMPTY_DRAFT);
  const [editing, setEditing] = createSignal(false);

  const load = async (): Promise<void> => {
    setLoading(true);
    const res = await api.listQuickActions(true);
    if (res.isErr()) {
      toast.error(`Could not load quick actions: ${res.error.message}`);
    } else {
      setActions(res.value);
    }
    setLoading(false);
  };

  createEffect(
    on([() => local.revision], () => {
      void load();
    }),
  );

  const startNew = (): void => {
    setDraft(EMPTY_DRAFT);
    setEditing(true);
  };

  const startEdit = (action: QuickAction): void => {
    setDraft({
      id: action.id,
      name: action.name,
      targetType: action.target_type,
      targetID: action.target_id,
      prompt: action.prompt,
    });
    setEditing(true);
  };

  const save = async (): Promise<void> => {
    const current = draft();
    if (current.name.trim() === '' || current.prompt.trim() === '') {
      toast.error('Name and prompt are required');
      return;
    }
    setBusy(true);
    const form = {
      name: current.name.trim(),
      targetType: current.targetType,
      targetID: current.targetID.trim(),
      prompt: current.prompt,
    };
    const res =
      current.id === null
        ? await api.createQuickAction(form)
        : await api.updateQuickAction(current.id, form);
    setBusy(false);
    if (res.isErr()) {
      toast.error(`Save failed: ${res.error.message}`);
      return;
    }
    toast.success(current.id === null ? 'Quick action created' : 'Quick action saved');
    setEditing(false);
    setDraft(EMPTY_DRAFT);
    await load();
  };

  const toggleArchive = async (action: QuickAction): Promise<void> => {
    setBusy(true);
    const res =
      (action.archived_at ?? '') !== ''
        ? await api.restoreQuickAction(action.id)
        : await api.archiveQuickAction(action.id);
    setBusy(false);
    if (res.isErr()) {
      toast.error(`Failed: ${res.error.message}`);
      return;
    }
    toast.success(
      (action.archived_at ?? '') !== '' ? 'Quick action restored' : 'Quick action archived',
    );
    await load();
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
        <Button type="button" variant="primary" size="sm" onClick={startNew}>
          <span class="i-mdi-plus size-4" aria-hidden="true" />
          <span>New quick action</span>
        </Button>
        <span class="text-meta text-muted">{actions().length} total</span>
      </div>
      <Show when={editing()}>
        <div class="mx-3 mb-2 flex shrink-0 flex-col gap-2 rounded-card border border-line bg-card p-3">
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <Input
              aria-label="Quick action name"
              placeholder="Name (e.g. Request review)"
              value={draft().name}
              onInput={(e) => setDraft((d) => ({ ...d, name: e.currentTarget.value }))}
              class="h-8 text-body"
            />
            <SelectField
              aria-label="Target type"
              value={draft().targetType}
              onChange={(v) => setDraft((d) => ({ ...d, targetType: v }))}
              options={TARGET_OPTIONS}
              class="h-8 text-body"
            />
            <Input
              aria-label="Target agent or squad slug"
              placeholder="Target slug (optional)"
              value={draft().targetID}
              onInput={(e) => setDraft((d) => ({ ...d, targetID: e.currentTarget.value }))}
              class="h-8 text-code"
            />
          </div>
          <Textarea
            aria-label="Quick action prompt"
            placeholder="Prompt inserted into the issue comment draft…"
            value={draft().prompt}
            onInput={(e) => setDraft((d) => ({ ...d, prompt: e.currentTarget.value }))}
            class="min-h-20 text-body"
          />
          <div class="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={busy()}
              onClick={() => {
                setEditing(false);
                setDraft(EMPTY_DRAFT);
              }}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={busy()}
              onClick={() => void save()}
            >
              <Show when={busy()} fallback={<span>Save</span>}>
                <Spinner size="sm" />
                <span>Saving…</span>
              </Show>
            </Button>
          </div>
        </div>
      </Show>
      <div class="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        <Show
          when={!loading()}
          fallback={
            <span class="flex items-center gap-1.5 text-meta text-muted">
              <Spinner size="sm" />
              <span>Loading quick actions…</span>
            </span>
          }
        >
          <Show when={actions().length > 0} fallback={<EmptyState title="No quick actions yet" />}>
            <div class="grid grid-cols-1 gap-2 lg:grid-cols-2">
              <For each={actions()}>
                {(action) => {
                  const archived = (): boolean => (action.archived_at ?? '') !== '';
                  return (
                    <Card class={archived() ? 'opacity-60' : ''}>
                      <CardContent class="flex flex-col gap-1.5 p-3">
                        <div class="flex min-w-0 items-center gap-1.5">
                          <span class="min-w-0 flex-1 truncate text-body-strong text-fg">
                            {action.name}
                          </span>
                          <Show when={archived()}>
                            <Badge variant="neutral">archived</Badge>
                          </Show>
                          <Badge variant="info">{action.target_type}</Badge>
                        </div>
                        <Show when={action.target_id !== ''}>
                          <p class="truncate text-code text-muted">@{action.target_id}</p>
                        </Show>
                        <p class="line-clamp-2 text-meta text-muted">{action.prompt}</p>
                        <div class="flex items-center justify-end gap-1">
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={busy()}
                            onClick={() => startEdit(action)}
                            class="h-7 px-2 text-meta"
                          >
                            Edit
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={busy()}
                            onClick={() => void toggleArchive(action)}
                            class="h-7 px-2 text-meta"
                          >
                            {archived() ? 'Restore' : 'Archive'}
                          </Button>
                        </div>
                      </CardContent>
                    </Card>
                  );
                }}
              </For>
            </div>
          </Show>
        </Show>
      </div>
    </div>
  );
}
