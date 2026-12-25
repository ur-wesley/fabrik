import { For, Show, createResource, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { api, type DesktopOSNotificationStatus } from '../../lib/api';
import { CALM_SOUND_PRESETS, isCalmSoundId, playCalmSound } from '../../lib/calm-sounds';
import { isChatAvailable } from '../../lib/embed';
import { queryClient } from '../../lib/query-client';
import {
  ALERT_EVENT_META,
  useNotificationPrefs,
  type AlertEventKind,
} from '../../stores/notification-prefs';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';

const PRESET_OPTIONS: readonly SelectFieldOption[] = CALM_SOUND_PRESETS.map((preset) => ({
  value: preset.id,
  label: preset.label,
}));

const PRESET_KEYWORDS = CALM_SOUND_PRESETS.map((preset) => preset.label).join(' ');

/** Read-only OS probe: cached so revisiting the pane does not re-ask the desktop. */
const OS_STATUS_STALE_MS = 30_000;

function statusBadgeMeta(status: DesktopOSNotificationStatus | null | undefined): {
  readonly variant: BadgeVariant;
  readonly label: string;
} {
  if (status === null || status === undefined) {
    return { variant: 'neutral', label: 'Checking…' };
  }
  if (!status.available) {
    return { variant: 'neutral', label: 'Preview mode' };
  }
  if (status.muted_by_os) {
    return { variant: 'warning', label: 'Muted in OS' };
  }
  if (!status.authorized) {
    return { variant: 'warning', label: 'Permission needed' };
  }
  return { variant: 'success', label: 'Ready' };
}

function handleOpenOSSettings(): void {
  void api.openOSNotificationSettings().then((res) => {
    if (res.isErr()) {
      toast.error(`Could not open OS settings: ${res.error.message}`);
    }
  });
}

/** Read-only probe: cached for half a minute, but permission and test-banner actions force a
 * fresh read because the OS state has just changed. */
async function loadOSStatus(fresh = false): Promise<DesktopOSNotificationStatus | null> {
  const res = await queryClient.fetchQuery({
    queryKey: ['settings', 'os-notification-status'] as const,
    queryFn: () => api.getOSNotificationStatus(),
    staleTime: fresh ? 0 : OS_STATUS_STALE_MS,
  });
  return res.isOk() ? res.value : null;
}

export function NotificationsPane(): JSX.Element {
  const store = useNotificationPrefs();
  const prefs = (): ReturnType<typeof store.prefs> => store.prefs();

  const [osStatus, { mutate: setOSStatus }] = createResource(() => loadOSStatus());

  const refetchOSStatus = async (): Promise<DesktopOSNotificationStatus | null> => {
    const next = await loadOSStatus(true);
    setOSStatus(next);
    return next;
  };

  const handleVolumeInput = (raw: string): void => {
    const pct = Number(raw);
    if (Number.isFinite(pct)) {
      store.setVolume(pct / 100);
    }
  };

  const previewSound = (kind: AlertEventKind): void => {
    const preset = prefs().events[kind].preset;
    if (preset === 'none') {
      toast.message('Selected preset is Silent');
      return;
    }
    playCalmSound(preset, prefs().volume);
  };

  const handleRequestPermission = (): void => {
    void api.requestOSNotificationPermission().then((res) => {
      void refetchOSStatus();
      if (res.isErr()) {
        toast.error(`Permission check failed: ${res.error.message}`);
        return;
      }
      if (res.value.authorized) {
        toast.success('OS notification permission granted');
      } else {
        toast.message(res.value.detail || 'Permission not granted yet');
      }
    });
  };

  const testDesktopNotification = (): void => {
    void api
      .notifyOS({
        id: `fabrik-test-${Date.now()}`,
        title: 'Fabrik alerts ready',
        subtitle: 'Sounds & Alerts',
        body: 'Desktop notifications will appear when Fabrik is in the background.',
        source: 'chat',
        screen: isChatAvailable() ? 'chats' : 'overview',
        silent: prefs().soundsEnabled,
      })
      .then(async (res) => {
        const refreshed = await refetchOSStatus();
        const latestStatus = refreshed ?? osStatus();
        if (res.isOk() && res.value) {
          if (prefs().soundsEnabled) {
            playCalmSound('soft-chime', prefs().volume);
          }
          if (latestStatus?.muted_by_os === true) {
            toast.warning(
              'Test sent, but Windows notifications are muted for Fabrik — open OS settings to enable banners.',
            );
          } else {
            toast.success('Test notification sent');
          }
        } else if (res.isOk()) {
          toast.message('Desktop notifications require the live Wails runtime');
        } else {
          toast.error(`Notification failed: ${res.error.message}`);
        }
      });
  };

  const badgeInfo = (): { readonly variant: BadgeVariant; readonly label: string } =>
    statusBadgeMeta(osStatus());

  return (
    <section data-testid="settings-notifications">
      <PaneTitle
        section={sectionById('notifications')}
        actions={
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              store.resetDefaults();
              toast.success('Alert preferences restored');
            }}
          >
            Reset defaults
          </Button>
        }
      />

      <GroupLabel>Channels</GroupLabel>
      <SettingCard class="mb-6">
        <SettingRow
          label="Calm sounds"
          hint="Gentle Web Audio chimes with soft attack and decay — no harsh beeps"
        >
          <Switch
            checked={prefs().soundsEnabled}
            onChange={() => store.toggleSounds()}
            aria-label="Toggle calm sounds"
          />
        </SettingRow>

        <SettingRow label="Volume" hint="Applies to all calm sound presets">
          <div class="flex items-center gap-3">
            <Input
              type="range"
              min={0}
              max={100}
              step={5}
              aria-label="Sound volume"
              value={Math.round(prefs().volume * 100)}
              disabled={!prefs().soundsEnabled}
              onInput={(e) => handleVolumeInput(e.currentTarget.value)}
              class="h-1.5 w-32 flex-none rounded-control border-transparent bg-transparent px-0 accent-accent"
            />
            <span class="w-10 text-right text-code tabular-nums text-muted">
              {Math.round(prefs().volume * 100)}%
            </span>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!prefs().soundsEnabled || prefs().volume <= 0}
              onClick={() => playCalmSound('soft-chime', prefs().volume)}
            >
              Test
            </Button>
          </div>
        </SettingRow>

        <SettingRow
          label="Only play sounds when unfocused"
          hint="Skip audio cues while Fabrik is the active foreground window"
        >
          <Switch
            checked={prefs().onlyWhenUnfocusedSounds}
            disabled={!prefs().soundsEnabled}
            onChange={(next) => store.setOnlyWhenUnfocusedSounds(next)}
            aria-label="Only play sounds when unfocused"
          />
        </SettingRow>

        <SettingRow
          label="Desktop notifications"
          hint="Native OS banners when Fabrik needs input or finishes background work"
        >
          <div class="flex items-center gap-3">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!prefs().osNotificationsEnabled}
              onClick={testDesktopNotification}
            >
              Test banner
            </Button>
            <Switch
              checked={prefs().osNotificationsEnabled}
              onChange={(next) => store.setOsNotificationsEnabled(next)}
              aria-label="Toggle desktop notifications"
            />
          </div>
        </SettingRow>

        <SettingRow
          label="System status"
          hint={
            osStatus()?.detail ||
            'Native OS toast readiness, permissions, and Focus/Action Center status'
          }
          searchKeywords="os permission system status action center windows macos linux"
        >
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Show when={osStatus()?.can_request_auth === true && osStatus()?.authorized === false}>
              <Button type="button" variant="outline" size="sm" onClick={handleRequestPermission}>
                Request permission
              </Button>
            </Show>
            <Show
              when={
                osStatus()?.available === true &&
                (osStatus()?.platform === 'windows' || osStatus()?.platform === 'darwin')
              }
            >
              <Button type="button" variant="outline" size="sm" onClick={handleOpenOSSettings}>
                OS settings
              </Button>
            </Show>
            <Badge variant={badgeInfo().variant} dot data-testid="os-notification-status-badge">
              {badgeInfo().label}
            </Badge>
          </div>
        </SettingRow>

        <SettingRow
          label="Only notify when unfocused"
          hint="Recommended: avoid redundant OS banners while actively viewing Fabrik"
        >
          <Switch
            checked={prefs().onlyWhenUnfocusedOS}
            disabled={!prefs().osNotificationsEnabled}
            onChange={(next) => store.setOnlyWhenUnfocusedOS(next)}
            aria-label="Only notify when unfocused"
          />
        </SettingRow>
      </SettingCard>

      <GroupLabel>Events &amp; Calm Sounds</GroupLabel>
      <SettingCard>
        <For each={ALERT_EVENT_META}>
          {(meta) => {
            const cfg = (): ReturnType<typeof prefs>['events'][AlertEventKind] =>
              prefs().events[meta.kind];
            return (
              <SettingRow
                label={meta.label}
                hint={meta.hint}
                searchKeywords={`sound os ${PRESET_KEYWORDS}`}
              >
                <div class="flex flex-wrap items-center justify-end gap-2">
                  <SelectField
                    aria-label={`${meta.label} sound preset`}
                    class="w-40"
                    value={cfg().preset}
                    options={PRESET_OPTIONS}
                    onChange={(next) => {
                      if (isCalmSoundId(next)) {
                        store.updateEvent(meta.kind, { preset: next });
                        if (next !== 'none' && prefs().soundsEnabled) {
                          playCalmSound(next, prefs().volume);
                        }
                      }
                    }}
                  />
                  <IconButton
                    icon="i-mdi-play"
                    label={`Preview ${meta.label} sound`}
                    disabled={cfg().preset === 'none'}
                    onClick={() => previewSound(meta.kind)}
                  />
                  <span class="inline-flex items-center gap-1.5 text-meta text-muted">
                    <span>Sound</span>
                    <Switch
                      size="sm"
                      checked={cfg().sound && prefs().soundsEnabled}
                      onChange={(next) => store.updateEvent(meta.kind, { sound: next })}
                      aria-label={`Toggle sound for ${meta.label}`}
                    />
                  </span>
                  <span class="inline-flex items-center gap-1.5 text-meta text-muted">
                    <span>OS</span>
                    <Switch
                      size="sm"
                      checked={cfg().os && prefs().osNotificationsEnabled}
                      onChange={(next) => store.updateEvent(meta.kind, { os: next })}
                      aria-label={`Toggle desktop notification for ${meta.label}`}
                    />
                  </span>
                </div>
              </SettingRow>
            );
          }}
        </For>
      </SettingCard>
    </section>
  );
}
