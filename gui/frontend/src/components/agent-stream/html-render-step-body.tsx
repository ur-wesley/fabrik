import { Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import {
  htmlRenderTitleForStep,
  isHtmlRenderTool,
  type HtmlRenderStepProbe,
} from './html-render-events';

/**
 * A step that published an inline page says so in one line. The frame above the reply already
 * shows the page, so the step never repeats its input and never prints the document.
 */
function HtmlRenderStepNote(props: { readonly title: string }): JSX.Element {
  return (
    <p class={cn('flex items-center gap-1.5 px-1 py-0.5 text-meta text-muted')}>
      <span class={cn('i-mdi-image-outline size-3.5 shrink-0 text-accent')} aria-hidden="true" />
      <span class={cn('shrink-0')}>Rendered</span>
      <span class={cn('min-w-0 flex-1 truncate font-medium text-fg')}>{props.title}</span>
      <span class={cn('i-mdi-arrow-down size-3.5 shrink-0')} aria-hidden="true" />
    </p>
  );
}

/**
 * The expandable body of a tool step: the note for a published page, the raw payload
 * otherwise. Shared by the inline single-step row and the multi-step fold.
 */
export function StepHtmlBody(props: {
  readonly step: HtmlRenderStepProbe & {
    readonly tool?: string;
    readonly status?: string;
    readonly stepKind?: string;
  };
  readonly containInParentScroll?: boolean;
}): JSX.Element {
  const payload = (): string => {
    const outputBody = props.step.outputBody ?? '';
    return outputBody !== '' ? outputBody : (props.step.body ?? '');
  };
  const isRenderStep = (): boolean => {
    if (!isHtmlRenderTool(props.step.tool ?? props.step.label)) {
      return false;
    }
    const status = (props.step.status ?? '').trim().toLowerCase();
    if (props.step.stepKind === 'error' || status === 'error') {
      return false;
    }
    if (
      props.step.htmlRender === undefined &&
      (status === 'failed' || status === 'failure' || status === 'cancelled')
    ) {
      return false;
    }
    return true;
  };
  return (
    <Show
      when={isRenderStep()}
      fallback={
        <pre
          class={cn(
            'min-w-0 max-w-full select-text whitespace-pre-wrap break-words rounded-control border border-line bg-panel p-2 text-code leading-relaxed text-fg',
            props.containInParentScroll !== true && 'max-h-52 overflow-auto',
          )}
        >
          {payload()}
        </pre>
      }
    >
      <HtmlRenderStepNote title={htmlRenderTitleForStep(props.step)} />
    </Show>
  );
}
