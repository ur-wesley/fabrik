/**
 * Pure helpers shared by the composer options popover and the active-option chips
 * strip: capability gating, access-mode presentation, compression presets, and the
 * chips themselves. No SolidJS import, so every rule here is unit-testable.
 */
import type { SelectFieldOption } from '../../components/ui/select';
import {
  CANVAS_ACCESS_MODES,
  acpProviderLabel,
  type CanvasAccessMode,
  type CanvasAccessModeOption,
  type ProviderCapabilities,
} from '../../types/canvas';
import { isAskDraft } from './chat-ask-mode';

/**
 * Whether Ask mode is natively supported: `true`/`false` when capabilities were
 * provided, `null` when unknown (backwards compatible: enabled).
 */
export function askModeSupport(
  capabilities: ProviderCapabilities | null | undefined,
): boolean | null {
  if (capabilities === undefined || capabilities === null) {
    return null;
  }
  return capabilities.interactive_ask;
}

/** Explanation shown when Ask mode is unavailable for the active provider. */
export function askUnavailableReason(
  capabilities: ProviderCapabilities | null | undefined,
  provider?: string,
): string | null {
  if (askModeSupport(capabilities) !== false) {
    return null;
  }
  const name = (provider ?? '').trim() !== '' ? acpProviderLabel(provider ?? '') : 'This provider';
  return `${name} does not support interactive Ask mode. Use Auto or Full access instead.`;
}

/** The mode's label, description, icon and tone; falls back to the first mode. */
export function accessModeOptionOf(mode: CanvasAccessMode): CanvasAccessModeOption {
  const matched = CANVAS_ACCESS_MODES.find((entry) => entry.id === mode);
  if (matched !== undefined) return matched;
  const first = CANVAS_ACCESS_MODES[0];
  if (first !== undefined) return first;
  return {
    id: 'read-only',
    label: 'Read-only',
    desc: '',
    icon: 'i-mdi-lock-outline',
    tone: 'neutral',
  };
}

/** Icon color utility for an access-mode tone. */
export function accessModeToneIconClass(tone: CanvasAccessModeOption['tone']): string {
  if (tone === 'success') return 'text-success';
  if (tone === 'accent') return 'text-accent';
  if (tone === 'warning') return 'text-warning';
  return 'text-muted';
}

/** Chip surface for an access-mode tone: semantic tokens with opacity modifiers only. */
export function accessModeChipClass(tone: CanvasAccessModeOption['tone']): string {
  if (tone === 'success') return 'border-success/30 bg-success-bg text-success';
  if (tone === 'accent') return 'border-accent/30 bg-accent/12 text-accent-text';
  if (tone === 'warning') return 'border-warning/30 bg-warning-bg text-warning';
  return 'border-line bg-panel text-fg';
}

export const IN_MODE_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'smart_max', label: 'Smart Max (Recommended)' },
  { value: 'balanced', label: 'Balanced' },
  { value: 'conservative', label: 'Safe' },
  { value: 'aggressive', label: 'Aggressive' },
  { value: 'max', label: 'Max' },
];

export const OUT_MODE_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'lite', label: 'Lite — drop filler' },
  { value: 'full', label: 'Full — terse caveman' },
  { value: 'ultra', label: 'Ultra — telegraphic' },
];

/** The persisted token-compression settings, mirrored from the config store. */
export interface CompressionSettings {
  readonly in_enabled: boolean;
  readonly in_mode: string;
  readonly out_enabled: boolean;
  readonly out_mode: string;
}

export const DEFAULT_COMPRESSION_SETTINGS: CompressionSettings = {
  in_enabled: false,
  in_mode: 'smart_max',
  out_enabled: false,
  out_mode: 'full',
};

/** `'In+Out'`, `'In'`, `'Out'`, or `null` when compression is off. */
export function compressionSummary(cfg: CompressionSettings): 'In+Out' | 'In' | 'Out' | null {
  if (cfg.in_enabled && cfg.out_enabled) return 'In+Out';
  if (cfg.in_enabled) return 'In';
  if (cfg.out_enabled) return 'Out';
  return null;
}

export type ActiveComposerOptionKind = 'permissions' | 'ask' | 'worktree' | 'compression';

/** One removable/reopenable composer setting shown beside the composer. */
export interface ActiveComposerOption {
  readonly kind: ActiveComposerOptionKind;
  readonly label: string;
  readonly icon: string;
  readonly chipClass: string;
  readonly removeLabel: string;
  readonly testId: string;
  readonly opensPopover: boolean;
}

export interface ActiveComposerOptionsInput {
  readonly accessMode: CanvasAccessMode;
  readonly defaultAccessMode: CanvasAccessMode;
  readonly draft: string;
  readonly showWorktreeToggle?: boolean;
  readonly worktreeNewThread?: boolean;
  readonly compression: CompressionSettings;
}

/** Chips for the non-default settings only; an empty list means everything is default. */
export function buildActiveComposerOptions(
  input: ActiveComposerOptionsInput,
): readonly ActiveComposerOption[] {
  const chips: ActiveComposerOption[] = [];
  if (input.accessMode !== input.defaultAccessMode) {
    const option = accessModeOptionOf(input.accessMode);
    chips.push({
      kind: 'permissions',
      label: option.label,
      icon: option.icon,
      chipClass: accessModeChipClass(option.tone),
      removeLabel: 'Reset permissions to default',
      testId: 'composer-active-permissions',
      opensPopover: true,
    });
  }
  if (isAskDraft(input.draft)) {
    chips.push({
      kind: 'ask',
      label: 'Answer only',
      icon: 'i-mdi-message-text',
      chipClass: accessModeChipClass('accent'),
      removeLabel: 'Turn off Answer only',
      testId: 'composer-active-ask',
      opensPopover: false,
    });
  }
  if (input.showWorktreeToggle === true && input.worktreeNewThread === true) {
    chips.push({
      kind: 'worktree',
      label: 'New Worktree',
      icon: 'i-mdi-source-branch-plus',
      chipClass: accessModeChipClass('success'),
      removeLabel: 'Disable new worktree',
      testId: 'composer-active-worktree',
      opensPopover: false,
    });
  }
  const summary = compressionSummary(input.compression);
  if (summary !== null) {
    chips.push({
      kind: 'compression',
      label: `Trim: ${summary}`,
      icon: 'i-mdi-content-cut',
      chipClass: accessModeChipClass('accent'),
      removeLabel: 'Turn off token compression',
      testId: 'composer-active-compression',
      opensPopover: true,
    });
  }
  return chips;
}

/** Trigger tooltip: the active settings, or just the permissions when all is default. */
export function formatComposerOptionsTooltip(input: ActiveComposerOptionsInput): string {
  const parts: string[] = [];
  if (input.accessMode !== input.defaultAccessMode) {
    parts.push(accessModeOptionOf(input.accessMode).label);
  }
  if (isAskDraft(input.draft)) {
    parts.push('Answer only');
  }
  if (input.showWorktreeToggle === true && input.worktreeNewThread === true) {
    parts.push('New Worktree');
  }
  const summary = compressionSummary(input.compression);
  if (summary !== null) {
    parts.push(`Trim: ${summary}`);
  }
  if (parts.length === 0) {
    return `Composer options · Permissions: ${accessModeOptionOf(input.accessMode).label}`;
  }
  return `Composer options · ${parts.join(' · ')}`;
}
