import { Show, createSignal, onMount, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
import { Switch } from '../../components/ui/switch';
import { api } from '../../lib/api';
import {
  acpProviderLabel,
  CANVAS_ACP_PROVIDERS,
  normalizeCanvasACPProvider,
} from '../../types/canvas';
import { markIdeasSettingsChanged } from '../../stores/ideas-settings-version';
import type { IdeaAIStatusView, IdeaSettings } from '../../types/ideas';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

function providerOptions(
  configured: string,
): readonly { readonly value: string; readonly label: string }[] {
  const options: { readonly value: string; readonly label: string }[] = [
    { value: '', label: 'Global default' },
  ];
  for (const entry of CANVAS_ACP_PROVIDERS) {
    const value = normalizeCanvasACPProvider(entry);
    options.push({ value, label: acpProviderLabel(value) });
  }
  const clean = configured.trim();
  if (clean !== '' && !options.some((option) => option.value === clean)) {
    options.push({ value: clean, label: acpProviderLabel(clean) });
  }
  return options;
}

function clampDailyLimit(raw: string): number {
  const parsed = Number.parseInt(raw, 10);
  if (!Number.isFinite(parsed)) {
    return 0;
  }
  return Math.min(1000, Math.max(0, parsed));
}

/** Settings card for the background AI of the Ideas map. */
export function IdeasSettingsCard(): JSX.Element {
  const [status, setStatus] = createSignal<IdeaAIStatusView | null>(null);
  const [loading, setLoading] = createSignal(true);
  const [saving, setSaving] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [limitDraft, setLimitDraft] = createSignal('');
  const [modelDraft, setModelDraft] = createSignal('');

  const load = async (): Promise<void> => {
    const result = await api.ideasAIStatus();
    if (result.isErr()) {
      setError(result.error.message);
      setLoading(false);
      return;
    }
    setError(null);
    setStatus(result.value);
    setLimitDraft(String(result.value.settings.daily_limit));
    setModelDraft(result.value.settings.model);
    setLoading(false);
  };

  onMount(() => {
    void load();
  });

  const save = async (patch: Partial<IdeaSettings>): Promise<void> => {
    const current = status();
    if (current === null || saving()) {
      return;
    }
    setSaving(true);
    const result = await api.ideasSaveSettings({ ...current.settings, ...patch });
    setSaving(false);
    if (result.isErr()) {
      setError(result.error.message);
      return;
    }
    markIdeasSettingsChanged();
    await load();
  };

  const settings = (): IdeaSettings | null => status()?.settings ?? null;

  return (
    <div class="mt-6" data-testid="settings-ideas">
      <div class="mb-2 flex items-center justify-between gap-2">
        <GroupLabel>Ideas background AI</GroupLabel>
        <Show when={status() !== null}>
          <Badge variant={status()?.settings.ai_enabled ? 'success' : 'neutral'}>
            {status()?.settings.ai_enabled ? 'on' : 'off'}
          </Badge>
        </Show>
      </div>
      <Show
        when={!loading()}
        fallback={
          <div class="surface-card flex items-center gap-2 rounded-card px-4 py-3 text-meta text-muted">
            <Spinner size="sm" /> Loading ideas AI settings…
          </div>
        }
      >
        <Show when={settings()}>
          {(current) => (
            <SettingCard>
              <SettingRow
                label="Background AI"
                hint="Tag and connect ideas quietly after you stop typing"
                searchKeywords="ideas background ai tagging links"
              >
                <Switch
                  aria-label="Background AI for ideas"
                  checked={current().ai_enabled}
                  disabled={saving()}
                  onChange={(checked) => void save({ ai_enabled: checked })}
                />
              </SettingRow>
              <SettingRow
                label="Offer help on its own"
                hint="Get questions and directions as soon as you select an idea. Off: only when you ask"
                searchKeywords="ideas questions directions suggestions automatic"
              >
                <Switch
                  aria-label="Offer questions and directions automatically"
                  checked={current().auto_nudges}
                  disabled={saving() || !current().ai_enabled}
                  onChange={(checked) => void save({ auto_nudges: checked })}
                />
              </SettingRow>
              <SettingRow
                label="Provider"
                hint={
                  status()?.resolved_provider
                    ? `Resolved: ${status()?.resolved_provider}`
                    : 'Uses the global provider'
                }
                searchKeywords="ideas ai provider model"
              >
                <SelectField
                  aria-label="Ideas AI provider"
                  class="w-48"
                  value={current().provider}
                  disabled={saving()}
                  onChange={(value) => void save({ provider: value })}
                  options={providerOptions(current().provider)}
                />
              </SettingRow>
              <SettingRow
                label="Model"
                hint={
                  status()?.resolved_model
                    ? `Resolved: ${status()?.resolved_model}`
                    : 'Empty uses the provider default'
                }
                searchKeywords="ideas ai model"
              >
                <Input
                  aria-label="Ideas AI model"
                  value={modelDraft()}
                  placeholder={status()?.resolved_model ?? 'Provider default'}
                  disabled={saving()}
                  class="h-control-md w-48"
                  onInput={(event) => setModelDraft(event.currentTarget.value)}
                  onChange={() => void save({ model: modelDraft().trim() })}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void save({ model: modelDraft().trim() });
                    }
                  }}
                />
              </SettingRow>
              <SettingRow
                label="Daily limit"
                hint="Maximum AI calls per day, including help you ask for (0 to 1000)"
                searchKeywords="ideas daily limit runs"
              >
                <Input
                  type="number"
                  aria-label="Ideas AI daily limit"
                  value={limitDraft()}
                  min={0}
                  max={1000}
                  disabled={saving()}
                  class="h-control-md w-24 text-right"
                  onInput={(event) => setLimitDraft(event.currentTarget.value)}
                  onChange={() => void save({ daily_limit: clampDailyLimit(limitDraft()) })}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void save({ daily_limit: clampDailyLimit(limitDraft()) });
                    }
                  }}
                />
              </SettingRow>
              <SettingRow label="Runs today" hint="AI calls since local midnight">
                <Badge variant="neutral">{status()?.runs_today ?? 0}</Badge>
              </SettingRow>
              <Show when={current().ai_enabled && !current().notice_seen}>
                <SettingRow label="Waiting" hint="Nothing is sent before you agree">
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={saving()}
                    onClick={() => void save({ notice_seen: true })}
                  >
                    Allow sending ideas
                  </Button>
                </SettingRow>
              </Show>
              <Show when={(status()?.unavailable_reason ?? '') !== ''}>
                <SettingRow label="Unavailable" hint="Why background AI cannot run right now">
                  <p class="max-w-xs text-right text-body text-warning">
                    {status()?.unavailable_reason}
                  </p>
                </SettingRow>
              </Show>
              <Show when={(status()?.last_error ?? '') !== ''}>
                <SettingRow label="Last error" hint="Newest failed background run">
                  <p class="max-w-xs text-right text-body text-danger">{status()?.last_error}</p>
                </SettingRow>
              </Show>
            </SettingCard>
          )}
        </Show>
        <Show when={error() !== null}>
          <p role="alert" class="mt-2 px-1 text-body text-danger">
            {error()}
          </p>
        </Show>
        <div class="mt-2 flex justify-end px-1">
          <Button
            size="sm"
            variant="ghost"
            disabled={saving()}
            onClick={() => {
              void load();
            }}
          >
            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            Refresh
          </Button>
        </div>
      </Show>
    </div>
  );
}
