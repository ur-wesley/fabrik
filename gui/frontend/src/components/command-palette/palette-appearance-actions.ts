import {
  ligaturesEnabled,
  reduceMotionPref,
  reduceTransparency,
  setAccentPreset,
  setDitherMode,
  setLigaturesEnabled,
  setReduceMotionPref,
  setReduceTransparency,
  setUiDensity,
  type AccentPreset,
  type DitherMode,
  type UiDensity,
} from '../../lib/appearance';
import type { ActionEntry, BuildPaletteActionsInput } from './palette-actions';

const DITHER_ACTION_OPTIONS: readonly {
  readonly value: DitherMode;
  readonly label: string;
  readonly icon: string;
}[] = [
  { value: 'off', label: 'Off', icon: 'i-mdi-cancel' },
  { value: 'bayer', label: 'Bayer', icon: 'i-mdi-checkerboard' },
  { value: 'grain', label: 'Grain', icon: 'i-mdi-grain' },
  { value: 'halftone', label: 'Halftone', icon: 'i-mdi-dots-grid' },
];

const ACCENT_ACTION_OPTIONS: readonly {
  readonly value: AccentPreset;
  readonly label: string;
}[] = [
  { value: 'cobalt', label: 'Cobalt' },
  { value: 'indigo', label: 'Indigo' },
  { value: 'emerald', label: 'Emerald' },
  { value: 'amber', label: 'Amber' },
  { value: 'rose', label: 'Rose' },
  { value: 'graphite', label: 'Graphite' },
];

const DENSITY_ACTION_OPTIONS: readonly {
  readonly value: UiDensity;
  readonly label: string;
  readonly icon: string;
}[] = [
  { value: 'compact', label: 'Compact', icon: 'i-mdi-arrow-collapse-vertical' },
  { value: 'default', label: 'Default', icon: 'i-mdi-density-medium' },
  { value: 'comfortable', label: 'Comfortable', icon: 'i-mdi-arrow-expand-vertical' },
];

/** Quick appearance commands appended after the Theme actions in the command palette. */
export function appendAppearanceActions(out: ActionEntry[], input: BuildPaletteActionsInput): void {
  for (const dither of DITHER_ACTION_OPTIONS) {
    out.push({
      id: `dither-${dither.value}`,
      label: `Dither: ${dither.label}`,
      keywords: [
        'appearance',
        'dither',
        'texture',
        'grain',
        'bayer',
        'halftone',
        'overlay',
        dither.value,
      ],
      icon: dither.icon,
      group: 'action',
      run: () => {
        setDitherMode(dither.value);
        input.commitPick(`action:dither-${dither.value}`);
      },
    });
  }
  for (const accent of ACCENT_ACTION_OPTIONS) {
    out.push({
      id: `accent-${accent.value}`,
      label: `Accent: ${accent.label}`,
      keywords: ['appearance', 'accent', 'color', 'colour', 'hue', 'swatch', accent.value],
      icon: 'i-mdi-palette-swatch',
      group: 'action',
      run: () => {
        setAccentPreset(accent.value);
        input.commitPick(`action:accent-${accent.value}`);
      },
    });
  }
  for (const density of DENSITY_ACTION_OPTIONS) {
    out.push({
      id: `density-${density.value}`,
      label: `Density: ${density.label}`,
      keywords: [
        'appearance',
        'density',
        'scale',
        'compact',
        'comfortable',
        'spacing',
        density.value,
      ],
      icon: density.icon,
      group: 'action',
      run: () => {
        setUiDensity(density.value);
        input.commitPick(`action:density-${density.value}`);
      },
    });
  }
  out.push({
    id: 'appearance-toggle-reduce-transparency',
    label: 'Appearance: Toggle Reduce Transparency',
    keywords: ['appearance', 'transparency', 'opaque', 'solid', 'glass', 'blur'],
    icon: 'i-mdi-opacity',
    group: 'action',
    run: () => {
      setReduceTransparency(!reduceTransparency());
      input.commitPick('action:appearance-toggle-reduce-transparency');
    },
  });
  out.push({
    id: 'appearance-toggle-reduce-motion',
    label: 'Appearance: Toggle Reduce Motion',
    keywords: ['appearance', 'motion', 'animation', 'transitions', 'accessibility'],
    icon: 'i-mdi-motion-pause-outline',
    group: 'action',
    run: () => {
      setReduceMotionPref(reduceMotionPref() === 'reduce' ? 'system' : 'reduce');
      input.commitPick('action:appearance-toggle-reduce-motion');
    },
  });
  out.push({
    id: 'appearance-toggle-font-ligatures',
    label: 'Appearance: Toggle Font Ligatures',
    keywords: ['appearance', 'ligatures', 'typography', 'code', 'symbols'],
    icon: 'i-mdi-format-letter-case',
    group: 'action',
    run: () => {
      setLigaturesEnabled(!ligaturesEnabled());
      input.commitPick('action:appearance-toggle-font-ligatures');
    },
  });
}
