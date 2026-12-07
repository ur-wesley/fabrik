import { For, Show, createEffect, createSignal, on, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Card, CardContent } from '../../components/ui/card';
import { EmptyState } from '../../components/ui/empty-state';
import { Input } from '../../components/ui/input';
import { Spinner } from '../../components/ui/spinner';
import { api, type TeamSkill } from '../../lib/api';
import { SkillEditorDrawer } from './skill-editor-drawer';

export interface SkillsTabProps {
  readonly revision: number;
}

export function SkillsTab(props: SkillsTabProps): JSX.Element {
  const [local] = splitProps(props, ['revision']);
  const [skills, setSkills] = createSignal<readonly TeamSkill[]>([]);
  const [attached, setAttached] = createSignal<ReadonlyMap<string, number>>(new Map());
  const [loading, setLoading] = createSignal(true);
  const [editing, setEditing] = createSignal<TeamSkill | 'new' | null>(null);
  const [importDir, setImportDir] = createSignal('');
  const [importURL, setImportURL] = createSignal('');
  const [busy, setBusy] = createSignal(false);
  const [runtimes, setRuntimes] = createSignal<readonly string[]>([]);

  const load = async (): Promise<void> => {
    setLoading(true);
    const [sRes, rRes] = await Promise.all([api.listSkills(), api.scanLocalRuntimeSkills()]);
    if (sRes.isErr()) {
      toast.error(`Could not load skills: ${sRes.error.message}`);
    } else {
      setSkills(sRes.value);
    }
    if (rRes.isOk()) {
      setRuntimes(rRes.value);
    }
    const next = new Map<string, number>();
    await Promise.all(
      (sRes.isOk() ? sRes.value : []).map(async (skill) => {
        const bound = await api.listSkillAgents(skill.id);
        if (bound.isOk()) {
          next.set(skill.id, bound.value.filter((b) => b.enabled).length);
        }
      }),
    );
    setAttached(next);
    setLoading(false);
  };

  createEffect(
    on([() => local.revision], () => {
      void load();
    }),
  );

  const afterMutation = async (): Promise<void> => {
    await load();
  };

  const runImport = async (label: string, result: ResultAsync<unknown, Error>): Promise<void> => {
    setBusy(true);
    const resolved = await result;
    setBusy(false);
    if (resolved.isErr()) {
      toast.error(`${label} failed: ${resolved.error.message}`);
      return;
    }
    toast.success(`${label} done`);
    await afterMutation();
  };

  const editingSkill = (): TeamSkill | null => {
    const current = editing();
    return current === null || current === 'new' ? null : current;
  };

  const handleDelete = async (skill: TeamSkill): Promise<void> => {
    const result = await api.deleteSkill(skill.id);
    if (result.isErr()) {
      toast.error(`Delete failed: ${result.error.message}`);
      return;
    }
    toast.success('Skill deleted');
    await afterMutation();
  };

  const handleRefresh = async (skill: TeamSkill): Promise<void> => {
    setBusy(true);
    const result = await api.refreshSkillFromSource(skill.id);
    setBusy(false);
    if (result.isErr()) {
      toast.error(`Refresh failed: ${result.error.message}`);
      return;
    }
    toast.success('Skill refreshed from source');
    await afterMutation();
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 flex-wrap items-center gap-2 px-3 py-2">
        <Input
          aria-label="Import from local directory"
          value={importDir()}
          placeholder="Local skill dir…"
          onInput={(e) => setImportDir(e.currentTarget.value)}
          class="h-8 w-56 text-code"
        />
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={busy() || importDir().trim() === ''}
          onClick={() => void runImport('Import', api.importLocalSkillDir(importDir().trim()))}
        >
          <span class="i-mdi-folder-download-outline size-4" aria-hidden="true" />
          <span>Import dir</span>
        </Button>
        <Input
          aria-label="Import from URL"
          value={importURL()}
          placeholder="https://…/SKILL.md"
          onInput={(e) => setImportURL(e.currentTarget.value)}
          class="h-8 w-56 text-code"
        />
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={busy() || importURL().trim() === ''}
          onClick={() => void runImport('Import', api.importSkillURL(importURL().trim()))}
        >
          <span class="i-mdi-link-plus size-4" aria-hidden="true" />
          <span>Import URL</span>
        </Button>
        <span class="flex-1" />
        <Button type="button" variant="primary" size="sm" onClick={() => setEditing('new')}>
          <span class="i-mdi-plus size-4" aria-hidden="true" />
          <span>New skill</span>
        </Button>
      </div>
      <Show when={runtimes().length > 0}>
        <p class="shrink-0 px-3 pb-1 text-meta text-muted" data-testid="runtime-skills">
          {runtimes().length} local runtime skill dirs found — import one to attach it to agents.
        </p>
      </Show>
      <div class="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        <Show
          when={!loading()}
          fallback={
            <div class="flex items-center justify-center py-10">
              <Spinner size="md" />
            </div>
          }
        >
          <Show
            when={skills().length > 0}
            fallback={
              <EmptyState
                title="No skills"
                hint="Create a SKILL.md skill or import one from disk or URL."
              />
            }
          >
            <div class="grid grid-cols-1 gap-2 md:grid-cols-2">
              <For each={skills()}>
                {(skill) => (
                  <Card data-testid={`skill-card-${skill.slug}`}>
                    <CardContent class="flex flex-col gap-2 p-3">
                      <div class="flex min-w-0 items-center gap-2">
                        <span class="truncate text-body-strong text-fg">{skill.name}</span>
                        <span class="truncate text-code text-muted">{skill.slug}</span>
                        <span class="flex-1" />
                        <Badge variant="neutral">{attached().get(skill.id) ?? 0} agents</Badge>
                        <Badge variant={skill.source_kind === 'manual' ? 'neutral' : 'info'}>
                          {skill.source_kind}
                        </Badge>
                      </div>
                      <Show when={skill.description !== ''}>
                        <p class="line-clamp-2 text-meta text-muted">{skill.description}</p>
                      </Show>
                      <div class="flex flex-wrap items-center gap-1">
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => setEditing(skill)}
                        >
                          <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
                          <span>Edit</span>
                        </Button>
                        <Show when={skill.source_kind === 'local' || skill.source_kind === 'url'}>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={busy()}
                            onClick={() => void handleRefresh(skill)}
                          >
                            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                            <span>Refresh</span>
                          </Button>
                        </Show>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => void handleDelete(skill)}
                        >
                          <span class="i-mdi-delete-outline size-3.5" aria-hidden="true" />
                          <span>Delete</span>
                        </Button>
                      </div>
                    </CardContent>
                  </Card>
                )}
              </For>
            </div>
          </Show>
        </Show>
      </div>
      <Show when={editing() !== null}>
        <SkillEditorDrawer
          skill={editingSkill()}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            void afterMutation();
          }}
        />
      </Show>
    </div>
  );
}
