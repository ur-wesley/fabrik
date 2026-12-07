import { For, type JSX } from 'solid-js';
import { getHandoffForStatus, handoffLabel, type ColumnHandoffRule } from '../../lib/api';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';
import { ColumnHandoffTrigger, laneHandoffStatus } from '../tasks/column-handoff-popover';
import { TASK_LANES } from '../tasks/task-model';

export interface ProjectHandoffsSectionProps {
  readonly handoffs: readonly ColumnHandoffRule[];
  readonly saving: boolean;
  readonly onSave: (rule: ColumnHandoffRule | null, status: string) => void;
}

/** Workflow column handoffs editor: one trigger per kanban lane, saved to `[workflow].handoffs`. */
export function ProjectHandoffsSection(props: ProjectHandoffsSectionProps): JSX.Element {
  return (
    <div class="mt-6">
      <GroupLabel>Workflow Column Handoffs</GroupLabel>
      <SettingCard>
        <For each={TASK_LANES}>
          {(lane) => (
            <SettingRow
              label={lane.label}
              hint={handoffLabel(getHandoffForStatus(props.handoffs, laneHandoffStatus(lane.key)))}
              searchKeywords="workflow column handoff kanban agent squad lead"
            >
              <ColumnHandoffTrigger
                lane={lane.key}
                rule={getHandoffForStatus(props.handoffs, laneHandoffStatus(lane.key))}
                saving={props.saving}
                onSave={(rule) => props.onSave(rule, laneHandoffStatus(lane.key))}
              />
            </SettingRow>
          )}
        </For>
      </SettingCard>
      <p class="mt-2 px-1 text-meta text-muted">
        Runs when a card enters the column. Saved to
        <code class="text-code"> [workflow].handoffs</code> in
        <code class="text-code"> .fabrik/config.toml</code>.
      </p>
    </div>
  );
}
