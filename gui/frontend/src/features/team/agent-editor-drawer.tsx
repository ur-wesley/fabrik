import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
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
import { api, type TeamAgent, type TeamAgentInput, type TeamSkill } from '../../lib/api';
import { ACP_THINKING_OPTIONS, CANVAS_ACCESS_MODES } from '../../types/canvas';
import { TEAM_AGENT_ROLES, TEAM_PROVIDERS, slugifyName } from './team-model';

export interface AgentEditorDrawerProps {
  readonly agent: TeamAgent | null;
  readonly onClose: () => void;
  readonly onSaved: () => void;
}

function startersOf(agent: TeamAgent | null): string[] {
  const raw = agent?.conversation_starters ?? [];
  const out = [...raw].slice(0, 3);
  while (out.length < 3) {
    out.push('');
  }
  return out;
}

export function AgentEditorDrawer(props: AgentEditorDrawerProps): JSX.Element {
  const [local] = splitProps(props, ['agent', 'onClose', 'onSaved']);
  const isNew = (): boolean => local.agent === null;
  // Snapshot the opened agent: the drawer is remounted for every open.
  const initial = untrack(() => local.agent);

  const [name, setName] = createSignal(initial?.name ?? '');
  const [slug, setSlug] = createSignal(initial?.slug ?? '');
  const [description, setDescription] = createSignal(initial?.description ?? '');
  const [instructions, setInstructions] = createSignal(initial?.instructions ?? '');
  const [starters, setStarters] = createSignal<string[]>(startersOf(initial));
  const [provider, setProvider] = createSignal(initial?.provider ?? 'opencode');
  const [model, setModel] = createSignal(initial?.model ?? '');
  const [thinking, setThinking] = createSignal(initial?.thinking_level ?? 'auto');
  const [access, setAccess] = createSignal(initial?.access_mode ?? 'full');
  const [role, setRole] = createSignal(initial?.role ?? 'teammate');
  const [skills, setSkills] = createSignal<readonly TeamSkill[]>([]);
  const [enabledSkills, setEnabledSkills] = createSignal<ReadonlySet<string>>(new Set());
  const [saving, setSaving] = createSignal(false);

  createEffect(
    on(
      () => local.agent?.id,
      () => {
        void api.listSkills().then((result) => {
          if (result.isOk()) {
            setSkills(result.value);
          }
        });
        const id = local.agent?.id;
        if (id !== undefined && id !== '') {
          void api.listAgentSkills(id).then((result) => {
            if (result.isOk()) {
              setEnabledSkills(
                new Set(result.value.filter((b) => b.enabled).map((b) => b.skill_id)),
              );
            }
          });
        }
      },
    ),
  );

  const setStarter = (index: number, value: string): void => {
    setStarters((prev) => prev.map((item, i) => (i === index ? value : item)));
  };

  const cleanStarters = createMemo(() =>
    starters()
      .map((s) => s.trim())
      .filter((s) => s !== '')
      .slice(0, 3),
  );

  const toggleSkill = async (skillID: string, enabled: boolean): Promise<void> => {
    const id = local.agent?.id;
    if (id === undefined || id === '') {
      return;
    }
    const result = await api.setAgentSkillEnabled(id, skillID, enabled);
    if (result.isErr()) {
      toast.error(`Skill toggle failed: ${result.error.message}`);
      return;
    }
    setEnabledSkills((prev) => {
      const next = new Set(prev);
      if (enabled) {
        next.add(skillID);
      } else {
        next.delete(skillID);
      }
      return next;
    });
  };

  const handleSave = async (): Promise<void> => {
    const finalSlug =
      slug().trim() !== '' ? slugifyName(slug(), 'agent') : slugifyName(name(), 'agent');
    const input: TeamAgentInput = {
      Slug: finalSlug,
      Name: name().trim() === '' ? finalSlug : name().trim(),
      Avatar: local.agent?.avatar ?? '',
      Description: description().trim(),
      Instructions: instructions(),
      ConversationStarters: cleanStarters(),
      Role: role(),
      BuiltinTemplate: local.agent?.builtin_template ?? '',
      Provider: provider(),
      Model: model().trim(),
      ThinkingLevel: thinking(),
      AccessMode: access(),
      MaxConcurrentRuns: local.agent?.max_concurrent_runs ?? 1,
      CustomEnv: null,
      ExtraArgs: null,
      MCPOverrides: null,
      DisabledLocalSkills: null,
    };
    setSaving(true);
    const result = isNew()
      ? await api.createAgent(input)
      : await api.updateAgent(local.agent?.id ?? '', input);
    setSaving(false);
    if (result.isErr()) {
      toast.error(`Save failed: ${result.error.message}`);
      return;
    }
    toast.success(isNew() ? 'Agent created' : 'Agent saved');
    local.onSaved();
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
          <DialogTitle>{isNew() ? 'New agent' : `Edit ${local.agent?.name ?? ''}`}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-4">
          <section class="flex flex-col gap-2">
            <SectionLabel>Identity and instructions</SectionLabel>
            <div class="grid grid-cols-2 gap-2">
              <Input
                aria-label="Agent name"
                value={name()}
                placeholder="Builder"
                onInput={(e) => setName(e.currentTarget.value)}
              />
              <Input
                aria-label="Agent slug"
                value={slug()}
                placeholder="builder"
                onInput={(e) => setSlug(e.currentTarget.value)}
              />
            </div>
            <Textarea
              aria-label="Agent description"
              value={description()}
              placeholder="What this teammate does"
              onInput={(e) => setDescription(e.currentTarget.value)}
              class="min-h-16"
            />
            <Textarea
              aria-label="Agent instructions"
              value={instructions()}
              placeholder="System instructions for this agent"
              onInput={(e) => setInstructions(e.currentTarget.value)}
              class="min-h-24"
            />
            <SectionLabel>Conversation starters (up to 3)</SectionLabel>
            <For each={starters()}>
              {(starter, index) => (
                <Input
                  aria-label={`Conversation starter ${index() + 1}`}
                  value={starter}
                  placeholder={`Starter ${index() + 1}`}
                  onInput={(e) => setStarter(index(), e.currentTarget.value)}
                />
              )}
            </For>
          </section>
          <section class="flex flex-col gap-2">
            <SectionLabel>Provider and model</SectionLabel>
            <div class="grid grid-cols-2 gap-2">
              <SelectField
                aria-label="Provider"
                value={provider()}
                onChange={setProvider}
                options={TEAM_PROVIDERS.map((p) => ({ value: p.value, label: p.label }))}
              />
              <SelectField
                aria-label="Role"
                value={role()}
                onChange={setRole}
                options={TEAM_AGENT_ROLES.map((p) => ({ value: p.value, label: p.label }))}
              />
              <SelectField
                aria-label="Thinking level"
                value={thinking()}
                onChange={setThinking}
                options={ACP_THINKING_OPTIONS.map((o) => ({ value: o.value, label: o.label }))}
              />
              <SelectField
                aria-label="Access mode"
                value={access()}
                onChange={setAccess}
                options={CANVAS_ACCESS_MODES.map((o) => ({ value: o.id, label: o.label }))}
              />
            </div>
            <Input
              aria-label="Model"
              value={model()}
              placeholder="provider:model override, empty for default"
              onInput={(e) => setModel(e.currentTarget.value)}
            />
          </section>
          <Show when={!isNew()}>
            <section class="flex flex-col gap-2">
              <SectionLabel>Skills</SectionLabel>
              <Show
                when={skills().length > 0}
                fallback={<p class="text-meta text-muted">No skills yet.</p>}
              >
                <For each={skills()}>
                  {(skill) => (
                    <label class="flex items-center gap-2 rounded-card border border-line px-3 py-2">
                      <Switch
                        aria-label={`Enable skill ${skill.name}`}
                        checked={enabledSkills().has(skill.id)}
                        onChange={(checked) => void toggleSkill(skill.id, checked)}
                      />
                      <span class="min-w-0 flex-1 truncate text-body text-fg">{skill.name}</span>
                      <span class="truncate text-code text-muted">{skill.slug}</span>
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
