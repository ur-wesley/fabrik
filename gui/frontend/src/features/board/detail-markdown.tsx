import { splitProps } from 'solid-js';
import type { JSX } from 'solid-js';
import { RichMarkdown } from '../../components/markdown';

export interface MarkdownTextProps {
  readonly text: string;
}

/**
 * Board markdown render — full RichMarkdown stack (GFM, math, alerts,
 * diagrams, Shiki highlighting). XSS-safe — no raw innerHTML of source.
 */
export function MarkdownText(props: MarkdownTextProps): JSX.Element {
  const [local] = splitProps(props, ['text']);
  return <RichMarkdown source={local.text} />;
}
