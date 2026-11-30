import { splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { MODE_LABEL, type FlowMode } from '../chats/build-flow/flow-gates';
import { useWorkflowPrefs } from '../../stores/workflow-prefs';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

const FLOW_MODES: readonly FlowMode[] = ['manual', 'guided', 'autopilot'];

const MODE_OPTIONS: readonly SelectFieldOption[] = FLOW_MODES.map((mode) => ({
  value: mode,
  label: MODE_LABEL[mode],
}));

const FLOW_BAR_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'auto', label: 'Auto' },
  { value: 'always', label: 'Always' },
  { value: 'never', label: 'Never' },
];

const TYPE2_RANGE = { min: 50, max: 100 } as const;
const AUTO_BUILD_RANGE = { min: 1, max: 20 } as const;
const COUNTDOWN_RANGE = { min: 0, max: 30 } as const;

const EXPLAINER =
  'Guided: the decision model advances reversible (Type-2) steps on its own and asks you for risky (Type-1) ones. Builds always ask unless Autopilot.';

const SEARCH_KEYWORDS = [
  'workflow',
  'flow',
  'gates',
  'default mode',
  'manual',
  'guided',
  'autopilot',
  'type-2 confidence threshold',
  'auto-build task limit',
  'countdown',
  'reset',
].join(' ');

function clampInt(value: number, range: { readonly min: number; readonly max: number }): number {
  return Math.min(range.max, Math.max(range.min, Math.round(value)));
}

export function WorkflowGatesCard(props: { readonly class?: string }): JSX.Element {
  const [local] = splitProps(props, ['class']);
  const store = useWorkflowPrefs();

  const commitNumber = (
    raw: string,
    range: { readonly min: number; readonly max: number },
    patchKey: 'type2Threshold' | 'autoBuildMaxTasks' | 'countdownSec',
    input: HTMLInputElement,
  ): void => {
    const parsed = Number.parseInt(raw.trim(), 10);
    if (!Number.isFinite(parsed)) {
      input.value = String(store.prefs()[patchKey]);
      return;
    }
    const clamped = clampInt(parsed, range);
    input.value = String(clamped);
    store.update({ [patchKey]: clamped });
  };

  return (
    <div class={local.class} data-testid="settings-workflow-gates">
      <GroupLabel>Workflow</GroupLabel>
      <SettingCard>
        <SettingRow
          label="Default mode"
          hint="Flow mode for threads that have not picked their own"
          searchKeywords={`${SEARCH_KEYWORDS} ${MODE_OPTIONS.map((o) => o.label).join(' ')}`}
        >
          <SelectField
            value={store.prefs().defaultMode}
            onChange={(value) => {
              if (value === 'manual' || value === 'guided' || value === 'autopilot') {
                store.update({ defaultMode: value });
              }
            }}
            options={MODE_OPTIONS}
            aria-label="Default workflow mode"
            data-testid="workflow-default-mode"
            class="w-40"
          />
        </SettingRow>
        <SettingRow
          label="Build flow bar"
          hint="Auto shows the stage bar only once a chat has a plan, pending changes or runs."
          searchKeywords="build flow bar stage bar visibility auto always never"
        >
          <SelectField
            value={store.prefs().flowBar}
            onChange={(value) => {
              if (value === 'auto' || value === 'always' || value === 'never') {
                store.update({ flowBar: value });
              }
            }}
            options={FLOW_BAR_OPTIONS}
            aria-label="Build flow bar"
            data-testid="workflow-flow-bar"
            class="w-40"
          />
        </SettingRow>
        <SettingRow
          label="Type-2 confidence threshold"
          hint="Minimum confidence (50-100) before the decision model advances a reversible step"
          searchKeywords="type2 type 2 confidence threshold"
        >
          <Input
            type="number"
            min={TYPE2_RANGE.min}
            max={TYPE2_RANGE.max}
            step={1}
            value={String(store.prefs().type2Threshold)}
            aria-label="Type-2 confidence threshold"
            data-testid="workflow-type2-threshold"
            class="h-9 w-24 text-right text-code tabular-nums"
            onChange={(e) => {
              commitNumber(e.currentTarget.value, TYPE2_RANGE, 'type2Threshold', e.currentTarget);
            }}
          />
        </SettingRow>
        <SettingRow
          label="Auto-build task limit"
          hint="Most tasks an autopilot build may run unattended (1-20)"
          searchKeywords="auto build autobuild task limit max tasks"
        >
          <Input
            type="number"
            min={AUTO_BUILD_RANGE.min}
            max={AUTO_BUILD_RANGE.max}
            step={1}
            value={String(store.prefs().autoBuildMaxTasks)}
            aria-label="Auto-build task limit"
            data-testid="workflow-auto-build-limit"
            class="h-9 w-24 text-right text-code tabular-nums"
            onChange={(e) => {
              commitNumber(
                e.currentTarget.value,
                AUTO_BUILD_RANGE,
                'autoBuildMaxTasks',
                e.currentTarget,
              );
            }}
          />
        </SettingRow>
        <SettingRow
          label="Countdown (seconds)"
          hint="Pause before an auto gate proceeds, so you can intervene (0-30)"
          searchKeywords="countdown seconds delay"
        >
          <Input
            type="number"
            min={COUNTDOWN_RANGE.min}
            max={COUNTDOWN_RANGE.max}
            step={1}
            value={String(store.prefs().countdownSec)}
            aria-label="Countdown in seconds"
            data-testid="workflow-countdown"
            class="h-9 w-24 text-right text-code tabular-nums"
            onChange={(e) => {
              commitNumber(e.currentTarget.value, COUNTDOWN_RANGE, 'countdownSec', e.currentTarget);
            }}
          />
        </SettingRow>
        <SettingRow label="Reset to defaults" hint="Restore the workflow settings above">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            data-testid="workflow-reset"
            onClick={() => {
              store.reset();
            }}
          >
            Reset to defaults
          </Button>
        </SettingRow>
        <p class="px-4 py-3 text-meta text-muted" data-testid="workflow-explainer">
          {EXPLAINER}
        </p>
      </SettingCard>
    </div>
  );
}
