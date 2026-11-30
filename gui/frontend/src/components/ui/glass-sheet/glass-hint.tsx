import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import { Tooltip } from '../tooltip';
import { GlassSheetBody } from './glass-sheet-body';
import type { GlassSheetMetaProps } from './glass-sheet-parts';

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

  const body = (): JSX.Element => (
    <GlassSheetBody
      iconClass={local.iconClass}
      title={local.title}
      purpose={local.purpose}
      command={local.command}
      variant="hint"
    />
  );

  const triggerClass = (): string =>
    cn(
      'inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control bg-transparent text-muted hover:bg-panel hover:text-accent-fg outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50',
      local.class,
    );

  // NOTE: a disabled <button> fires no mouse events, so the tooltip would never
  // show. Mirror the title onto a hoverable wrapper span so the hint survives
  // while disabled.
  return (
    <Show
      when={local.disabled === true}
      fallback={
        <Tooltip
          content={body()}
          triggerAs="button"
          triggerClass={triggerClass()}
          triggerProps={{
            'aria-label': local['aria-label'],
            onClick: handleClick,
            type: 'button',
          }}
        >
          {local.children}
        </Tooltip>
      }
    >
      <Tooltip content={body()} triggerAs="span" disabled>
        <span class="inline-flex shrink-0" title={local.title}>
          <button
            type="button"
            class={triggerClass()}
            disabled
            aria-label={local['aria-label']}
            onClick={handleClick}
          >
            {local.children}
          </button>
        </span>
      </Tooltip>
    </Show>
  );
}
