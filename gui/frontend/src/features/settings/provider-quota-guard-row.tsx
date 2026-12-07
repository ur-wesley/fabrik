import type { JSX } from 'solid-js';
import { SelectField } from '../../components/ui/select';
import type { CanvasACPProviderConfig } from '../../types/canvas';
import { normalizeQuotaGuardPercent, quotaGuardOptions } from './provider-config-helpers';
import { SettingRow } from './settings-ui';

export interface ProviderQuotaGuardRowProps {
  readonly title: string;
  readonly cfg: CanvasACPProviderConfig;
  readonly saving: boolean;
  readonly onChange: (percent: number) => void;
}

/** Per-provider "Pause queue below quota" control. Saves through the provider's config. */
export function ProviderQuotaGuardRow(props: ProviderQuotaGuardRowProps): JSX.Element {
  const percent = (): number => normalizeQuotaGuardPercent(props.cfg.quota_guard_min_percent);
  return (
    <SettingRow
      label="Pause queue below quota"
      hint="Queued jobs for this provider wait until the quota resets when any time window drops below this level. Unknown quota never blocks."
      searchKeywords="quota guard pause queue limit"
    >
      <SelectField
        value={String(percent())}
        onChange={(value) => {
          props.onChange(normalizeQuotaGuardPercent(Number(value)));
        }}
        options={quotaGuardOptions(percent())}
        disabled={props.saving}
        aria-label={`${props.title} pause queue below quota`}
        data-testid="quota-guard-select"
        class="w-64"
      />
    </SettingRow>
  );
}
