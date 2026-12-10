import { cn } from '../../lib/utils';
import { providerShortLabel } from './model-picker-data';
import { quotaTriggerSuffix } from './model-picker-quota';
import type { ComposerQuotaChipModel } from './composer-quota-model';

export interface ModelPickerTriggerStyleOptions {
  readonly bare: boolean;
  readonly attached: boolean;
  readonly fullWidth: boolean;
  readonly hasCustomClass: boolean;
  readonly densityHeightClass: string;
}

const TRIGGER_BASE_CLASS =
  'flex min-w-0 cursor-pointer items-center gap-1.5 text-meta disabled:cursor-not-allowed disabled:opacity-50';

/** Computes the PopoverTrigger class string across bare, attached, full-width, and standard modes. */
export function modelPickerTriggerClass(opts: ModelPickerTriggerStyleOptions): string {
  if (opts.bare) {
    // `max-w-full` + `overflow-hidden` clip the label to the shrinking tooltip wrapper.
    return cn(
      TRIGGER_BASE_CLASS,
      'h-control-md max-w-full overflow-hidden rounded-control border border-transparent px-2 text-muted transition-colors hover:bg-panel hover:text-fg',
    );
  }
  if (opts.attached) {
    return cn(
      TRIGGER_BASE_CLASS,
      'w-full justify-between rounded-none border-0 bg-transparent px-2 text-fg transition-fast hover:bg-fg/8 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent',
      opts.densityHeightClass,
    );
  }
  if (opts.fullWidth) {
    return cn(
      TRIGGER_BASE_CLASS,
      'surface-toolbar w-full justify-between gap-2 rounded-control px-2.5 text-fg transition-colors hover:bg-panel',
      opts.densityHeightClass,
    );
  }
  return cn(
    TRIGGER_BASE_CLASS,
    'surface-toolbar rounded-control px-2 text-fg transition-colors hover:bg-panel',
    opts.densityHeightClass,
    opts.hasCustomClass ? 'w-full max-w-full' : 'max-w-56',
  );
}

/** Formats the tooltip label for the model picker trigger, appending active quota summary if present. */
export function formatModelPickerTitle(opts: {
  readonly provider: string;
  readonly model: string;
  readonly streaming: boolean;
  readonly providerLocked: boolean;
  readonly hotkeyLabel: string;
  readonly quota: ComposerQuotaChipModel | null;
}): string {
  const modelText = opts.model !== '' ? opts.model : 'Select model';
  const quotaSuffix = quotaTriggerSuffix(opts.quota);
  if (opts.streaming) {
    return `${providerShortLabel(opts.provider)} · ${modelText} (wait for response to finish)${quotaSuffix}`;
  }
  const suffix = opts.hotkeyLabel !== '' ? ` (${opts.hotkeyLabel})` : '';
  if (opts.providerLocked) {
    return `${providerShortLabel(opts.provider)} locked for this thread · ${modelText}${suffix}${quotaSuffix}`;
  }
  return `${providerShortLabel(opts.provider)} · ${modelText}${suffix}${quotaSuffix}`;
}
