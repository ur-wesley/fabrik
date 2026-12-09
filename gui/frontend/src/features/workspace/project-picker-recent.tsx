import { For, type JSX, Show } from 'solid-js';
import { EmptyState } from '../../components/ui/empty-state';
import { SectionLabel } from '../../components/ui/section-label';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import type { RecentRepo } from '../../types/workspace';
import { ProjectPickerRow } from './project-picker-row';

export interface ProjectPickerRecentPaneProps {
  readonly tabs: readonly RecentRepo[];
  readonly recents: readonly RecentRepo[];
  readonly isActive: (path: string) => boolean;
  readonly selectedIndex: number;
  readonly onChoose: (path: string) => void;
  readonly onRemove: (path: string) => void;
}

/** The Recent surface: open tabs first, then the repositories outside the tab strip. */
export function ProjectPickerRecentPane(props: ProjectPickerRecentPaneProps): JSX.Element {
  const isEmpty = (): boolean => props.tabs.length === 0 && props.recents.length === 0;

  return (
    <div class="flex flex-col gap-1">
      <Show when={isEmpty()}>
        <EmptyState
          variant="compact"
          icon="i-mdi-clock-outline"
          title="No recent projects"
          hint="Browse a folder to add one"
        />
      </Show>
      <Show when={props.tabs.length > 0}>
        <SectionLabel as="h3" class="px-2 pt-1 pb-0.5">
          Open tabs
        </SectionLabel>
        <For each={props.tabs}>
          {(repo, index) => (
            <ProjectPickerRow
              kind="tab"
              path={repo.path}
              name={repo.name}
              subtitle={formatCurrentDisplayPath(repo.parent)}
              isActive={props.isActive(repo.path)}
              added
              selected={props.selectedIndex === index()}
              onChoose={props.onChoose}
            />
          )}
        </For>
      </Show>
      <Show when={props.recents.length > 0}>
        <SectionLabel as="h3" class="px-2 pt-1 pb-0.5">
          Recent
        </SectionLabel>
        <For each={props.recents}>
          {(repo, index) => (
            <ProjectPickerRow
              kind="recent"
              path={repo.path}
              name={repo.name}
              subtitle={formatCurrentDisplayPath(repo.parent)}
              isActive={props.isActive(repo.path)}
              added
              selected={props.selectedIndex === props.tabs.length + index()}
              onChoose={props.onChoose}
              onRemove={props.isActive(repo.path) ? undefined : props.onRemove}
            />
          )}
        </For>
      </Show>
    </div>
  );
}
