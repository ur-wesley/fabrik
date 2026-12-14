import { createMemo, createSignal, onCleanup, onMount, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
import { useOptionalAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import type { CreateWorkspaceProjectResult } from '../../types/workspace';

const RESERVED_WINDOWS_NAMES: ReadonlySet<string> = new Set([
  'CON',
  'PRN',
  'AUX',
  'NUL',
  'COM1',
  'COM2',
  'COM3',
  'COM4',
  'COM5',
  'COM6',
  'COM7',
  'COM8',
  'COM9',
  'LPT1',
  'LPT2',
  'LPT3',
  'LPT4',
  'LPT5',
  'LPT6',
  'LPT7',
  'LPT8',
  'LPT9',
]);

/**
 * Validates a project folder name with the same rules the backend uses: one plain
 * folder name that is safe on Windows, macOS and Linux. Returns an error text or null.
 */
export function validateProjectName(raw: string): string | null {
  const name = raw;
  if (name.trim() === '') {
    return 'Project name is required.';
  }
  if (name !== name.trim()) {
    return 'Project name cannot start or end with spaces.';
  }
  if (name === '.' || name === '..') {
    return 'Choose a single folder name (not . or ..).';
  }
  if (name.startsWith('-')) {
    return 'Project name cannot start with "-".';
  }
  if (/[\\/]/u.test(name)) {
    return 'Project name must be a single folder name (no / or \\).';
  }
  for (const char of name) {
    const code = char.codePointAt(0) ?? 0;
    if (code <= 0x1f || code === 0x7f) {
      return 'Project name cannot contain control characters.';
    }
  }
  if (/[<>:"|?*]/u.test(name)) {
    return 'Project name cannot contain < > : " | ? *.';
  }
  if (/\s/u.test(name)) {
    return 'Project name cannot contain spaces.';
  }
  if (name.endsWith('.')) {
    return 'Project name cannot end with a dot.';
  }
  const stem = name.split('.')[0] ?? '';
  if (RESERVED_WINDOWS_NAMES.has(stem.toUpperCase())) {
    return `"${stem}" is a reserved Windows device name.`;
  }
  return null;
}

/** Full path preview for `<parent>/<name>`, using the parent's separator style. */
export function projectPathPreview(parentDir: string, name: string): string {
  const parent = parentDir.trim().replace(/[\\/]+$/u, '');
  const cleanName = name.trim();
  if (parent === '') {
    return cleanName;
  }
  if (cleanName === '') {
    return parent;
  }
  const sep = parent.includes('\\') || /^[a-zA-Z]:$/u.test(parent) ? '\\' : '/';
  return `${parent}${sep}${cleanName}`;
}

export interface NewProjectFormProps {
  /** True on a remote machine: the parent is chosen from the server's shared roots. */
  readonly remote: boolean;
  /** Server roots; a remote project must be created inside one of them. */
  readonly roots: readonly string[];
  /** Local mode only: browsed folder fallback when no default projects dir is known. */
  readonly defaultParentDir?: string;
  readonly initialName?: string;
  readonly activeChatSessionId?: string | null;
  readonly initialMoveCurrentChat?: boolean;
  readonly onCreated?: (result: CreateWorkspaceProjectResult) => void;
  readonly onCancel: () => void;
}

/**
 * Create a new project folder with optional Git and Fabrik initialization. Locally the
 * parent defaults to the workspace's default projects folder; remotely it is one of the
 * server's shared roots. When a chat is active the form can move that chat into the new
 * project right after creation.
 */
export function NewProjectForm(props: NewProjectFormProps): JSX.Element {
  const appContext = useOptionalAppContext();
  const [name, setName] = createSignal(props.initialName ?? '');
  const [nameTouched, setNameTouched] = createSignal(false);
  const [chosenParent, setChosenParent] = createSignal<string | null>(null);
  const [defaultDir, setDefaultDir] = createSignal('');
  const [title, setTitle] = createSignal('');
  const [gitInit, setGitInit] = createSignal(true);
  const [fabrikInit, setFabrikInit] = createSignal(true);
  const [moveCurrentChat, setMoveCurrentChat] = createSignal(props.initialMoveCurrentChat ?? false);
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal('');
  let cancelled = false;
  onCleanup(() => {
    cancelled = true;
  });

  const nameError = createMemo(() => validateProjectName(name()));
  const showNameError = (): boolean => nameTouched() || name().trim() !== '';
  const activeChatId = (): string => (props.activeChatSessionId ?? '').trim();
  const hasActiveChat = (): boolean => activeChatId() !== '';

  const parent = (): string => {
    const chosen = chosenParent();
    if (chosen !== null) {
      return chosen;
    }
    if ((props.defaultParentDir ?? '') !== '') {
      return props.defaultParentDir ?? '';
    }
    if (!props.remote) {
      return defaultDir();
    }
    return props.roots[0] ?? '';
  };
  const noRoots = (): boolean => props.remote && props.roots.length === 0 && parent() === '';
  const remoteParentOptions = createMemo(() => {
    const values = [...props.roots];
    const fallback = props.defaultParentDir ?? '';
    if (fallback !== '' && !values.includes(fallback)) {
      values.unshift(fallback);
    }
    return values.map((root) => ({ value: root, label: root }));
  });

  const pathPreview = createMemo(() => projectPathPreview(parent(), name()));

  const browseParent = async (): Promise<void> => {
    const res = await api.selectDirectory(parent());
    if (res.isOk() && res.value !== '') {
      setChosenParent(res.value);
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'o') {
      event.preventDefault();
      void browseParent();
    }
  };

  onMount(() => {
    if (props.remote) {
      return;
    }
    let active = true;
    onCleanup(() => {
      active = false;
    });
    void api.defaultProjectsDir().then((dir) => {
      const trimmed = dir.trim();
      if (active && trimmed !== '') {
        setDefaultDir(trimmed);
      }
    });
    window.addEventListener('keydown', handleKeyDown);
    onCleanup(() => {
      window.removeEventListener('keydown', handleKeyDown);
    });
  });

  const finishChatMove = async (result: CreateWorkspaceProjectResult): Promise<void> => {
    try {
      const moved = await api.moveChatSessionToProject(activeChatId(), result.path, true);
      if (cancelled) {
        return;
      }
      if (!moved.ok) {
        toast.error(`Created project ${result.title}, but moving the chat failed.`);
        return;
      }
      if (moved.deferred === true) {
        toast.info(
          `Created project ${result.title}; chat will move when the current turn finishes`,
        );
        return;
      }
      appContext?.[1].navigateCanvas({
        boardId: moved.board_id,
        sessionId: moved.session?.id ?? activeChatId(),
      });
    } catch (moveError) {
      if (!cancelled) {
        toast.error(
          `Created project ${result.title}, but moving the chat failed: ${
            moveError instanceof Error ? moveError.message : String(moveError)
          }`,
        );
      }
    }
  };

  const submit = async (event: Event): Promise<void> => {
    event.preventDefault();
    if (busy()) {
      return;
    }
    setNameTouched(true);
    const validation = nameError();
    if (validation !== null) {
      setError(validation);
      return;
    }
    const cleanName = name().trim();
    const cleanParent = parent().trim();
    if (cleanParent === '') {
      setError(
        noRoots()
          ? 'The server has not reported its folders yet.'
          : 'Choose a parent folder for the new project.',
      );
      return;
    }
    setBusy(true);
    setError('');
    try {
      const result = await api.createProject({
        name: cleanName,
        parentDir: cleanParent,
        title: title().trim() || cleanName,
        gitInit: gitInit(),
        fabrikInit: fabrikInit(),
      });
      if (cancelled) {
        return;
      }
      if (result.warnings !== undefined && result.warnings !== null && result.warnings.length > 0) {
        toast.warning(result.warnings.join('\n'));
      }
      appContext?.[1].setCurrentRepo(result.path);
      if (moveCurrentChat() && hasActiveChat()) {
        await finishChatMove(result);
      }
      if (!cancelled) {
        props.onCreated?.(result);
        setBusy(false);
      }
    } catch (submitError) {
      if (!cancelled) {
        setError(submitError instanceof Error ? submitError.message : String(submitError));
        setBusy(false);
      }
    }
  };

  return (
    <form class="flex flex-col gap-3 p-3" onSubmit={(event) => void submit(event)}>
      <Show when={noRoots()}>
        <p role="note" class="text-meta text-muted">
          Server folders are not available yet, so a project cannot be placed. Creating unlocks once
          the server reports its folders.
        </p>
      </Show>
      <fieldset disabled={noRoots()} class="flex min-w-0 flex-col gap-3 border-0 p-0">
        <FormField
          label="Project name"
          error={showNameError() ? nameError() : null}
          helper="One folder name, no slashes or spaces."
        >
          {(field) => (
            <Input
              id={field.id}
              aria-label="Project name"
              aria-invalid={field.invalid}
              aria-describedby={field.describedBy}
              invalid={field.invalid}
              autocomplete="off"
              spellcheck={false}
              placeholder="my-project"
              value={name()}
              onInput={(event) => {
                setNameTouched(true);
                setName(event.currentTarget.value);
              }}
            />
          )}
        </FormField>
        <Show
          when={props.remote}
          fallback={
            <FormField label="Parent folder">
              <div class="flex items-center gap-1.5">
                <Input
                  aria-label="Parent folder"
                  class="min-w-0 flex-1"
                  autocomplete="off"
                  spellcheck={false}
                  value={parent()}
                  onInput={(event) => setChosenParent(event.currentTarget.value)}
                />
                <IconButton
                  icon="i-mdi-folder-open-outline"
                  label="Choose parent folder"
                  shortcut="Mod+O"
                  onClick={() => void browseParent()}
                />
              </div>
            </FormField>
          }
        >
          <FormField label="Parent folder on the server">
            <SelectField
              aria-label="Parent folder"
              value={parent()}
              disabled={noRoots()}
              options={remoteParentOptions()}
              placeholder="No shared folders yet"
              onChange={(next) => setChosenParent(next)}
            />
          </FormField>
        </Show>
        <FormField label="Display title" helper="Optional; defaults to the project name.">
          <Input
            aria-label="Display title"
            autocomplete="off"
            placeholder={name().trim() || 'Defaults to the project name'}
            value={title()}
            onInput={(event) => setTitle(event.currentTarget.value)}
          />
        </FormField>
        <div class="flex flex-col gap-2">
          <Checkbox
            checked={gitInit()}
            onChange={(checked) => setGitInit(checked)}
            label="Initialize Git repository"
          />
          <Checkbox
            checked={fabrikInit()}
            onChange={(checked) => setFabrikInit(checked)}
            label="Initialize Fabrik"
          />
          <Show when={hasActiveChat()}>
            <Checkbox
              checked={moveCurrentChat()}
              onChange={(checked) => setMoveCurrentChat(checked)}
              label="Move current chat into this project"
            />
          </Show>
        </div>
        <Show when={pathPreview() !== ''}>
          <div class="flex min-w-0 items-center gap-1.5 rounded-control border border-line bg-field/60 px-2.5 py-1.5">
            <span class="i-mdi-folder-outline size-3.5 shrink-0 text-muted" aria-hidden="true" />
            <span
              class="min-w-0 truncate text-code text-muted"
              data-testid="new-project-path"
              title={pathPreview()}
            >
              {pathPreview()}
            </span>
          </div>
        </Show>
      </fieldset>
      <Show when={error() !== ''}>
        <p role="alert" class="text-meta text-danger">
          {error()}
        </p>
      </Show>
      <Show when={busy()}>
        <p class="text-meta text-muted">The project is being created. This can take a moment.</p>
      </Show>
      <div class="flex items-center justify-end gap-2">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => {
            cancelled = true;
            props.onCancel();
          }}
        >
          Cancel
        </Button>
        <Button type="submit" variant="primary" size="sm" disabled={busy() || noRoots()}>
          <Show when={busy()}>
            <Spinner size="sm" />
          </Show>
          <span>{busy() ? 'Creating…' : 'Create project'}</span>
        </Button>
      </div>
    </form>
  );
}
