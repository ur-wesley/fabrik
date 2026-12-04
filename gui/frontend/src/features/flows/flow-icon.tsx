import { Show, type JSX } from 'solid-js';
import { AgentGlyph, agentGlyphName } from '../../components/ui/agent-glyph';
import { cn } from '../../lib/utils';

export interface FlowIconProps {
  /** Node kind or catalog id. A kind that names a known agent renders its glyph. */
  readonly kind: string;
  /** MDI class used when the kind has no glyph. */
  readonly iconClass: string;
  /** Size and layout classes, applied to both the glyph and the MDI fallback. */
  readonly class?: string;
  /** Color for the MDI fallback only; the glyph keeps its own tone. */
  readonly toneClass?: string;
}

export function FlowIcon(props: FlowIconProps): JSX.Element {
  return (
    <Show
      when={agentGlyphName(props.kind)}
      fallback={
        <span class={cn(props.iconClass, props.class, props.toneClass)} aria-hidden="true" />
      }
    >
      {(name) => <AgentGlyph name={name()} class={props.class} />}
    </Show>
  );
}
