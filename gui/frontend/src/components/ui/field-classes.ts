export type FieldSize = 'sm' | 'md';

/** Shared keyboard focus ring for every focusable control (fields, buttons, tabs, toggles). */
export const FOCUS_RING_CLASS = 'outline-hidden focus-visible:ring-2 focus-visible:ring-accent/45';

/** Native `:disabled` controls (button, icon button, tabs trigger, input). */
export const DISABLED_CLASS = 'disabled:cursor-not-allowed disabled:opacity-50';

/** `role="button"` fallbacks that expose disabled state through `aria-disabled`. */
export const DISABLED_ARIA_CLASS = 'aria-disabled:cursor-not-allowed aria-disabled:opacity-50';

/** Kobalte items that expose disabled state through `data-disabled` (menu items). */
export const DISABLED_DATA_CLASS = 'data-[disabled]:cursor-not-allowed data-[disabled]:opacity-50';

export const FIELD_SURFACE_CLASS =
  'border border-field-line bg-field text-field-fg placeholder:text-field-ph transition-fast';

export const FIELD_HOVER_CLASS = 'hover:border-fg/22';

export const FIELD_FOCUS_CLASS = `${FOCUS_RING_CLASS} focus-visible:border-accent`;

export const FIELD_FOCUS_WITHIN_CLASS =
  'outline-hidden focus-within:ring-2 focus-within:ring-accent/45 focus-within:border-accent';

export const FIELD_INVALID_CLASS =
  'border-danger focus-visible:ring-danger/40 focus-visible:border-danger';

export const FIELD_INVALID_WITHIN_CLASS =
  'border-danger focus-within:ring-danger/40 focus-within:border-danger';

export const FIELD_DISABLED_CLASS = DISABLED_CLASS;

export const FIELD_SIZE_CLASSES: Record<FieldSize, string> = {
  sm: 'h-control-md px-2.5 py-1 text-xs rounded-control',
  md: 'h-control-lg px-2.5 py-1.5 text-sm rounded-control',
};

export const FIELD_LABEL_CLASS = 'text-label mb-1 block';
