import type { JSX } from 'solid-js';
import {
  GlassSheetCommand,
  GlassSheetHeader,
  type GlassSheetMetaProps,
  GlassSheetPurpose,
} from './glass-sheet-parts';

export function GlassSheetBody(
  props: GlassSheetMetaProps & {
    readonly children?: JSX.Element;
    readonly variant?: 'sheet' | 'hint';
  },
): JSX.Element {
  const compact = (): boolean => props.variant === 'hint';
  return (
    <>
      <GlassSheetHeader iconClass={props.iconClass} title={props.title} />
      <GlassSheetPurpose class={compact() ? 'mt-1' : undefined}>{props.purpose}</GlassSheetPurpose>
      <GlassSheetCommand command={props.command} class={compact() ? 'mt-1.5' : undefined} />
      {props.children}
    </>
  );
}
