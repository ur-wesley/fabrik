import type { JSX } from 'solid-js';
import { Switch } from '../../components/ui/switch';
import { getComposerPrefsStore } from '../../stores/composer-prefs';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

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
      </SettingCard>
    </div>
  );
}
