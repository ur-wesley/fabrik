import { For, Show, createSignal, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { cn } from '../../lib/utils';

export interface ConversationTurn {
  readonly index: number;
  readonly total: number;
  readonly anchorId: string;
  readonly prompt: string;
  readonly preview: string;
  readonly timeLabel: string;
}

export interface ChatTurnRailProps {
  readonly turns: readonly ConversationTurn[];
  readonly activeIndex: number;
  readonly visibleIndices?: ReadonlySet<number>;
  readonly onJumpToTurn: (anchorId: string) => void;
}

function lineClass(isCurrent: boolean, isVisible: boolean): string {
  if (isCurrent) {
    return 'h-[3px] w-7 rounded-pill bg-fg transition-[width,background-color]';
  }
  if (isVisible) {
    return 'h-[2px] w-5 rounded-pill bg-fg/60 transition-[width,background-color] group-hover:w-7 group-hover:bg-fg';
  }
  return 'h-[2px] w-4 rounded-pill bg-muted/30 transition-[width,background-color] group-hover:w-6 group-hover:bg-muted';
}

function TurnPreviewCard(props: { readonly turn: ConversationTurn }): JSX.Element {
  const turn = (): ConversationTurn => props.turn;
  return (
    <div
      data-turn-preview="true"
      class="surface-floating pointer-events-none absolute left-8 top-1/2 z-30 w-72 -translate-y-1/2 rounded-floating p-3 text-fg"
    >
      <p class="line-clamp-2 text-title leading-snug text-fg">
        <TruncateTip title={turn().prompt} triggerClass="block">
          {turn().prompt}
        </TruncateTip>
      </p>
      <Show when={turn().preview !== ''}>
        <p class="mt-1.5 line-clamp-3 text-meta leading-relaxed text-muted">
          <TruncateTip title={turn().preview} triggerClass="block">
            {turn().preview}
          </TruncateTip>
        </p>
      </Show>
      <p class="mt-2 flex items-center justify-between text-code tabular-nums text-muted">
        <span>
          {turn().index} of {turn().total}
        </span>
        <span>{turn().timeLabel}</span>
      </p>
    </div>
  );
}

export function ChatTurnRail(props: ChatTurnRailProps): JSX.Element {
  const [hovered, setHovered] = createSignal<number | null>(null);

  const hoveredTurn = (): ConversationTurn | undefined => {
    const idx = hovered();
    if (idx === null) {
      return undefined;
    }
    return props.turns.find((t) => t.index === idx);
  };

  const isCurrentTurn = (index: number): boolean => props.activeIndex === index;

  const isVisibleTurn = (index: number): boolean =>
    props.visibleIndices?.has(index) ?? isCurrentTurn(index);

  return (
    <div class="pointer-events-none absolute left-2 top-1/2 z-20 flex -translate-y-1/2 items-center">
      <nav
        aria-label="Conversation turns"
        class="pointer-events-auto flex max-h-96 flex-col items-center gap-[2px] overflow-y-auto py-1"
      >
        <For each={props.turns}>
          {(turn) => (
            <FastTip label={`Jump to turn ${turn.index} of ${turn.total}`}>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Jump to turn ${turn.index} of ${turn.total}`}
                aria-current={isCurrentTurn(turn.index) ? true : undefined}
                data-turn-dot={turn.index}
                data-turn-line={turn.index}
                onClick={() => {
                  props.onJumpToTurn(turn.anchorId);
                }}
                onMouseEnter={() => {
                  setHovered(turn.index);
                }}
                onMouseLeave={() => {
                  setHovered(null);
                }}
                onFocus={() => {
                  setHovered(turn.index);
                }}
                onBlur={() => {
                  setHovered(null);
                }}
                class="group flex h-[14px] w-6 items-center justify-center rounded-control"
              >
                <span
                  class={cn(lineClass(isCurrentTurn(turn.index), isVisibleTurn(turn.index)))}
                  aria-hidden="true"
                />
              </Button>
            </FastTip>
          )}
        </For>
      </nav>
      <Show when={hoveredTurn()}>{(turn) => <TurnPreviewCard turn={turn()} />}</Show>
    </div>
  );
}
