import { createEffect, createMemo, createSignal, type JSX } from 'solid-js';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { api, type TeamAgent, type TeamSquad } from '../../lib/api';
import { SettingRow } from './settings-ui';

export interface ProjectLeadFieldsProps {
  readonly repo: string;
  readonly saving: boolean;
  readonly leadType: string;
  readonly leadID: string;
  readonly autoTriage: boolean;
  readonly defaultAgent: string;
  readonly onLeadChange: (value: string) => void;
  readonly onAutoTriage: (value: boolean) => void;
  readonly onDefaultAgent: (value: string) => void;
}

/** Project lead picker, auto-triage toggle, and default agent select. */
export function ProjectLeadFields(props: ProjectLeadFieldsProps): JSX.Element {
  const [teamAgents, setTeamAgents] = createSignal<readonly TeamAgent[]>([]);
  const [teamSquads, setTeamSquads] = createSignal<readonly TeamSquad[]>([]);

  createEffect(() => {
    if (props.repo === '') {
      setTeamAgents([]);
      setTeamSquads([]);
      return;
    }
    void api.listAgents(false).then((result) => {
      if (result.isOk()) {
        setTeamAgents(result.value);
      }
    });
    void api.listSquads(false).then((result) => {
      if (result.isOk()) {
        setTeamSquads(result.value);
      }
    });
  });

  const leadPickerValue = createMemo(() => {
    if ((props.leadType === 'agent' || props.leadType === 'squad') && props.leadID !== '') {
      return `${props.leadType}:${props.leadID}`;
    }
    return '';
  });

  const leadPickerOptions = createMemo(() => [
    { value: '', label: 'None' },
    ...teamAgents().map((a) => ({ value: `agent:${a.slug}`, label: `Agent — ${a.name}` })),
    ...teamSquads().map((s) => ({ value: `squad:${s.slug}`, label: `Squad — ${s.name}` })),
  ]);

  const agentOptions = createMemo(() => [
    { value: '', label: 'Inherit workspace default' },
    ...teamAgents().map((a) => ({ value: a.slug, label: a.name })),
  ]);

  return (
    <>
      <SettingRow
        label="Project lead"
        hint="Agent or squad that auto-triages unassigned issues and owns delivery"
        searchKeywords="lead triage agent squad delivery"
      >
        <SelectField
          aria-label="Project lead"
          value={leadPickerValue()}
          onChange={props.onLeadChange}
          options={leadPickerOptions()}
          disabled={props.saving}
          class="w-full max-w-60"
        />
      </SettingRow>
      <SettingRow
        label="Auto-triage unassigned issues"
        hint="Non-backlog issues without an assignee go to the project lead"
        searchKeywords="triage auto assign lead"
      >
        <Switch
          aria-label="Auto-triage unassigned issues"
          checked={props.autoTriage}
          disabled={props.saving}
          onChange={props.onAutoTriage}
        />
      </SettingRow>
      <SettingRow
        label="Default agent"
        hint="Agent used when starting sessions in this project"
        searchKeywords="agent default"
      >
        <SelectField
          aria-label="Default agent"
          value={props.defaultAgent}
          onChange={props.onDefaultAgent}
          options={agentOptions()}
          disabled={props.saving}
          class="w-full max-w-60"
        />
      </SettingRow>
    </>
  );
}
