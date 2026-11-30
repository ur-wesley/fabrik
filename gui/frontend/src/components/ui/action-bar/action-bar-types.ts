import type { JSX } from 'solid-js';
import type { HotkeyActionId } from '../../../lib/hotkey-format';
import type { ButtonVariant } from '../button';

export type ActionBarVariant = 'plain' | 'bar' | 'footer' | 'tray' | 'floating' | 'attached';
export type ActionBarDensity = 'sm' | 'md';
export type ActionBarLayout = 'wrap' | 'overflow' | 'scroll';
export type ActionBarAlign = 'start' | 'between' | 'end';
export type ActionBarGroupVariant = 'plain' | 'attached' | 'tray';
export type ActionBarCollapseLabel = 'auto' | 'never' | 'always';
export type ActionBarItemPriority = 'primary' | 'normal' | 'secondary';

export interface ActionBarItem {
  readonly id: string;
  readonly label: string;
  readonly tooltip?: string;
  readonly shortcut?: string;
  readonly hotkey?: HotkeyActionId;
  readonly icon?: string;
  readonly iconClass?: string;
  readonly badge?: JSX.Element | string | number;
  readonly variant?: ButtonVariant;
  readonly active?: boolean;
  readonly disabled?: boolean;
  readonly loading?: boolean;
  readonly hidden?: boolean;
  readonly priority?: ActionBarItemPriority;
  readonly collapseLabel?: ActionBarCollapseLabel;
  readonly group?: string;
  readonly onClick: () => void;
}
