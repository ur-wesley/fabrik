import { For, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { tokenizeMentions } from './composer-mention-tokens';

/**
 * Read-only mirror of a composer draft that colours mentions inline.
 *
 * It must sit directly behind a `<textarea>` that uses `text-transparent
 * caret-fg` (so only the mirror's glyphs show), with identical font, line
 * height, padding, letter spacing and wrapping, so both layers line up. The
 * parent element must be `relative`; this layer is `absolute inset-0`.
 * `scrollTop` mirrors the textarea's scroll offset so the layers stay aligned
 * when the draft overflows.
 */
export function ComposerMentionHighlight(props: {
  readonly draft: string;
  readonly knownPaths?: ReadonlySet<string>;
  readonly scrollTop: number;
  readonly class?: string;
}): JSX.Element {
  const tokens = () => tokenizeMentions(props.draft, props.knownPaths);
  return (
    <div
      aria-hidden="true"
      class={cn(
        // guard-allow no-raw-text-size: mirror must match the bare Textarea's text-sm metrics glyph-for-glyph or highlights misalign
        'composer-highlight pointer-events-none absolute inset-0 overflow-hidden whitespace-pre-wrap break-words text-sm text-field-fg',
        props.class,
      )}
    >
      <div style={{ transform: `translateY(-${props.scrollTop}px)` }}>
        <For each={tokens()}>
          {(token) =>
            token.kind === null ? (
              <span>{token.text}</span>
            ) : (
              <mark class="composer-mention" data-kind={token.kind}>
                {token.text}
              </mark>
            )
          }
        </For>
        {'​'}
      </div>
    </div>
  );
}
