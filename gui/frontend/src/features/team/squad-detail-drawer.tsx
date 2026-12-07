import { For, Show, createEffect, createSignal, on, splitProps, untrack, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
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
  type TeamSquad,
  type TeamSquadInput,
  type TeamSquadMember,
} from '../../lib/api';
import { TEAM_HANDOFF_MODES, slugifyName } from './team-model';

export interface SquadDetailDrawerProps {
  readonly squad: TeamSquad | null;
  readonly agents: readonly TeamAgent[];
  readonly onClose: () => void;
  readonly onSaved: () => void;
}

export function SquadDetailDrawer(props: SquadDetailDrawerProps): JSX.Element {
  const [local] = splitProps(props, ['squad', 'agents', 'onClose', 'onSaved']);
  const isNew = (): boolean => local.squad === null;
  // Snapshot the opened squad: the drawer is remounted for every open.
  const initial = untrack(() => local.squad);

  const [name, setName] = createSignal(initial?.name ?? '');
  const [slug, setSlug] = createSignal(initial?.slug ?? '');
  const [description, setDescription] = createSignal(initial?.description ?? '');
  const [instructions, setInstructions] = createSignal(initial?.instructions ?? '');
  const [handoff, setHandoff] = createSignal(initial?.handoff_mode ?? 'leader');
  const [leaderID, setLeaderID] = createSignal(initial?.leader_id ?? '');
  const [members, setMembers] = createSignal<readonly TeamSquadMember[]>([]);
  const [memberID, setMemberID] = createSignal('');
  const [memberRole, setMemberRole] = createSignal('');
  const [brief, setBrief] = createSignal<{ leader: string; members: string[] } | null>(null);
  const [briefLoading, setBriefLoading] = createSignal(false);
  const [saving, setSaving] = createSignal(false);

  const agentOptions = (): readonly { value: string; label: string }[] =>
    local.agents.map((a) => ({ value: a.id, label: `${a.name} (${a.slug})` }));

  const loadMembers = async (): Promise<void> => {
    if (local.squad === null) {
      return;
    }
    const result = await api.listSquadMembers(local.squad.id);
    if (result.isOk()) {
      setMembers(result.value);
    }
  };

  const loadBrief = async (): Promise<void> => {
    if (local.squad === null) {
      return;
    }
    setBriefLoading(true);
    const result = await api.previewSquadBriefs(local.squad.id);
    setBriefLoading(false);
    if (result.isErr()) {
      toast.error(`Brief preview failed: ${result.error.message}`);
      return;
    }
    setBrief({
      leader: result.value.leader_brief,
      members: (result.value.member_briefs ?? []).map((m) => m.brief),
    });
  };

  createEffect(
    on(
      () => local.squad?.id,
      () => {
        void loadMembers();
      },
    ),
  );

  const memberName = (member: TeamSquadMember): string => {
    if (member.member_type === 'human') {
      return member.role !== '' ? member.role : member.member_id;
    }
    const agent = local.agents.find((a) => a.id === member.member_id);
    return agent?.name ?? member.member_id;
  };

  const handleSave = async (): Promise<void> => {
    const finalSlug =
      slug().trim() !== '' ? slugifyName(slug(), 'squad') : slugifyName(name(), 'squad');
    const input: TeamSquadInput = {
      Slug: finalSlug,
      Name: name().trim() === '' ? finalSlug : name().trim(),
      Description: description().trim(),
      LeaderID: leaderID(),
      Instructions: instructions(),
      HandoffMode: handoff(),
    };
    setSaving(true);
    if (isNew()) {
      const result = await api.createSquad(input);
      setSaving(false);
      if (result.isErr()) {
        toast.error(`Create failed: ${result.error.message}`);
        return;
      }
      toast.success('Squad created');
      local.onSaved();
      return;
    }
    const id = local.squad?.id ?? '';
    const updated = await api.updateSquad(id, input);
    if (updated.isErr()) {
      setSaving(false);
      toast.error(`Save failed: ${updated.error.message}`);
      return;
    }
    if (leaderID() !== '' && leaderID() !== (local.squad?.leader_id ?? '')) {
      const lead = await api.setSquadLeader(id, leaderID());
      setSaving(false);
      if (lead.isErr()) {
        toast.error(`Leader change failed: ${lead.error.message}`);
        return;
      }
    } else {
      setSaving(false);
    }
    toast.success('Squad saved');
    local.onSaved();
  };

  const handleAddMember = async (): Promise<void> => {
    if (local.squad === null || memberID().trim() === '') {
      return;
    }
    const result = await api.addSquadMember(
      local.squad.id,
      'agent',
      memberID(),
      memberRole().trim(),
    );
    if (result.isErr()) {
      toast.error(`Add member failed: ${result.error.message}`);
      return;
    }
    setMemberID('');
    setMemberRole('');
    await loadMembers();
  };

  const handleRemoveMember = async (member: TeamSquadMember): Promise<void> => {
    if (local.squad === null) {
      return;
    }
    const result = await api.removeSquadMember(
      local.squad.id,
      member.member_type,
      member.member_id,
    );
    if (result.isErr()) {
      toast.error(`Remove failed: ${result.error.message}`);
      return;
    }
    await loadMembers();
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
          <DialogTitle>{isNew() ? 'New squad' : `Squad: ${local.squad?.name ?? ''}`}</DialogTitle>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-4">
          <section class="flex flex-col gap-2">
            <SectionLabel>Identity</SectionLabel>
            <div class="grid grid-cols-2 gap-2">
              <Input
                aria-label="Squad name"
                value={name()}
                placeholder="Delivery Squad"
                onInput={(e) => setName(e.currentTarget.value)}
              />
              <Input
                aria-label="Squad slug"
                value={slug()}
                placeholder="delivery-squad"
                onInput={(e) => setSlug(e.currentTarget.value)}
              />
            </div>
            <Textarea
              aria-label="Squad description"
              value={description()}
              placeholder="What this squad delivers"
              onInput={(e) => setDescription(e.currentTarget.value)}
              class="min-h-16"
            />
          </section>
          <section class="flex flex-col gap-2">
            <SectionLabel>Leader and collaboration</SectionLabel>
            <SelectField
              aria-label="Squad leader"
              value={leaderID()}
              onChange={setLeaderID}
              options={[{ value: '', label: 'Unassigned' }, ...agentOptions()]}
            />
            <SelectField
              aria-label="Handoff mode"
              value={handoff()}
              onChange={setHandoff}
              options={TEAM_HANDOFF_MODES.map((m) => ({ value: m.value, label: m.label }))}
            />
            <Show when={handoff() === 'direct'}>
              <p class="rounded-card bg-warning-bg px-3 py-1.5 text-meta text-warning">
                Direct mode escalates to the Lead on 3 back-and-forth rounds, 20 handoffs per 24h,
                worker failure, or a missing next owner.
              </p>
            </Show>
            <Textarea
              aria-label="Squad instructions"
              value={instructions()}
              placeholder="Routing and escalation rules"
              onInput={(e) => setInstructions(e.currentTarget.value)}
              class="min-h-20"
            />
          </section>
          <Show when={!isNew()}>
            <section class="flex flex-col gap-2">
              <SectionLabel>Members and roles</SectionLabel>
              <For each={members()}>
                {(member) => (
                  <div class="flex items-center gap-2 rounded-card border border-line px-3 py-1.5">
                    <Badge variant={member.member_type === 'human' ? 'info' : 'neutral'}>
                      {member.member_type}
                    </Badge>
                    <span class="min-w-0 flex-1 truncate text-body text-fg">
                      {memberName(member)}
                    </span>
                    <Show when={member.role !== ''}>
                      <span class="truncate text-code text-muted">{member.role}</span>
                    </Show>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      aria-label={`Remove ${memberName(member)}`}
                      onClick={() => void handleRemoveMember(member)}
                    >
                      <span class="i-mdi-close size-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                )}
              </For>
              <div class="grid grid-cols-[1fr_auto] items-center gap-2">
                <SelectField
                  aria-label="Member agent"
                  value={memberID()}
                  onChange={setMemberID}
                  options={[{ value: '', label: 'Pick agent…' }, ...agentOptions()]}
                />
                <Input
                  aria-label="Member role"
                  value={memberRole()}
                  placeholder="Role (optional)"
                  onInput={(e) => setMemberRole(e.currentTarget.value)}
                  class="w-36"
                />
              </div>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={memberID() === ''}
                onClick={() => void handleAddMember()}
              >
                <span class="i-mdi-plus size-3.5" aria-hidden="true" />
                <span>Add member</span>
              </Button>
            </section>
            <section class="flex flex-col gap-2">
              <SectionLabel>Brief preview</SectionLabel>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={briefLoading()}
                onClick={() => void loadBrief()}
              >
                <Show when={briefLoading()} fallback={<span>Preview briefs</span>}>
                  <Spinner size="md" />
                </Show>
              </Button>
              <Show when={brief() !== null}>
                <pre class="max-h-64 overflow-y-auto whitespace-pre-wrap rounded-card border border-line bg-sunken p-3 text-code text-fg">
                  {brief()?.leader ?? ''}
                </pre>
                <For each={brief()?.members ?? []}>
                  {(text) => (
                    <pre class="max-h-48 overflow-y-auto whitespace-pre-wrap rounded-card border border-line bg-sunken p-3 text-code text-muted">
                      {text}
                    </pre>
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
