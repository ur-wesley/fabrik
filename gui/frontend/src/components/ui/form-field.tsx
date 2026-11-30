import { Show, createUniqueId, splitProps, untrack, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FIELD_LABEL_CLASS } from './field-classes';

/** Ids and state handed to a render-prop child so the control can be wired to label and messages. */
export interface FormFieldControl {
  readonly id: string;
  readonly describedBy: string | undefined;
  readonly invalid: boolean;
}

export interface FormFieldProps {
  readonly label: string;
  /** Id of the control to label. Plain children get a `<label for>` only when this is set. */
  readonly for?: string;
  readonly error?: string | null;
  /** Overrides the generated id of the error message. */
  readonly errorId?: string;
  readonly helper?: string | null;
  readonly class?: string;
  /** Extra classes merged onto the label (cn), e.g. to restyle it for a specific surface. */
  readonly labelClass?: string;
  /**
   * Either the control itself, or a render prop that receives the generated
   * id, `aria-describedby` target and invalid state for the control.
   */
  readonly children: JSX.Element | ((field: FormFieldControl) => JSX.Element);
}

function isRenderProp(
  children: FormFieldProps['children'],
): children is (field: FormFieldControl) => JSX.Element {
  return typeof children === 'function';
}

export function FormField(props: FormFieldProps): JSX.Element {
  const [local] = splitProps(props, [
    'label',
    'for',
    'error',
    'errorId',
    'helper',
    'class',
    'labelClass',
    'children',
  ]);
  const uid = createUniqueId();
  const controlId = (): string => local.for ?? `ff-${uid}`;
  const helperId = `ff-${uid}-helper`;
  const errorId = (): string => local.errorId ?? `ff-${uid}-error`;
  const hasError = (): boolean =>
    local.error !== null && local.error !== undefined && local.error !== '';
  const hasHelper = (): boolean =>
    local.helper !== null && local.helper !== undefined && local.helper !== '';
  const describedBy = (): string | undefined => {
    if (hasError()) {
      return errorId();
    }
    return hasHelper() ? helperId : undefined;
  };

  // Getters keep the control reactive without re-running the render prop,
  // so typing never remounts the input when an error appears or clears.
  // Resolved once: the render prop must not re-run when error state changes.
  const children = untrack(() => local.children);
  const control: JSX.Element = isRenderProp(children)
    ? children({
        get id() {
          return controlId();
        },
        get describedBy() {
          return describedBy();
        },
        get invalid() {
          return hasError();
        },
      })
    : children;
  const labelIsLinked = (): boolean =>
    isRenderProp(children) || (local.for !== undefined && local.for !== '');
  const labelClass = (): string => cn(FIELD_LABEL_CLASS, local.labelClass);

  return (
    <div class={cn(local.class)}>
      <Show when={local.label !== ''}>
        <Show when={labelIsLinked()} fallback={<span class={labelClass()}>{local.label}</span>}>
          <label for={controlId()} class={labelClass()}>
            {local.label}
          </label>
        </Show>
      </Show>
      {control}
      <Show
        when={hasError()}
        fallback={
          <Show when={local.helper}>
            {(helper) => (
              <p id={helperId} class="mt-1 text-xs leading-tight text-muted">
                {helper()}
              </p>
            )}
          </Show>
        }
      >
        <p id={errorId()} role="alert" class="mt-1 text-xs leading-tight text-danger">
          {local.error}
        </p>
      </Show>
    </div>
  );
}
