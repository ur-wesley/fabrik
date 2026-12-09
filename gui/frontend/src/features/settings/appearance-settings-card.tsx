import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import {
  accentPreset,
  appearancePrefs,
  ditherMode,
  ditherStrength,
  isDefaultAppearancePrefs,
  isDitherMode,
  isReduceMotionPref,
  isUiDensity,
  ligaturesEnabled,
  reduceMotionPref,
  reduceTransparency,
  resetAppearancePrefs,
  setAccentPreset,
  setDitherMode,
  setDitherStrength,
  setLigaturesEnabled,
  setReduceMotionPref,
  setReduceTransparency,
  setUiDensity,
  uiDensity,
  type AccentPreset,
  type DitherMode,
  type ReduceMotionPref,
  type UiDensity,
} from '../../lib/appearance';
import { isThemePref, setThemePref, themePref, type ThemePref } from '../../lib/theme';
import { cn } from '../../lib/utils';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

const THEME_OPTIONS: readonly {
  readonly value: ThemePref;
  readonly label: string;
  readonly icon: string;
}[] = [
  { value: 'system', label: 'System', icon: 'i-mdi-monitor' },
  { value: 'light', label: 'Light', icon: 'i-mdi-white-balance-sunny' },
  { value: 'dark', label: 'Dark', icon: 'i-mdi-weather-night' },
];

const ACCENT_OPTIONS: readonly {
  readonly value: AccentPreset;
  readonly label: string;
  readonly swatchClass: string;
}[] = [
  { value: 'cobalt', label: 'Cobalt', swatchClass: 'accent-swatch-cobalt' },
  { value: 'indigo', label: 'Indigo', swatchClass: 'accent-swatch-indigo' },
  { value: 'emerald', label: 'Emerald', swatchClass: 'accent-swatch-emerald' },
  { value: 'amber', label: 'Amber', swatchClass: 'accent-swatch-amber' },
  { value: 'rose', label: 'Rose', swatchClass: 'accent-swatch-rose' },
  { value: 'graphite', label: 'Graphite', swatchClass: 'accent-swatch-graphite' },
];

const DITHER_OPTIONS: readonly {
  readonly value: DitherMode;
  readonly label: string;
  readonly icon: string;
}[] = [
  { value: 'off', label: 'Off', icon: 'i-mdi-cancel' },
  { value: 'bayer', label: 'Bayer', icon: 'i-mdi-checkerboard' },
  { value: 'grain', label: 'Grain', icon: 'i-mdi-grain' },
  { value: 'halftone', label: 'Halftone', icon: 'i-mdi-dots-grid' },
];

const DENSITY_OPTIONS: readonly {
  readonly value: UiDensity;
  readonly label: string;
}[] = [
  { value: 'compact', label: 'Compact' },
  { value: 'default', label: 'Default' },
  { value: 'comfortable', label: 'Comfortable' },
];

const MOTION_OPTIONS: readonly {
  readonly value: ReduceMotionPref;
  readonly label: string;
}[] = [
  { value: 'system', label: 'System' },
  { value: 'reduce', label: 'Reduce' },
];

function hasCustomAppearance(): boolean {
  return themePref() !== 'system' || !isDefaultAppearancePrefs(appearancePrefs());
}

function iconOption(option: {
  readonly value: string;
  readonly icon: string;
  readonly label: string;
}): {
  readonly value: string;
  readonly label: JSX.Element;
  readonly icon: JSX.Element;
} {
  return {
    value: option.value,
    label: option.label,
    icon: <span class={cn(option.icon, 'size-3.5')} aria-hidden="true" />,
  };
}

export function AppearanceSettingsCard(): JSX.Element {
  // Built once: rebuilding icon JSX inside a reactive `options` getter would leak
  // unowned computations every time the selected value changes.
  const themeOptions = THEME_OPTIONS.map(iconOption);
  const ditherOptions = DITHER_OPTIONS.map(iconOption);

  return (
    <div>
      <div class="flex items-center justify-between px-1">
        <GroupLabel>Appearance</GroupLabel>
        <Show when={hasCustomAppearance()}>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              setThemePref('system');
              resetAppearancePrefs();
            }}
          >
            Reset
          </Button>
        </Show>
      </div>
      <SettingCard>
        <SettingRow
          label="Theme"
          hint="System follows the OS light or dark setting"
          searchKeywords="appearance theme color colour dark light system night day mode"
        >
          <SegmentedControl
            aria-label="Theme"
            value={themePref()}
            onChange={(value) => {
              if (isThemePref(value)) {
                setThemePref(value);
              }
            }}
            options={themeOptions}
          />
        </SettingRow>

        <SettingRow
          label="Accent color"
          hint="Highlight color for buttons, focus rings, active tabs, and graph selection"
          searchKeywords="appearance accent color colour hue swatch cobalt indigo emerald amber rose graphite monochrome"
        >
          <div
            role="radiogroup"
            aria-label="Accent color"
            class="flex flex-wrap items-center justify-end gap-1.5"
          >
            <For each={ACCENT_OPTIONS}>
              {(option) => (
                <Button
                  type="button"
                  role="radio"
                  aria-checked={accentPreset() === option.value}
                  variant={accentPreset() === option.value ? 'secondary' : 'ghost'}
                  size="sm"
                  onClick={() => setAccentPreset(option.value)}
                >
                  <span
                    class={cn('size-2.5 shrink-0 rounded-pill', option.swatchClass)}
                    aria-hidden="true"
                  />
                  <span>{option.label}</span>
                </Button>
              )}
            </For>
          </div>
        </SettingRow>

        <SettingRow
          label="UI dither"
          hint="Apply a subtle full-viewport dither or grain texture across the interface"
          searchKeywords="appearance dither bayer grain noise halftone texture retro stipple overlay"
        >
          <SegmentedControl
            aria-label="UI dither"
            value={ditherMode()}
            onChange={(value) => {
              if (isDitherMode(value)) {
                setDitherMode(value);
              }
            }}
            options={ditherOptions}
          />
        </SettingRow>

        <Show when={ditherMode() !== 'off'}>
          <SettingRow
            label="Dither intensity"
            hint="Opacity strength of the active dither pattern"
            searchKeywords="appearance dither intensity strength opacity grain bayer halftone"
          >
            <div class="flex items-center gap-3">
              <Input
                type="range"
                min={5}
                max={100}
                step={5}
                aria-label="Dither intensity"
                value={Math.round(ditherStrength() * 100)}
                onInput={(e) => {
                  const pct = Number(e.currentTarget.value);
                  if (Number.isFinite(pct)) {
                    setDitherStrength(pct / 100);
                  }
                }}
                class="h-1.5 w-32 flex-none rounded-control border-transparent bg-transparent px-0 accent-accent"
              />
              <span class="w-10 text-right text-code tnum text-muted">
                {Math.round(ditherStrength() * 100)}%
              </span>
            </div>
          </SettingRow>
        </Show>

        <SettingRow
          label="UI density"
          hint="Adjust row heights, control sizing, and base text scale"
          searchKeywords="appearance density scale compact default comfortable spacing size"
        >
          <SegmentedControl
            aria-label="UI density"
            value={uiDensity()}
            onChange={(value) => {
              if (isUiDensity(value)) {
                setUiDensity(value);
              }
            }}
            options={DENSITY_OPTIONS.map((option) => ({
              value: option.value,
              label: option.label,
            }))}
          />
        </SettingRow>

        <SettingRow
          label="Reduce transparency"
          hint="Use solid opaque surfaces instead of frosted glass blur"
          searchKeywords="appearance reduce transparency opaque solid glass blur flat performance"
        >
          <Switch
            checked={reduceTransparency()}
            onChange={(next) => setReduceTransparency(next)}
            aria-label="Reduce transparency"
          />
        </SettingRow>

        <SettingRow
          label="Reduce motion"
          hint="Disable transitions, pop animations, and smooth scrolling"
          searchKeywords="appearance reduce motion animation transitions accessibility smooth scroll"
        >
          <SegmentedControl
            aria-label="Reduce motion"
            value={reduceMotionPref()}
            onChange={(value) => {
              if (isReduceMotionPref(value)) {
                setReduceMotionPref(value);
              }
            }}
            options={MOTION_OPTIONS.map((option) => ({
              value: option.value,
              label: option.label,
            }))}
          />
        </SettingRow>

        <SettingRow
          label="Font ligatures"
          hint="Combine punctuation pairs such as ->, =>, and != into ligatures"
          searchKeywords="appearance font ligatures typography code symbols arrows calt"
        >
          <Switch
            checked={ligaturesEnabled()}
            onChange={(next) => setLigaturesEnabled(next)}
            aria-label="Font ligatures"
          />
        </SettingRow>
      </SettingCard>
    </div>
  );
}
