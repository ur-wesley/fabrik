import { Show, createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import {
  CANVAS_ACCESS_MODES,
  CANVAS_CHAT_AGENTS,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type IdleCompactionMode,
} from '../../types/canvas';
import { providerConfigOf, type ProviderId } from './provider-config-helpers';
import { PROVIDERS, useSettingsConfigStore } from './settings-config-store';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

interface ProvidersGlobalDefaultsProps {
  readonly onSelectProvider: (provider: ProviderId) => void;
}

const IDLE_COMPACTION_OPTIONS: readonly {
  readonly value: IdleCompactionMode;
  readonly label: string;
}[] = [
  { value: 'on_return', label: 'When you return' },
  { value: 'before_cache_expires', label: 'Before prompt cache expires' },
  { value: 'off', label: 'Off' },
];

function normalizeIdleCompaction(value: string): IdleCompactionMode {
  const clean = value.trim().toLowerCase();
  if (clean === 'off' || clean === 'before_cache_expires') {
    return clean;
  }
  return 'on_return';
}

/** Global provider defaults: default provider/agent/access mode and the agent timeout. */
export function ProvidersGlobalDefaults(props: ProvidersGlobalDefaultsProps): JSX.Element {
  const store = useSettingsConfigStore();
  const [timeoutDraft, setTimeoutDraft] = createSignal(
    String(store.config().acp?.timeout_seconds ?? 600),
  );

  createEffect(() => {
    setTimeoutDraft(String(store.config().acp?.timeout_seconds ?? 600));
  });

  const saveTimeout = (): void => {
    const parsed = Number.parseInt(timeoutDraft().trim(), 10);
    if (!Number.isFinite(parsed) || parsed < 0) {
      store.setSaveError(
        'Timeout must be 0 or a positive number of seconds (0 = per-agent defaults).',
      );
      return;
    }
    void store
      .persistAcp((acp) => ({ ...acp, timeout_seconds: parsed }))
      .then((ok) => {
        if (ok) {
          toast.success('Timeout saved');
        } else {
          toast.error(store.saveError() ?? 'Failed to save timeout');
        }
      });
  };

  const defaultProvider = (): string => store.config().acp?.default_provider ?? 'opencode';
  const defaultAgent = (): string => normalizeCanvasChatAgent(store.config().acp?.default_agent);
  const defaultAccessMode = (): string =>
    normalizeCanvasAccessMode(store.config().acp?.default_access_mode);
  const idleCompaction = (): IdleCompactionMode =>
    normalizeIdleCompaction(store.config().acp?.idle_compaction ?? '');
  const backgroundCompaction = (): boolean => store.config().acp?.background_compaction ?? true;
  const defaultProviderEnabled = (): boolean =>
    providerConfigOf(store.config(), normalizeCanvasACPProvider(defaultProvider())).enabled;

  return (
    <div>
      <GroupLabel>Global defaults</GroupLabel>
      <SettingCard>
        <SettingRow
          label="Default provider"
          hint="Provider used for new sessions"
          searchKeywords={PROVIDERS.map((p) => p.title).join(' ')}
        >
          <SelectField
            value={defaultProvider()}
            onChange={(value) => {
              const next = normalizeCanvasACPProvider(value);
              props.onSelectProvider(next);
              void store.persistAcp((acp) => ({ ...acp, default_provider: next }));
            }}
            options={PROVIDERS.map((p) => ({ value: p.id, label: p.title }))}
            disabled={store.saving()}
            aria-label="Default provider"
            class="w-64"
          />
        </SettingRow>
        <Show when={!defaultProviderEnabled()}>
          <p class="border-b border-line px-4 py-2 text-meta text-warning" role="alert">
            The default provider is currently disabled. Enable it below or pick another default.
          </p>
        </Show>
        <SettingRow
          label="Default agent"
          hint="Initial agent selected when starting a new thread"
          searchKeywords={CANVAS_CHAT_AGENTS.map((a) => `${a.label} ${a.desc}`).join(' ')}
        >
          <SelectField
            value={defaultAgent()}
            onChange={(value) => {
              const next = normalizeCanvasChatAgent(value);
              void store.persistAcp((acp) => ({ ...acp, default_agent: next }));
            }}
            options={CANVAS_CHAT_AGENTS.map((entry) => ({
              value: entry.id,
              label: entry.label,
            }))}
            disabled={store.saving()}
            aria-label="Default agent"
            class="w-64"
          />
        </SettingRow>
        <SettingRow
          label="Default directory access"
          hint="Filesystem and shell permission preset for new chat threads"
          searchKeywords={CANVAS_ACCESS_MODES.map((m) => m.label).join(' ')}
        >
          <SelectField
            value={defaultAccessMode()}
            onChange={(value) => {
              const next = normalizeCanvasAccessMode(value);
              void store.persistAcp((acp) => ({ ...acp, default_access_mode: next }));
            }}
            options={CANVAS_ACCESS_MODES.map((entry) => ({
              value: entry.id,
              label: entry.label,
            }))}
            disabled={store.saving()}
            aria-label="Default directory access"
            class="w-64"
          />
        </SettingRow>
        <SettingRow
          label="Idle thread compaction"
          hint="Compact long-lived thread context when you return or before prompt cache expires"
          searchKeywords={IDLE_COMPACTION_OPTIONS.map((option) => option.label).join(' ')}
        >
          <SelectField
            value={idleCompaction()}
            onChange={(value) => {
              const next = normalizeIdleCompaction(value);
              void store.persistAcp((acp) => ({ ...acp, idle_compaction: next }));
            }}
            options={IDLE_COMPACTION_OPTIONS}
            disabled={store.saving()}
            aria-label="Idle thread compaction"
            data-testid="idle-compaction-select"
            class="w-64"
          />
        </SettingRow>
        <SettingRow
          label="Background compaction"
          hint="Pre-compact near-full threads in a background fork (Claude & OpenCode)"
          searchKeywords="background compaction fork context tokens"
        >
          <Switch
            checked={backgroundCompaction()}
            disabled={store.saving()}
            aria-label="Background compaction"
            data-testid="background-compaction-toggle"
            onChange={(next) => {
              void store.persistAcp((acp) => ({ ...acp, background_compaction: next }));
            }}
          />
        </SettingRow>
        <SettingRow
          label="Agent inactivity timeout"
          hint="Idle timeout per agent run in seconds (0 = per-agent defaults)"
        >
          <span class="flex items-center gap-2">
            <Input
              value={timeoutDraft()}
              onInput={(event) => {
                setTimeoutDraft(event.currentTarget.value);
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  saveTimeout();
                }
              }}
              inputMode="numeric"
              spellcheck={false}
              aria-label="Agent inactivity timeout seconds"
              class="h-9 w-28 text-right tabular-nums"
            />
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={store.saving()}
              onClick={saveTimeout}
            >
              Save
            </Button>
          </span>
        </SettingRow>
      </SettingCard>
    </div>
  );
}
