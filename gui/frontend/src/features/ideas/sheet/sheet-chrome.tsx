import { Show, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { Kbd } from '../../../components/ui/kbd';
import { WindowChrome } from '../../workspace/window-chrome';

export const SAVE_FAILED_TEXT = 'Not saved yet. Trying again.';

function ideaCountLabel(count: number): string {
  return count === 1 ? '1 idea' : `${count} ideas`;
}

export interface SheetHeaderProps {
  readonly ideaCount: number;
  /** Provider and model in use, or why none is. */
  readonly aiLabel: string;
  readonly onShowMap: () => void;
}

/** Slim bar above the sheet: the way back, how much is on the sheet, and the window controls. */
export function SheetHeader(props: SheetHeaderProps): JSX.Element {
  return (
    <header class="flex h-11 shrink-0 items-center gap-3 px-2.5" data-testid="ideas-sheet-header">
      <Button size="sm" variant="ghost" onClick={() => props.onShowMap()}>
        <span class="i-mdi-arrow-left size-3.5" aria-hidden="true" />
        Back to ideas
        <Kbd combo="Esc" />
      </Button>
      <Show when={props.ideaCount > 0}>
        <span class="text-meta tabular-nums">{ideaCountLabel(props.ideaCount)} on this sheet</span>
      </Show>
      <div class="wails-drag wails-nc-caption min-w-4 flex-1 self-stretch" aria-hidden="true" />
      <Show when={props.aiLabel !== ''}>
        <span class="hidden min-w-0 items-center gap-1.5 text-meta sm:inline-flex">
          <span class="i-mdi-creation-outline size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{props.aiLabel}</span>
        </span>
      </Show>
      <WindowChrome />
    </header>
  );
}

export interface SheetFooterProps {
  readonly saveFailed: boolean;
  readonly onHelp: () => void;
}

/** Quiet line below the sheet: how writing works, or that saving is being retried. */
export function SheetFooter(props: SheetFooterProps): JSX.Element {
  return (
    <footer class="flex min-h-10 shrink-0 flex-wrap items-center justify-center gap-x-6 gap-y-1 px-6 py-2 text-meta">
      <Show
        when={!props.saveFailed}
        fallback={
          <p role="status" aria-live="polite" class="text-fg">
            {SAVE_FAILED_TEXT}
          </p>
        }
      >
        <span>Saves as you type. An empty line starts a new idea.</span>
        <Button size="sm" variant="ghost" onClick={() => props.onHelp()}>
          <span class="i-mdi-lightbulb-on-outline size-3.5" aria-hidden="true" />
          Help me go on
          <Kbd combo="Mod+I" />
        </Button>
        <span class="inline-flex items-center gap-1.5">
          <Kbd combo="Mod+Shift+L" /> Keep paragraph private
        </span>
      </Show>
    </footer>
  );
}
