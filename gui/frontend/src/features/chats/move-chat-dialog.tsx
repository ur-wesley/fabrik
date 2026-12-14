import {
  createEffect,
  createMemo,
  createSignal,
  For,
  on,
  onCleanup,
  Show,
  splitProps,
  type JSX,
} from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { SkeletonList } from '../../components/ui/skeleton';
import { useOptionalAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { normalizeProjectRepoPath } from '../../lib/canvas-project';
import { normalizeRepoPath, repoPathKey, shortName } from '../../lib/repo';
import type { CanvasACPSession, CanvasProject } from '../../types/canvas';
import { isChatArchived, sessionParentId, sessionThreadKind } from './chats-types';
import { sessionWorktreePath } from '../../types/canvas';
import { requestProjectPickerIntent } from '../workspace/project-picker-intent';

const CHILD_THREAD_KINDS: ReadonlySet<string> = new Set([
  'delegate',
  'delegated',
  'subagent',
  'sub-agent',
  'child',
]);

/**
 * Why a session cannot be moved, or '' when it can. Mirrors the backend rules:
 * archived sessions, chats with an active git worktree, and child/subagent threads
 * cannot be re-homed.
 */
export function moveSessionBlockedReason(session: CanvasACPSession | null | undefined): string {
  if (session === null || session === undefined) {
    return 'No chat is selected.';
  }
  if (isChatArchived(session)) {
    return 'Archived chats cannot be moved to another project.';
  }
  if (sessionWorktreePath(session).trim() !== '') {
    return 'Chats with an active git worktree cannot be moved.';
  }
  if (sessionParentId(session) !== '' || CHILD_THREAD_KINDS.has(sessionThreadKind(session))) {
    return 'Child or subagent threads cannot be moved.';
  }
  return '';
}

export interface MoveChatDialogProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly session: CanvasACPSession | null;
  readonly sessionTitle?: string | null;
  /** The session's current project repo; '' for a Home/Scratch chat. */
  readonly currentRepoPath?: string | null;
  readonly onMoved?: (result: Awaited<ReturnType<typeof api.moveChatSessionToProject>>) => void;
  /** Optional hook used when the user chooses "Create new project…". */
  readonly onCreateNewProject?: (session: CanvasACPSession) => void;
}

interface MoveTarget {
  readonly path: string;
  readonly name: string;
  readonly subtitle: string;
}

/**
 * Dialog that moves a chat session into an existing project or jumps straight into
 * creating a new project with the current chat checked for moving.
 */
export function MoveChatDialog(props: MoveChatDialogProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'onOpenChange',
    'session',
    'sessionTitle',
    'currentRepoPath',
    'onMoved',
    'onCreateNewProject',
  ]);
  const appContext = useOptionalAppContext();
  const [query, setQuery] = createSignal('');
  const [canvasProjects, setCanvasProjects] = createSignal<readonly CanvasProject[]>([]);
  const [sessionRepo, setSessionRepo] = createSignal('');
  const [loading, setLoading] = createSignal(false);
  const [busyPath, setBusyPath] = createSignal<string | null>(null);
  const [error, setError] = createSignal('');

  const blockedReason = createMemo(() => moveSessionBlockedReason(local.session));
  const blocked = (): boolean => blockedReason() !== '';

  createEffect(
    on(
      () => local.open,
      (open) => {
        if (open) {
          setQuery('');
          setError('');
          setBusyPath(null);
        }
      },
    ),
  );

  createEffect(
    on(
      () => [local.open, local.session?.id ?? ''] as const,
      ([open]) => {
        if (!open) {
          return;
        }
        const session = local.session;
        let alive = true;
        onCleanup(() => {
          alive = false;
        });
        setLoading(true);
        setError('');
        const load = async (): Promise<void> => {
          try {
            const res = await api.canvasListProjects();
            if (!alive) {
              return;
            }
            const projects = res.isOk() ? res.value : [];
            setCanvasProjects(projects);
            const explicitRepo = local.currentRepoPath;
            if (explicitRepo !== undefined && explicitRepo !== null) {
              setSessionRepo(normalizeProjectRepoPath(explicitRepo));
              return;
            }
            if (session !== null && session.board_id.trim() !== '') {
              const boardRes = await api.canvasGetBoard(session.board_id);
              if (!alive) {
                return;
              }
              if (boardRes.isOk()) {
                const project = projects.find((entry) => entry.id === boardRes.value.project_id);
                setSessionRepo(normalizeProjectRepoPath(project?.repo_path));
                return;
              }
            }
            setSessionRepo('');
          } catch (loadError) {
            if (alive) {
              setError(loadError instanceof Error ? loadError.message : String(loadError));
            }
          } finally {
            if (alive) {
              setLoading(false);
            }
          }
        };
        void load();
      },
    ),
  );

  const targets = createMemo((): readonly MoveTarget[] => {
    const projectsByKey = new Map<string, CanvasProject>();
    for (const project of canvasProjects()) {
      const key = repoPathKey(normalizeProjectRepoPath(project.repo_path));
      if (key !== '') {
        projectsByKey.set(key, project);
      }
    }
    const excludedKey = repoPathKey(sessionRepo());
    const seen = new Set<string>();
    const out: MoveTarget[] = [];
    const add = (rawPath: string): void => {
      const normalized = normalizeRepoPath(rawPath);
      const key = repoPathKey(normalized);
      if (key === '' || key === excludedKey || seen.has(key)) {
        return;
      }
      seen.add(key);
      const project = projectsByKey.get(key);
      const title = (project?.title ?? '').trim();
      out.push({
        path: normalized,
        name: title !== '' ? title : shortName(normalized) || normalized,
        subtitle: normalized,
      });
    };
    for (const tab of appContext?.[0].openTabs ?? []) {
      add(tab);
    }
    for (const repo of appContext?.[0].recentRepos ?? []) {
      add(repo.path);
    }
    for (const project of canvasProjects()) {
      add(project.repo_path ?? '');
    }
    return out;
  });

  const filteredTargets = createMemo((): readonly MoveTarget[] => {
    const needle = query().trim().toLowerCase();
    if (needle === '') {
      return targets();
    }
    return targets().filter(
      (target) =>
        target.name.toLowerCase().includes(needle) ||
        target.subtitle.toLowerCase().includes(needle),
    );
  });

  const close = (): void => {
    local.onOpenChange(false);
  };

  const moveTo = async (path: string): Promise<void> => {
    const session = local.session;
    if (session === null || blocked() || busyPath() !== null) {
      return;
    }
    setBusyPath(path);
    setError('');
    try {
      const result = await api.moveChatSessionToProject(session.id, path, true);
      local.onMoved?.(result);
      close();
    } catch (moveError) {
      setError(moveError instanceof Error ? moveError.message : String(moveError));
    } finally {
      setBusyPath(null);
    }
  };

  const createNewProject = (): void => {
    const session = local.session;
    if (session === null || blocked()) {
      return;
    }
    requestProjectPickerIntent({
      mode: 'create',
      activeChatSessionId: session.id,
      moveCurrentChat: true,
    });
    close();
    if (local.onCreateNewProject !== undefined) {
      local.onCreateNewProject(session);
      return;
    }
    appContext?.[1].setPicker(true);
  };

  const dialogTitle = (): string => {
    const title = (local.sessionTitle ?? local.session?.title ?? '').trim();
    return title !== '' ? `Move "${title}" to project` : 'Move chat to project';
  };

  return (
    <Dialog open={local.open} onOpenChange={local.onOpenChange}>
      <DialogContent size="md" height="h-[min(34rem,84vh)]" class="p-0">
        <DialogHeader>
          <DialogTitle>{dialogTitle()}</DialogTitle>
          <DialogDescription class="mt-0.5">
            Choose an existing project or create a new one for this chat.
          </DialogDescription>
        </DialogHeader>
        <DialogBody class="flex min-h-0 flex-1 flex-col gap-3 p-3">
          <Show when={blocked()}>
            <p
              role="note"
              class="rounded-control border border-warning/30 bg-warning-bg px-2.5 py-2 text-meta text-fg"
            >
              {blockedReason()}
            </p>
          </Show>

          <Button
            type="button"
            variant="primary"
            size="md"
            class="w-full justify-start"
            disabled={blocked()}
            onClick={createNewProject}
          >
            <span class="i-mdi-folder-plus-outline size-4 shrink-0" aria-hidden="true" />
            <span>Create new project…</span>
          </Button>

          <Input
            size="md"
            aria-label="Filter projects"
            placeholder="Filter projects…"
            autocomplete="off"
            spellcheck={false}
            value={query()}
            onInput={(event) => setQuery(event.currentTarget.value)}
          />

          <Show when={error() !== ''}>
            <p role="alert" class="text-meta text-danger">
              {error()}
            </p>
          </Show>

          <div class="min-h-0 flex-1 overflow-y-auto">
            <Show
              when={!loading() || targets().length > 0}
              fallback={<SkeletonList count={4} variant="row" label="Loading projects" />}
            >
              <div class="flex flex-col gap-0.5">
                <For each={filteredTargets()}>
                  {(target) => {
                    const moving = (): boolean => busyPath() === target.path;
                    return (
                      <RowButton
                        class="min-h-row gap-2 px-2 py-1"
                        disabled={blocked() || busyPath() !== null}
                        data-testid={`move-target-${target.name}`}
                        onClick={() => void moveTo(target.path)}
                      >
                        <span
                          class="i-mdi-folder-outline size-4 shrink-0 text-muted"
                          aria-hidden="true"
                        />
                        <span class="flex min-w-0 flex-1 flex-col">
                          <span class="truncate text-body-strong text-fg">{target.name}</span>
                          <span class="truncate text-code text-muted">{target.subtitle}</span>
                        </span>
                        <Show when={moving()}>
                          <span class="text-meta text-muted">Moving…</span>
                        </Show>
                      </RowButton>
                    );
                  }}
                </For>
                <Show when={filteredTargets().length === 0 && !loading()}>
                  <p class="px-2 py-4 text-center text-meta text-muted">
                    {query().trim() === '' ? 'No other projects yet.' : 'No matching projects.'}
                  </p>
                </Show>
              </div>
            </Show>
          </div>
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
