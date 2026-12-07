import { For, Show, createEffect, createSignal, on, splitProps, untrack, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Spinner } from '../../components/ui/spinner';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { SectionLabel } from '../../components/ui/section-label';
import {
  api,
  type TeamAgent,
  type TeamSkill,
  type TeamSkillFile,
  type TeamSkillInput,
} from '../../lib/api';
import { slugifyName } from './team-model';

export interface SkillEditorDrawerProps {
  readonly skill: TeamSkill | null;
  readonly onClose: () => void;
  readonly onSaved: () => void;
}

export function SkillEditorDrawer(props: SkillEditorDrawerProps): JSX.Element {
  const [local] = splitProps(props, ['skill', 'onClose', 'onSaved']);
  const isNew = (): boolean => local.skill === null;
  // Snapshot the opened skill: the drawer is remounted for every open.
  const initial = untrack(() => local.skill);

  const [name, setName] = createSignal(initial?.name ?? '');
  const [slug, setSlug] = createSignal(initial?.slug ?? '');
  const [description, setDescription] = createSignal(initial?.description ?? '');
  const [content, setContent] = createSignal(initial?.content ?? '# Skill\n');
  const [files, setFiles] = createSignal<readonly TeamSkillFile[]>([]);
  const [agents, setAgents] = createSignal<readonly TeamAgent[]>([]);
  const [attached, setAttached] = createSignal<ReadonlySet<string>>(new Set());
  const [newPath, setNewPath] = createSignal('');
  const [newContent, setNewContent] = createSignal('');
  const [saving, setSaving] = createSignal(false);

  const loadFiles = async (): Promise<void> => {
    if (local.skill === null) {
      return;
    }
    const [fRes, aRes] = await Promise.all([
      api.listSkillFiles(local.skill.id),
      api.listAgents(true),
    ]);
    if (fRes.isOk()) {
      setFiles(fRes.value);
    }
    if (aRes.isOk()) {
      setAgents(aRes.value);
      const bound = await api.listSkillAgents(local.skill.id);
      if (bound.isOk()) {
        const byAgent = new Map(bound.value.map((b) => [b.agent_id, b.enabled]));
        setAttached(new Set(aRes.value.filter((a) => byAgent.get(a.id) === true).map((a) => a.id)));
      }
    }
  };

  createEffect(
    on(
      () => local.skill?.id,
      () => {
        void loadFiles();
      },
    ),
  );

  const handleSave = async (): Promise<void> => {
    const finalSlug =
      slug().trim() !== '' ? slugifyName(slug(), 'skill') : slugifyName(name(), 'skill');
    const input: TeamSkillInput = {
      Slug: finalSlug,
      Name: name().trim() === '' ? finalSlug : name().trim(),
      Description: description().trim(),
      Content: content(),
      SourceKind: local.skill?.source_kind ?? 'manual',
      SourceURL: local.skill?.source_url ?? '',
      Revision: local.skill?.revision ?? '',
    };
    setSaving(true);
    const result = isNew()
      ? await api.createSkill(input)
      : await api.updateSkill(local.skill?.id ?? '', input);
    setSaving(false);
    if (result.isErr()) {
      toast.error(`Save failed: ${result.error.message}`);
      return;
    }
    toast.success(isNew() ? 'Skill created' : 'Skill saved');
    local.onSaved();
  };

  const handleUpsertFile = async (): Promise<void> => {
    if (local.skill === null || newPath().trim() === '') {
      return;
    }
    const result = await api.upsertSkillFile(local.skill.id, newPath().trim(), newContent());
    if (result.isErr()) {
      toast.error(`File save failed: ${result.error.message}`);
      return;
    }
    setNewPath('');
    setNewContent('');
    await loadFiles();
  };

  const handleDeleteFile = async (relPath: string): Promise<void> => {
    if (local.skill === null) {
      return;
    }
    const result = await api.deleteSkillFile(local.skill.id, relPath);
    if (result.isErr()) {
      toast.error(`Delete failed: ${result.error.message}`);
      return;
    }
    await loadFiles();
  };

  const toggleAgent = async (agentID: string, enabled: boolean): Promise<void> => {
    if (local.skill === null) {
      return;
    }
    const result = await api.setAgentSkillEnabled(agentID, local.skill.id, enabled);
    if (result.isErr()) {
      toast.error(`Toggle failed: ${result.error.message}`);
      return;
    }
    setAttached((prev) => {
      const next = new Set(prev);
      if (enabled) {
        next.add(agentID);
      } else {
        next.delete(agentID);
      }
      return next;
    });
  };

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) local.onClose();
      }}
    >
      <DialogContent size="lg">
        <DialogHeader>
          <DialogTitle>{isNew() ? 'New skill' : `Skill: ${local.skill?.name ?? ''}`}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-4">
          <section class="flex flex-col gap-2">
            <SectionLabel>Identity</SectionLabel>
            <div class="grid grid-cols-2 gap-2">
              <Input
                aria-label="Skill name"
                value={name()}
                placeholder="Code Review"
                onInput={(e) => setName(e.currentTarget.value)}
              />
              <Input
                aria-label="Skill slug"
                value={slug()}
                placeholder="code-review"
                onInput={(e) => setSlug(e.currentTarget.value)}
              />
            </div>
            <Input
              aria-label="Skill description"
              value={description()}
              placeholder="When and how to use this skill"
              onInput={(e) => setDescription(e.currentTarget.value)}
            />
            <Textarea
              aria-label="SKILL.md content"
              value={content()}
              onInput={(e) => setContent(e.currentTarget.value)}
              class="min-h-40 font-mono"
            />
          </section>
          <Show when={!isNew()}>
            <section class="flex flex-col gap-2">
              <SectionLabel>Supporting files</SectionLabel>
              <For each={files()}>
                {(file) => (
                  <div class="flex items-center gap-2 rounded-card border border-line px-3 py-1.5">
                    <span class="min-w-0 flex-1 truncate text-code text-fg">{file.rel_path}</span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label={`Delete file ${file.rel_path}`}
                      onClick={() => void handleDeleteFile(file.rel_path)}
                    >
                      <span class="i-mdi-delete-outline size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                )}
              </For>
              <div class="grid grid-cols-[160px_1fr] gap-2">
                <Input
                  aria-label="New file path"
                  value={newPath()}
                  placeholder="path/to/file.md"
                  onInput={(e) => setNewPath(e.currentTarget.value)}
                />
                <Input
                  aria-label="New file content"
                  value={newContent()}
                  placeholder="Content (single line ok)"
                  onInput={(e) => setNewContent(e.currentTarget.value)}
                />
              </div>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={newPath().trim() === ''}
                onClick={() => void handleUpsertFile()}
              >
                <span class="i-mdi-plus size-3.5" aria-hidden="true" />
                <span>Save file</span>
              </Button>
            </section>
            <section class="flex flex-col gap-2">
              <SectionLabel>Attached agents</SectionLabel>
              <Show
                when={agents().length > 0}
                fallback={<p class="text-meta text-muted">No agents yet.</p>}
              >
                <For each={agents()}>
                  {(agent) => (
                    <label class="flex items-center gap-2 rounded-card border border-line px-3 py-1.5">
                      <Switch
                        aria-label={`Attach skill to ${agent.name}`}
                        checked={attached().has(agent.id)}
                        onChange={(checked) => void toggleAgent(agent.id, checked)}
                      />
                      <span class="min-w-0 flex-1 truncate text-body text-fg">{agent.name}</span>
                      <span class="truncate text-code text-muted">{agent.slug}</span>
                    </label>
                  )}
                </For>
              </Show>
            </section>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button type="button" variant="ghost" size="sm" onClick={local.onClose}>
            Cancel
          </Button>
          <Button
            type="button"
            variant="primary"
            size="sm"
            disabled={saving() || name().trim() === ''}
            onClick={() => void handleSave()}
          >
            <Show when={saving()} fallback={<span>Save</span>}>
              <Spinner size="md" />
            </Show>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
