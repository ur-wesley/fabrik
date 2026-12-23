import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { RowButton } from '../../components/ui/row-button';
import { Spinner } from '../../components/ui/spinner';
import type { CanvasProject } from '../../types/canvas';
import { canvasProjectLabel } from '../../types/canvas';
import type { IdeasPromoteRequest } from './use-ideas-controller';

export interface IdeaPromoteDialogProps {
  readonly request: IdeasPromoteRequest | null;
  readonly projects: readonly CanvasProject[] | null;
  readonly onPick: (project: CanvasProject) => void;
  readonly onCancel: () => void;
}

/** Picks a project for "Turn into task" or "Add to canvas". */
export function IdeaPromoteDialog(props: IdeaPromoteDialogProps): JSX.Element {
  const title = (): string => (props.request?.kind === 'task' ? 'Turn into task' : 'Add to canvas');

  return (
    <Dialog
      open={props.request !== null}
      onOpenChange={(open) => {
        if (!open) {
          props.onCancel();
        }
      }}
    >
      <DialogContent size="sm">
        <DialogHeader>
          <DialogTitle>{title()}</DialogTitle>
          <DialogDescription>
            Pick a project. The idea stays as it is and remembers where it went.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <Show
            when={props.projects !== null}
            fallback={
              <div class="flex items-center justify-center gap-2 py-6 text-meta text-muted">
                <Spinner size="sm" /> Loading projects…
              </div>
            }
          >
            <Show
              when={(props.projects ?? []).length > 0}
              fallback={<p class="py-4 text-center text-body text-muted">No projects found.</p>}
            >
              <ul class="flex flex-col" data-testid="idea-promote-projects">
                <For each={props.projects ?? []}>
                  {(project) => (
                    <li>
                      <RowButton
                        class="px-2 py-1.5"
                        onClick={() => props.onPick(project)}
                        data-testid={`idea-promote-project-${project.id}`}
                      >
                        <span class="flex min-w-0 flex-col items-start">
                          <span class="truncate text-body-strong text-fg">
                            {canvasProjectLabel(project)}
                          </span>
                          <span class="truncate text-meta text-muted">
                            {(project.repo_path ?? '').trim() || 'No repository'}
                          </span>
                        </span>
                      </RowButton>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="secondary" onClick={props.onCancel}>
            Cancel
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
