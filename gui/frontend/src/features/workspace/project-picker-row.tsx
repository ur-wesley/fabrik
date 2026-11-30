import { type JSX, Show } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { CommandItem } from '../../components/ui/command';
import { cn } from '../../lib/utils';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';

export type PickerKind = 'tab' | 'recent' | 'exact' | 'dir';

export interface PickerRowProps {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  readonly kind: PickerKind;
  readonly isActive: boolean;
  readonly isFabrik?: boolean;
  readonly isGit?: boolean;
  readonly onChoose: (path: string) => void;
  readonly onDrillIn?: (path: string) => void;
  readonly onRemove?: (path: string) => void;
}

function rowIconClass(kind: PickerKind, isFabrik: boolean | undefined): string {
  if (kind === 'exact') {
    return 'i-mdi-folder-open-outline';
  }
  if (kind === 'dir' && isFabrik !== true) {
    return 'i-mdi-folder-outline';
  }
  return 'i-mdi-folder';
}

export function PickerRow(props: PickerRowProps): JSX.Element {
  const showRemove = (): boolean =>
    props.kind === 'recent' && !props.isActive && props.onRemove !== undefined;

  const displayTitle = (): string => (props.kind === 'exact' ? `Open ${props.name}` : props.name);

  const displaySubtitle = (): string =>
    formatCurrentDisplayPath(props.parent !== '' ? props.parent : props.path);

  const handleRemove = (event: MouseEvent): void => {
    event.stopPropagation();
    const remove = props.onRemove;
    if (remove !== undefined) {
      remove(props.path);
    }
  };

  const handleDrillIn = (event: MouseEvent): void => {
    event.stopPropagation();
    const drillIn = props.onDrillIn;
    if (drillIn !== undefined) {
      drillIn(props.path);
    }
  };

  return (
    <CommandItem
      value={props.path}
      keywords={[props.name, props.parent]}
      onSelect={() => {
        props.onChoose(props.path);
      }}
      class="flex w-full items-center justify-between gap-2"
    >
      <div class="flex min-w-0 items-center gap-2.5">
        <span
          class={cn(
            'size-4 shrink-0 text-current opacity-70',
            rowIconClass(props.kind, props.isFabrik),
          )}
          aria-hidden="true"
        />
        <div class="flex min-w-0 flex-col">
          <TruncateTooltip
            title={formatCurrentDisplayPath(props.path)}
            triggerClass="block truncate text-body font-medium"
          >
            <span>{displayTitle()}</span>
          </TruncateTooltip>
          <TruncateTooltip
            title={displaySubtitle()}
            triggerClass="block truncate text-code opacity-80"
          >
            <span>{displaySubtitle()}</span>
          </TruncateTooltip>
        </div>
      </div>
      <div class="flex shrink-0 items-center gap-1.5">
        <Show when={props.kind === 'tab'}>
          <Badge variant="info">tab</Badge>
        </Show>
        <Show when={props.isActive}>
          <Badge variant="success">Active</Badge>
        </Show>
        <Show when={props.isFabrik === true && props.kind !== 'tab'}>
          <Badge variant="purple">fabrik</Badge>
        </Show>
        <Show when={props.isFabrik !== true && props.isGit === true}>
          <Badge variant="neutral">git</Badge>
        </Show>
        <Show when={props.onDrillIn !== undefined}>
          <FastTip label="Browse inside (Tab)">
            <Button
              variant="ghost"
              size="icon"
              aria-label={`Browse inside ${props.name}`}
              onClick={handleDrillIn}
              class="size-6 hover:text-fg"
            >
              <span class="i-mdi-chevron-right size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>
        <Show when={showRemove()}>
          <FastTip label="Remove from recents">
            <Button
              variant="ghost"
              size="icon"
              aria-label="Remove from recents"
              onClick={handleRemove}
              class="size-6 hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>
      </div>
    </CommandItem>
  );
}
