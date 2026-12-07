import { createResource, createSignal, For, Show, onCleanup, onMount, type JSX } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type { IssueWakeup } from '../../lib/api';
import {
  api,
  collapseSilentCheckins,
  isWakeupActive,
  parseWakeupConfig,
  WAKEUP_EVENT_FIRED,
  WAKEUP_KINDS,
  wakeupTargetLabel,
} from '../../lib/api';
import { cn } from '../../lib/utils';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { IconButton } from '../ui/icon-button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../ui/dialog';
import { FormField } from '../ui/form-field';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';
import { Switch } from '../ui/switch';
import { Textarea } from '../ui/textarea';
import { EmptyState } from '../ui/empty-state';
import { Spinner } from '../ui/spinner';
import { SectionTitle } from './detail-sections';
import { formatDateTime } from './detail-helpers';

const KIND_OPTIONS = WAKEUP_KINDS.map((kind) => ({ value: kind, label: kind }));

const KIND_HINTS: Record<string, string> = {
  at: 'Trigger detail: RFC3339 time or "in 10m" (e.g. in 30m).',
  every: 'Trigger detail: minimum 1m interval (e.g. 1h).',
  cron: 'Trigger detail: 5-field cron plus IANA TZ (e.g. "0 9 * * * Europe/Berlin").',
  event: 'Trigger detail: comment.created, status.changed, or run.ended.',
  until_status: 'Trigger detail: status to wait for (e.g. in_review).',
  until_children_done: 'Trigger detail: stage number to watch (e.g. 1).',
  until_blockers_cleared: 'No trigger detail needed — fires when blockers clear.',
};

function configForKind(kind: string, detail: string): Record<string, string> {
  const clean = detail.trim();
  switch (kind) {
    case 'at':
      return { at: clean };
    case 'every':
      return { interval: clean };
    case 'cron':
      return { cron: clean };
    case 'event':
      return { event: clean };
    case 'until_status':
      return { status: clean };
    case 'until_children_done':
      return { stage: clean };
    default:
      return {};
  }
}

function WakeupHistory(props: {
  readonly repo: string;
  readonly wakeup: IssueWakeup;
}): JSX.Element {
  const [open, setOpen] = createSignal(false);
  const [runs, { refetch }] = createResource(
    () => (open() ? props.wakeup.id : null),
    async (wakeupID) => {
      if (wakeupID === null) return [];
      const res = await api.listWakeupRuns(props.repo, wakeupID);
      return res.isOk() ? [...res.value] : [];
    },
  );

  return (
    <div class="mt-1.5">
      <Button
        type="button"
        variant="ghost"
        size="sm"
        aria-expanded={open()}
        onClick={() => {
          setOpen((prev) => !prev);
          if (!open()) void refetch();
        }}
        class="h-6 gap-1 px-1.5 text-meta text-muted"
      >
        <span
          class={cn('i-mdi-chevron-down size-3.5 transition-fast', !open() && '-rotate-90')}
          aria-hidden="true"
        />
        <span>
          History{props.wakeup.fire_count > 0 ? ` · ${props.wakeup.fire_count} fires` : ''}
        </span>
      </Button>
      <Show when={open()}>
        <Show
          when={!runs.loading}
          fallback={
            <p class="flex items-center gap-1.5 px-1.5 py-1 text-meta text-muted">
              <Spinner size="xs" /> Loading runs…
            </p>
          }
        >
          <Show
            when={(runs() ?? []).length > 0}
            fallback={<p class="px-1.5 py-1 text-meta text-muted">No firings yet.</p>}
          >
            <ul class="mt-1 flex flex-col gap-1">
              <For each={collapseSilentCheckins(runs() ?? [])}>
                {(group) => (
                  <li class="rounded-control border border-line-subtle bg-raised px-1.5 py-1 text-meta">
                    <Show
                      when={!group.silent}
                      fallback={
                        <span class="text-muted">
                          {group.count} silent check-ins collapsed
                          <span class="text-code"> · {group.runs[0]?.created_at ?? ''}</span>
                        </span>
                      }
                    >
                      <span class="text-fg">{group.runs[0]?.outcome ?? 'fired'}</span>
                      <Show when={(group.runs[0]?.note ?? '').trim() !== ''}>
                        <span class="text-muted"> — {group.runs[0]?.note ?? ''}</span>
                      </Show>
                      <span class="block text-code text-muted">
                        {group.runs[0]?.created_at ?? ''}
                      </span>
                    </Show>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </Show>
      </Show>
    </div>
  );
}

function WakeupRow(props: {
  readonly repo: string;
  readonly wakeup: IssueWakeup;
  readonly onChanged: () => void;
}): JSX.Element {
  const [busy, setBusy] = createSignal(false);

  const mutate = async (result: ResultAsync<unknown, Error>): Promise<void> => {
    setBusy(true);
    try {
      const res = await result;
      if (res.isErr()) {
        toast.error(res.error.message);
        return;
      }
      props.onChanged();
    } finally {
      setBusy(false);
    }
  };

  const config = (): Record<string, string> => parseWakeupConfig(props.wakeup);

  return (
    <li class="rounded-card border border-card-line bg-card px-2 py-1.5">
      <div class="flex items-center gap-1.5">
        <Badge variant={isWakeupActive(props.wakeup) ? 'info' : 'neutral'} dot>
          {props.wakeup.kind}
        </Badge>
        <span class="min-w-0 flex-1 truncate text-code text-muted">
          {wakeupTargetLabel(props.wakeup)}
        </span>
        <Switch
          checked={props.wakeup.enabled}
          disabled={busy()}
          aria-label={`${props.wakeup.enabled ? 'Disable' : 'Enable'} wakeup ${props.wakeup.id}`}
          onChange={(next) => void mutate(api.toggleWakeup(props.repo, props.wakeup.id, next))}
        />
      </div>
      <Show when={props.wakeup.instruction.trim() !== ''}>
        <p class="mt-1 line-clamp-2 text-body text-fg">{props.wakeup.instruction}</p>
      </Show>
      <p class="mt-1 text-meta text-muted">
        <Show
          when={(props.wakeup.next_fire_at ?? '').trim() !== ''}
          fallback={<span>no next fire</span>}
        >
          <span>next {formatDateTime(props.wakeup.next_fire_at) ?? props.wakeup.next_fire_at}</span>
        </Show>
        <span aria-hidden="true"> · </span>
        <span>
          {props.wakeup.fire_count}/{props.wakeup.max_fires > 0 ? props.wakeup.max_fires : '∞'}{' '}
          fires
        </span>
        <Show when={Object.keys(config()).length > 0}>
          <span class="block truncate text-code" title={JSON.stringify(config())}>
            {Object.entries(config())
              .map(([key, value]) => `${key}=${value}`)
              .join(' · ')}
          </span>
        </Show>
      </p>
      <div class="mt-1.5 flex items-center gap-1">
        <Button
          type="button"
          variant="secondary"
          size="sm"
          disabled={busy() || !isWakeupActive(props.wakeup)}
          onClick={() =>
            void mutate(
              api.triggerWakeupNow(props.repo, props.wakeup.id, 'Manual wake from issue panel'),
            )
          }
          class="h-6 px-2 text-meta"
        >
          Wake now
        </Button>
        <span class="flex-1" aria-hidden="true" />
        <IconButton
          icon="i-mdi-delete-outline"
          label={`Delete wakeup ${props.wakeup.id}`}
          variant="danger"
          size="sm"
          disabled={busy()}
          onClick={() => void mutate(api.deleteWakeup(props.repo, props.wakeup.id))}
          class="size-6"
        />
      </div>
      <WakeupHistory repo={props.repo} wakeup={props.wakeup} />
    </li>
  );
}

export interface IssueWakeupsPanelProps {
  readonly repo: string;
  readonly issueId: string;
}

/** Issue wakeups manager: active rules, paused/ended history, add dialog, run history. */
export function IssueWakeupsPanel(props: IssueWakeupsPanelProps): JSX.Element {
  const [wakeups, { refetch }] = createResource(
    () => ({ repo: props.repo, issue: props.issueId }),
    async (key) => {
      if (key.repo === '' || key.issue === '') return [];
      const res = await api.listWakeups(key.repo, key.issue);
      if (res.isErr()) {
        toast.error(res.error.message);
        return [];
      }
      return [...res.value];
    },
  );
  const [dialogOpen, setDialogOpen] = createSignal(false);
  const [kind, setKind] = createSignal('until_status');
  const [detail, setDetail] = createSignal('');
  const [agentID, setAgentID] = createSignal('');
  const [squadID, setSquadID] = createSignal('');
  const [instruction, setInstruction] = createSignal('');
  const [saving, setSaving] = createSignal(false);

  const refresh = (): void => void refetch();

  onMount(() => {
    let off: (() => void) | null = null;
    try {
      off = Events.On(WAKEUP_EVENT_FIRED, refresh);
    } catch {
      off = null;
    }
    window.addEventListener(WAKEUP_EVENT_FIRED, refresh);
    onCleanup(() => {
      window.removeEventListener(WAKEUP_EVENT_FIRED, refresh);
      if (off !== null) off();
    });
  });

  const active = (): IssueWakeup[] => (wakeups() ?? []).filter((entry) => isWakeupActive(entry));
  const history = (): IssueWakeup[] => (wakeups() ?? []).filter((entry) => !isWakeupActive(entry));

  const create = async (): Promise<void> => {
    if (props.repo === '' || props.issueId === '') return;
    setSaving(true);
    const res = await api.createWakeup(props.repo, props.issueId, {
      kind: kind(),
      config: configForKind(kind(), detail()),
      instruction: instruction().trim(),
      agentID: agentID().trim(),
      squadID: squadID().trim(),
    });
    setSaving(false);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    setDialogOpen(false);
    setDetail('');
    setInstruction('');
    void refetch();
  };

  return (
    <div data-testid="issue-wakeups">
      <div class="flex items-start justify-between gap-1.5">
        <SectionTitle quiet icon="i-mdi-alarm" label="Wakeups" count={(wakeups() ?? []).length} />
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => setDialogOpen(true)}
          class="h-6 gap-1 px-1.5 text-meta"
          aria-label="Add wakeup"
        >
          <span class="i-mdi-plus size-3.5" aria-hidden="true" />
          <span>Add</span>
        </Button>
      </div>
      <Show
        when={!wakeups.loading}
        fallback={
          <p class="flex items-center gap-1.5 py-1 text-meta text-muted">
            <Spinner size="xs" /> Loading wakeups…
          </p>
        }
      >
        <Show
          when={(wakeups() ?? []).length > 0}
          fallback={<EmptyState variant="compact" title="No wakeups yet" />}
        >
          <ul class="flex flex-col gap-1.5">
            <For each={active()}>
              {(entry) => (
                <WakeupRow repo={props.repo} wakeup={entry} onChanged={() => void refetch()} />
              )}
            </For>
          </ul>
          <Show when={history().length > 0}>
            <p class="mt-2 text-label">Paused / ended</p>
            <ul class="mt-1 flex flex-col gap-1.5 opacity-80">
              <For each={history()}>
                {(entry) => (
                  <WakeupRow repo={props.repo} wakeup={entry} onChanged={() => void refetch()} />
                )}
              </For>
            </ul>
          </Show>
        </Show>
      </Show>

      <Dialog open={dialogOpen()} onOpenChange={setDialogOpen}>
        <DialogContent size="md">
          <DialogHeader>
            <DialogTitle>Add wakeup</DialogTitle>
            <DialogDescription>
              Wake an agent or squad when this issue needs attention
            </DialogDescription>
          </DialogHeader>
          <DialogBody>
            <div class="flex flex-col gap-2">
              <FormField label="Kind">
                <SelectField
                  aria-label="Wakeup kind"
                  value={kind()}
                  onChange={setKind}
                  options={KIND_OPTIONS}
                  class="h-8 w-full text-body"
                />
                <p class="mt-1 text-meta text-muted">{KIND_HINTS[kind()] ?? ''}</p>
              </FormField>
              <Show when={kind() !== 'until_blockers_cleared'}>
                <FormField label="Trigger detail">
                  <Input
                    aria-label="Wakeup trigger detail"
                    value={detail()}
                    placeholder="e.g. in_review"
                    onInput={(event) => setDetail(event.currentTarget.value)}
                    class="h-8 w-full text-code"
                  />
                </FormField>
              </Show>
              <div class="grid grid-cols-2 gap-2">
                <FormField label="Agent">
                  <Input
                    aria-label="Wakeup agent"
                    value={agentID()}
                    placeholder="builder"
                    onInput={(event) => setAgentID(event.currentTarget.value)}
                    class="h-8 w-full text-code"
                  />
                </FormField>
                <FormField label="Squad">
                  <Input
                    aria-label="Wakeup squad"
                    value={squadID()}
                    placeholder="delivery-squad"
                    onInput={(event) => setSquadID(event.currentTarget.value)}
                    class="h-8 w-full text-code"
                  />
                </FormField>
              </div>
              <FormField label="Instruction">
                <Textarea
                  aria-label="Wakeup instruction"
                  value={instruction()}
                  placeholder="What should the woken agent do?"
                  onInput={(event) => setInstruction(event.currentTarget.value)}
                  class="min-h-16 text-body"
                />
              </FormField>
            </div>
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" size="sm" onClick={() => setDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={saving()}
              onClick={() => void create()}
            >
              {saving() ? 'Creating…' : 'Create wakeup'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
