import type { JSX } from 'solid-js';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import { getComposerPrefsStore, type FollowUpBehavior } from '../../stores/composer-prefs';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

const FOLLOW_UP_OPTIONS: readonly { readonly value: FollowUpBehavior; readonly label: string }[] = [
  { value: 'queue', label: 'Queue' },
  { value: 'steer', label: 'Steer' },
];

function isFollowUpBehavior(value: string): value is FollowUpBehavior {
  return value === 'queue' || value === 'steer';
}

export function ComposerPrefsCard(): JSX.Element {
  const composerPrefs = getComposerPrefsStore();
  return (
    <div>
      <GroupLabel>Composer</GroupLabel>
      <SettingCard>
        <SettingRow
          label="Markdown in composer"
          hint="Style markdown and continue lists while typing in chat."
          searchKeywords="composer markdown list lists bullet numbered style highlight chat"
        >
          <Switch
            checked={composerPrefs.prefs().markdown}
            onChange={(next) => composerPrefs.setMarkdown(next)}
            aria-label="Markdown in composer"
          />
        </SettingRow>
        <SettingRow
          label="Follow-up while running"
          hint="Queue waits for the active turn to finish; Steer injects into the live turn when supported. Hold the modifier key + Enter to invert for one message."
          searchKeywords="composer queue steer follow-up running turn"
        >
          <SegmentedControl
            size="sm"
            value={composerPrefs.prefs().followUpBehavior}
            onChange={(next) => {
              if (isFollowUpBehavior(next)) {
                composerPrefs.setFollowUpBehavior(next);
              }
            }}
            options={FOLLOW_UP_OPTIONS}
            aria-label="Follow-up while running"
          />
        </SettingRow>
      </SettingCard>
    </div>
  );
}
