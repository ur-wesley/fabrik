import { Tooltip } from '@kobalte/core/tooltip';
import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import { GlassSheetBody } from './glass-sheet-body';
import { glassSheetHintClass, type GlassSheetMetaProps } from './glass-sheet-parts';

export interface GlassHintProps extends GlassSheetMetaProps {
  readonly class?: string;
  readonly disabled?: boolean;
  readonly 'aria-label': string;
  readonly onClick?: () => void;
  readonly children: JSX.Element;
}

export function GlassHint(props: GlassHintProps): JSX.Element {
  const [local] = splitProps(props, [
    'class',
    'disabled',
    'aria-label',
    'onClick',
    'children',
    'iconClass',
    'title',
    'purpose',
    'command',
  ]);

  const handleClick = (): void => {
    local.onClick?.();
  };

  const renderTrigger = (): JSX.Element => (
    <Tooltip.Trigger
      class={cn(
        'inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control bg-transparent text-muted hover:bg-panel hover:text-accent-fg outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50',
        local.class,
      )}
      disabled={local.disabled}
      aria-label={local['aria-label']}
      onClick={handleClick}
    >
      {local.children}
    </Tooltip.Trigger>
  );

  // NOTE: a disabled <button> fires no mouse events, so neither the Kobalte
  // tooltip nor the native `title=` would ever show. Mirror the title onto a
  // hoverable wrapper span so the hint survives while disabled.
  return (
    <Tooltip openDelay={500} closeDelay={0} gutter={6} disabled={local.disabled}>
      <Show when={local.disabled === true} fallback={renderTrigger()}>
        <span class="inline-flex shrink-0" title={local.title}>
          {renderTrigger()}
        </span>
      </Show>
      <Tooltip.Portal>
        <Tooltip.Content class={glassSheetHintClass}>
          <GlassSheetBody
            iconClass={local.iconClass}
            title={local.title}
            purpose={local.purpose}
            command={local.command}
            variant="hint"
          />
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip>
  );
}
