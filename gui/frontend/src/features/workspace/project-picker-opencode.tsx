import { For, type JSX, Show } from 'solid-js';
import { EmptyState } from '../../components/ui/empty-state';
import { SkeletonList } from '../../components/ui/skeleton';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import type { OpenCodeProject } from '../../types/workspace';
import { ProjectPickerRow } from './project-picker-row';

export interface ProjectPickerOpenCodePaneProps {
  readonly projects: readonly OpenCodeProject[];
  readonly loading: boolean;
  readonly error: string;
  readonly isActive: (path: string) => boolean;
  readonly isAdded: (path: string) => boolean;
  readonly selectedIndex: number;
  readonly onChoose: (path: string) => void;
}

/** The From OpenCode surface: the projects OpenCode already knows, newest first. */
export function ProjectPickerOpenCodePane(props: ProjectPickerOpenCodePaneProps): JSX.Element {
  return (
    <div class="flex flex-col gap-1">
      <Show when={props.loading && props.projects.length === 0}>
        <SkeletonList count={4} label="Loading OpenCode projects" />
      </Show>
      <Show when={props.error !== ''}>
        <p role="alert" class="px-2 py-1 text-meta text-danger">
          {props.error}
        </p>
      </Show>
      <Show when={!props.loading && props.error === '' && props.projects.length === 0}>
        <EmptyState
          variant="compact"
          icon="i-mdi-history"
          title="No OpenCode projects found"
          hint="Open a folder in OpenCode and it shows up here"
        />
      </Show>
      <For each={props.projects}>
        {(project, index) => (
          <ProjectPickerRow
            kind="opencode"
            path={project.path}
            name={project.name}
            subtitle={formatCurrentDisplayPath(project.parent)}
            isActive={props.isActive(project.path)}
            added={props.isAdded(project.path)}
            selected={props.selectedIndex === index()}
            isFabrik={project.is_fabrik}
            isGit={project.is_git}
            vcs={project.vcs}
            onChoose={props.onChoose}
          />
        )}
      </For>
    </div>
  );
}
