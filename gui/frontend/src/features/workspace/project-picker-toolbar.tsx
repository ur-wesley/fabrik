import { type JSX, Show } from 'solid-js';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { Spinner } from '../../components/ui/spinner';
import type { PickerMode } from './project-picker-mode';

export interface ProjectPickerToolbarProps {
  readonly mode: PickerMode;
  readonly value: string;
  readonly placeholder: string;
  readonly onInput: (value: string) => void;
  readonly onParent: () => void;
  readonly canGoUp: boolean;
  readonly browsing: boolean;
  /** Local environments only: opens the OS folder dialog. Omit to hide the button. */
  readonly onSelectDirectory?: () => void;
  readonly onToggleHidden?: () => void;
  readonly showHidden: boolean;
  readonly onClose: () => void;
}

/**
 * Top row of the picker's right pane: parent-folder step, the path/filter field, the OS folder
 * dialog, the hidden-folder toggle and close. The field doubles as the browsed path bar, so the
 * user always sees the folder whose folders are listed.
 */
export function ProjectPickerToolbar(props: ProjectPickerToolbarProps): JSX.Element {
  return (
    <Show
      when={props.mode === 'create'}
      fallback={
        <div class="flex items-center gap-1.5 border-b border-line px-3 py-2.5">
          <IconButton
            icon="i-mdi-arrow-up"
            label="Parent folder"
            size="sm"
            disabled={props.mode !== 'browse' || !props.canGoUp}
            onClick={props.onParent}
          />
          <Input
            size="md"
            class="min-w-0 flex-1"
            autofocus
            autocomplete="off"
            spellcheck={false}
            aria-label="Filter projects"
            placeholder={props.placeholder}
            value={props.value}
            onInput={(event) => props.onInput(event.currentTarget.value)}
          />
          <Show when={props.onSelectDirectory}>
            {(selectDirectory) => (
              <IconButton
                icon={props.browsing ? undefined : 'i-mdi-folder-open-outline'}
                label="Select directory"
                shortcut="Mod+O"
                size="sm"
                disabled={props.browsing}
                onClick={selectDirectory()}
              >
                <Show when={props.browsing}>
                  <Spinner size="sm" />
                </Show>
              </IconButton>
            )}
          </Show>
          <Show when={props.onToggleHidden}>
            {(toggleHidden) => (
              <IconButton
                icon={props.showHidden ? 'i-mdi-eye-outline' : 'i-mdi-eye-off-outline'}
                label="Toggle hidden folders"
                size="sm"
                variant="toolbar"
                active={props.showHidden}
                onClick={toggleHidden()}
              />
            )}
          </Show>
          <IconButton icon="i-mdi-close" label="Close" size="sm" onClick={props.onClose} />
        </div>
      }
    >
      <div class="flex items-center gap-1.5 border-b border-line px-3 py-2.5">
        <span class="i-mdi-folder-plus-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-title text-fg">New project</span>
        <IconButton icon="i-mdi-close" label="Close" size="sm" onClick={props.onClose} />
      </div>
    </Show>
  );
}
