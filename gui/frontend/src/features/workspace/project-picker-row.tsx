import { type JSX, Show } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { cn } from '../../lib/utils';

export type PickerRowKind = 'entry' | 'tab' | 'recent' | 'opencode';

export interface ProjectPickerRowProps {
  readonly kind: PickerRowKind;
  readonly path: string;
  readonly name: string;
  /** Second line; omitted for a single-line row. */
  readonly subtitle?: string;
  readonly isActive: boolean;
  readonly added: boolean;
  readonly selected: boolean;
  readonly isFabrik?: boolean;
  readonly isGit?: boolean;
  readonly vcs?: string;
  readonly onChoose: (path: string) => void;
  readonly onDrillIn?: (path: string) => void;
  /** Adds or opens this exact path, a sibling control to drilling in. */
  readonly onAdd?: (path: string) => void;
  readonly onRemove?: (path: string) => void;
}

function rowIcon(
  kind: PickerRowKind,
  isFabrik: boolean | undefined,
  isGit: boolean | undefined,
): string {
  if (kind === 'opencode') {
    return 'i-mdi-history';
  }
  if (kind === 'tab' || kind === 'recent') {
    return isFabrik === true ? 'i-mdi-folder' : 'i-mdi-folder-outline';
  }
  return isFabrik === true || isGit === true ? 'i-mdi-folder' : 'i-mdi-folder-outline';
}

/**
 * One picker row: a whole-row click target with the status on the right. Add, drill-in and
 * remove controls are absolutely positioned siblings, never nested buttons, because RowButton is
 * a real `<button>` and a button inside a button is invalid markup. The row reserves right padding
 * so its labels never slide under those controls.
 */
export function ProjectPickerRow(props: ProjectPickerRowProps): JSX.Element {
  const trailingControls = (): number =>
    (props.onAdd === undefined ? 0 : 1) +
    (props.onDrillIn === undefined ? 0 : 1) +
    (props.onRemove === undefined ? 0 : 1);

  const trailingPadding = (): string => {
    if (trailingControls() > 1) {
      return 'pr-24';
    }
    return trailingControls() === 1 ? 'pr-16' : 'pr-2';
  };

  const addLabel = (): string => (props.added || props.isActive ? 'Open' : 'Add');

  const handleAdd = (event: MouseEvent): void => {
    event.stopPropagation();
    props.onAdd?.(props.path);
  };

  const handleDrillIn = (event: MouseEvent): void => {
    event.stopPropagation();
    props.onDrillIn?.(props.path);
  };

  const handleRemove = (event: MouseEvent): void => {
    event.stopPropagation();
    props.onRemove?.(props.path);
  };

  return (
    <div class="group relative" data-selected={props.selected ? 'true' : undefined}>
      <RowButton
        class={cn(
          'gap-2 px-2',
          props.subtitle === undefined ? 'h-row' : 'min-h-row py-1',
          trailingPadding(),
          props.selected && 'bg-fg/8',
        )}
        aria-current={props.isActive ? 'true' : undefined}
        onClick={() => props.onChoose(props.path)}
      >
        <span
          class={cn('size-4 shrink-0 text-muted', rowIcon(props.kind, props.isFabrik, props.isGit))}
          aria-hidden="true"
        />
        <div class="flex min-w-0 flex-1 flex-col">
          <span class="truncate text-body-strong text-fg">{props.name}</span>
          <Show when={props.subtitle}>
            {(subtitle) => <span class="truncate text-code text-muted">{subtitle()}</span>}
          </Show>
        </div>
        <Show when={props.kind === 'tab'}>
          <Badge variant="info">tab</Badge>
        </Show>
        <Show when={props.isFabrik === true && props.kind !== 'tab'}>
          <Badge variant="purple">fabrik</Badge>
        </Show>
        <Show when={props.isGit === true && props.isFabrik !== true}>
          <Badge variant="neutral">git</Badge>
        </Show>
        <Show when={props.vcs}>{(vcs) => <Badge variant="neutral">{vcs()}</Badge>}</Show>
        <Show when={props.isActive}>
          <Badge variant="success">Active</Badge>
        </Show>
        <Show when={props.onAdd === undefined && !props.isActive && props.kind !== 'tab'}>
          <span
            class={cn(
              'text-meta text-muted',
              props.added
                ? 'opacity-100'
                : 'opacity-0 group-hover:opacity-100 group-data-[selected=true]:opacity-100',
            )}
          >
            {props.added ? 'Added' : 'Add'}
          </span>
        </Show>
      </RowButton>
      <Show when={trailingControls() > 0}>
        <div class="absolute inset-y-0 right-1 flex items-center gap-0.5">
          <Show when={props.onAdd}>
            <Button
              variant="ghost"
              size="sm"
              onClick={handleAdd}
              onKeyDown={(event) => event.stopPropagation()}
            >
              {addLabel()}
            </Button>
          </Show>
          <Show when={props.onDrillIn !== undefined}>
            <IconButton
              icon="i-mdi-chevron-right"
              label={`Browse inside ${props.name}`}
              size="sm"
              tooltip={false}
              onClick={handleDrillIn}
              onKeyDown={(event) => event.stopPropagation()}
            />
          </Show>
          <Show when={props.onRemove !== undefined}>
            <IconButton
              icon="i-mdi-close"
              label="Remove from recents"
              size="sm"
              tooltip={false}
              onClick={handleRemove}
              onKeyDown={(event) => event.stopPropagation()}
            />
          </Show>
        </div>
      </Show>
    </div>
  );
}
