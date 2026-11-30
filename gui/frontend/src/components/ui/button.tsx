import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type ButtonVariant = 'default' | 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger';
export type ButtonSize = 'sm' | 'md' | 'lg' | 'icon';

export interface ButtonProps extends Omit<JSX.HTMLAttributes<HTMLElement>, 'ref'> {
  readonly variant?: ButtonVariant;
  readonly size?: ButtonSize;
  readonly type?: JSX.ButtonHTMLAttributes<HTMLButtonElement>['type'];
  readonly disabled?: boolean;
  readonly name?: string;
  readonly value?: string;
  readonly form?: string;
  readonly ref?: (el: HTMLElement) => void;
  readonly class?: string;
  readonly children?: JSX.Element;
}

const variantClasses: Record<ButtonVariant, string> = {
  default:
    'bg-accent/14 text-accent-text border border-accent/25 hover:bg-accent/20 hover:border-accent/40 active:bg-accent/25',
  primary:
    'bg-btn-primary text-btn-primary-fg border border-fg/10 shadow-xs hover:bg-btn-primary-hover active:brightness-95',
  secondary:
    'bg-fg/6 text-fg border border-fg/12 hover:bg-fg/10 hover:border-fg/18 active:bg-fg/14',
  outline:
    'bg-transparent text-fg border border-fg/14 hover:bg-fg/6 hover:border-fg/22 active:bg-fg/10',
  ghost:
    'bg-transparent text-muted border border-transparent hover:bg-fg/8 hover:text-fg active:bg-fg/12',
  danger:
    'bg-transparent text-danger border border-danger/30 hover:bg-danger/12 hover:border-danger/50 active:bg-danger/18',
};

const sizeClasses: Record<ButtonSize, string> = {
  sm: 'h-control-md px-2.5 text-xs rounded-control gap-1.5',
  md: 'h-control-lg px-3 text-sm rounded-control gap-1.5',
  lg: 'h-9 px-4 text-sm rounded-control gap-2',
  icon: 'size-control-md p-0 rounded-control flex items-center justify-center',
};

/** Layout utilities that must live on the disabled-with-title wrapper span, not the button. */
const LAYOUT_TOKEN =
  /^(?:w-|min-w-|max-w-|grow(?:-|$)|shrink-0$|flex-1$|flex-auto$|self-|justify-self-|col-span-|row-span-)/;

/** Layout tokens that size the wrapper's width; the inner button then fills it. */
const WIDTH_TOKEN = /^(?:w-|min-w-|max-w-|grow(?:-|$)|flex-1$|flex-auto$)/;

/**
 * Splits a class string into layout utilities (width, flex sizing, grid placement,
 * self alignment) and everything else. Variant-prefixed tokens such as `md:w-full`
 * stay in `rest`.
 */
export function splitLayoutClasses(cls?: string): { layout: string; rest: string } {
  const layout: string[] = [];
  const rest: string[] = [];
  for (const token of (cls ?? '').split(/\s+/)) {
    if (token === '') {
      continue;
    }
    (LAYOUT_TOKEN.test(token) ? layout : rest).push(token);
  }
  return { layout: layout.join(' '), rest: rest.join(' ') };
}

/**
 * Forwards keyboard Enter/Space activation for `<div role="button">` fallbacks used when
 * `draggable` is active (Blink/WebView2 suppresses HTML5 dragstart on native `<button>`).
 */
export function forwardDivButtonKeyDown(
  event: KeyboardEvent & { currentTarget: HTMLElement; target: Element },
  disabled: boolean | undefined,
  onKeyDown: JSX.EventHandlerUnion<HTMLElement, KeyboardEvent> | undefined,
): void {
  if (typeof onKeyDown === 'function') {
    onKeyDown(event);
  }
  if (event.defaultPrevented || disabled === true) {
    return;
  }
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault();
    event.currentTarget.click();
  }
}

export function isDraggableProp(value: unknown): boolean {
  return value === true || value === 'true';
}

export function Button(props: ButtonProps): JSX.Element {
  const [local, btnAttrs, others] = splitProps(
    props,
    ['variant', 'size', 'class', 'children', 'draggable', 'onClick', 'onKeyDown'],
    ['type', 'disabled', 'name', 'value', 'form'],
  );

  // NOTE: never use `disabled:pointer-events-none` here — disabled controls
  // suppress mouse events by default, so a native `title=` tooltip would never
  // show. Keep hover events alive (cursor-not-allowed) and mirror the title
  // onto a wrapper span so it still shows while disabled.
  const titleText = (): string => {
    const raw = (others as { title?: unknown }).title;
    return typeof raw === 'string' ? raw : '';
  };

  const disabledWithTitle = (): boolean => btnAttrs.disabled === true && titleText() !== '';

  // Layout utilities move to the wrapper so a w-full / flex-1 / grid-child button
  // keeps its size when it becomes disabled-with-title.
  const wrapperLayout = (): string => splitLayoutClasses(local.class).layout;
  const wrapperFillsWidth = (): boolean =>
    wrapperLayout()
      .split(' ')
      .some((token) => WIDTH_TOKEN.test(token));

  const renderButton = (fillWidth: boolean): JSX.Element => {
    const sharedClass = (): string =>
      cn(
        'inline-flex items-center justify-center font-medium select-none transition-fast outline-hidden focus-visible:ring-2 focus-visible:ring-accent aria-invalid:ring-2 aria-invalid:ring-danger/50 aria-invalid:border-danger disabled:cursor-not-allowed disabled:opacity-45 cursor-pointer active:scale-[0.98]',
        btnAttrs.disabled === true && 'cursor-not-allowed opacity-45',
        variantClasses[local.variant ?? 'default'],
        sizeClasses[local.size ?? 'md'],
        fillWidth && 'w-full',
        local.class,
      );

    return (
      <Show
        when={isDraggableProp(local.draggable)}
        fallback={
          <button
            type={btnAttrs.type ?? 'button'}
            disabled={btnAttrs.disabled}
            name={btnAttrs.name}
            value={btnAttrs.value}
            form={btnAttrs.form}
            class={sharedClass()}
            onClick={local.onClick}
            onKeyDown={local.onKeyDown}
            {...others}
          >
            {local.children}
          </button>
        }
      >
        <div
          role="button"
          tabIndex={btnAttrs.disabled === true ? -1 : (others.tabIndex ?? 0)}
          aria-disabled={btnAttrs.disabled === true ? 'true' : undefined}
          draggable={btnAttrs.disabled !== true}
          class={sharedClass()}
          onClick={(e) => {
            if (btnAttrs.disabled === true) {
              e.preventDefault();
              return;
            }
            if (typeof local.onClick === 'function') {
              local.onClick(e);
            }
          }}
          onKeyDown={(e) => forwardDivButtonKeyDown(e, btnAttrs.disabled, local.onKeyDown)}
          {...others}
        >
          {local.children}
        </div>
      </Show>
    );
  };

  return (
    <Show when={disabledWithTitle()} fallback={renderButton(false)}>
      <span class={cn('inline-flex', wrapperLayout())} title={titleText()}>
        {renderButton(wrapperFillsWidth())}
      </span>
    </Show>
  );
}
