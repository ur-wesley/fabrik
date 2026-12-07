import { createMemo, For, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { type MdKind, tokenizeDraft } from './composer-draft-tokens';

const ZERO_WIDTH_SPACE = '\u200B';

function markdownAttribute(kinds: ReadonlySet<MdKind>): string | undefined {
  return kinds.size === 0 ? undefined : [...kinds].join(' ');
}

/**
 * Read-only mirror of a composer draft that colours mentions and inline
 * markdown markers inline.
 *
 * It must sit directly behind a `<textarea>` that uses `text-transparent
 * caret-fg` (so only the mirror's glyphs show), with identical font, line
 * height, padding, letter spacing and wrapping, so both layers line up. The
 * parent element must be `relative`; this layer is `absolute inset-0`.
 * `scrollTop` mirrors the textarea's scroll offset so the layers stay aligned
 * when the draft overflows.
 */
export function ComposerDraftHighlight(props: {
  readonly draft: string;
  readonly knownPaths?: ReadonlySet<string>;
  readonly scrollTop: number;
  readonly markdown?: boolean;
  readonly class?: string;
}): JSX.Element {
  const spans = createMemo(() =>
    tokenizeDraft(props.draft, props.knownPaths, { markdown: props.markdown ?? true }),
  );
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
        <For each={spans()}>
          {(span) =>
            span.mention === null ? (
              <span data-md={markdownAttribute(span.md)}>{span.text}</span>
            ) : (
              <mark
                class="composer-mention"
                data-kind={span.mention}
                data-md={markdownAttribute(span.md)}
              >
                {span.text}
              </mark>
            )
          }
        </For>
        {ZERO_WIDTH_SPACE}
      </div>
    </div>
  );
}
