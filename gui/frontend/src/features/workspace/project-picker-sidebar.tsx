import { For, type JSX, Show } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { RowButton } from '../../components/ui/row-button';
import { repoPathKey } from '../../lib/repo';
import { cn } from '../../lib/utils';
import type { QuickPlace } from '../../types/workspace';
import type { PickerMode } from './project-picker-mode';

/** Map the backend's quick-place icon name onto a decorative MDI glyph. */
function placeIcon(icon: string): string {
  if (icon === 'home') {
    return 'i-mdi-home-outline';
  }
  if (icon === 'server') {
    return 'i-mdi-server-outline';
  }
  return 'i-mdi-folder-outline';
}

interface SidebarItemProps {
  readonly icon: string;
  readonly label: string;
  readonly count?: number;
  readonly active?: boolean;
  readonly disabled?: boolean;
  readonly onClick: () => void;
}

function SidebarItem(props: SidebarItemProps): JSX.Element {
  return (
    <RowButton
      class={cn(
        'h-row gap-2 px-2 text-body text-fg',
        props.active === true && 'bg-fg/10 font-medium',
      )}
      disabled={props.disabled}
      onClick={props.onClick}
    >
      <span
        class={cn(
          'size-4 shrink-0',
          props.active === true ? 'text-accent-text' : 'text-muted',
          props.icon,
        )}
        aria-hidden="true"
      />
      <span class="min-w-0 flex-1 truncate">{props.label}</span>
      <Show when={props.count !== undefined && props.count > 0}>
        <Badge variant="neutral">{props.count}</Badge>
      </Show>
    </RowButton>
  );
}

export interface ProjectPickerSidebarProps {
  readonly mode: PickerMode;
  readonly recentCount: number;
  readonly quickPlaces: readonly QuickPlace[];
  /** Folder the right pane is browsing; highlights the matching quick place. */
  readonly currentDir: string;
  readonly canClone: boolean;
  readonly canCreate: boolean;
  readonly showOpenCode: boolean;
  readonly onSelectRecent: () => void;
  readonly onSelectPlace: (path: string) => void;
  readonly onSelectClone: () => void;
  readonly onSelectCreate: () => void;
  readonly onSelectOpenCode: () => void;
}

/**
 * Left column of the project picker: the Recent list, the quick places the workspace reports
 * (home plus the parent folders of recent projects, or the server's shared roots), and the
 * alternate sources (clone, OpenCode).
 */
export function ProjectPickerSidebar(props: ProjectPickerSidebarProps): JSX.Element {
  const placeIsActive = (place: QuickPlace): boolean =>
    props.mode === 'browse' &&
    props.currentDir !== '' &&
    repoPathKey(place.path) === repoPathKey(props.currentDir);

  return (
    <div class="flex w-52 shrink-0 flex-col border-r border-line bg-sunken/70 sm:w-56">
      <h2 class="px-4 pt-3.5 pb-2 text-title font-semibold text-fg">Add project</h2>
      <nav class="flex flex-1 flex-col gap-0.5 overflow-y-auto px-2 pb-3" aria-label="Sources">
        <SidebarItem
          icon="i-mdi-clock-outline"
          label="Recent"
          count={props.recentCount}
          active={props.mode === 'recent'}
          onClick={props.onSelectRecent}
        />
        <For each={props.quickPlaces}>
          {(place) => (
            <SidebarItem
              icon={placeIcon(place.icon)}
              label={place.label}
              active={placeIsActive(place)}
              onClick={() => props.onSelectPlace(place.path)}
            />
          )}
        </For>
        <div class="mx-2 my-1.5 border-t border-line-subtle" />
        <SidebarItem
          icon="i-mdi-folder-plus-outline"
          label="New project"
          active={props.mode === 'create'}
          disabled={!props.canCreate}
          onClick={props.onSelectCreate}
        />
        <SidebarItem
          icon="i-mdi-source-branch"
          label="Clone repository"
          active={props.mode === 'clone'}
          disabled={!props.canClone}
          onClick={props.onSelectClone}
        />
        <Show when={props.showOpenCode}>
          <SidebarItem
            icon="i-mdi-history"
            label="From OpenCode"
            active={props.mode === 'opencode'}
            onClick={props.onSelectOpenCode}
          />
        </Show>
      </nav>
    </div>
  );
}
