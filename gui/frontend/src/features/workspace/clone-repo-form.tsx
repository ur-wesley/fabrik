import { createSignal, onCleanup, onMount, type JSX, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
import { api } from '../../lib/api';
import { cloneRepo } from '../../lib/api/server-info';

// Derives a folder name from a git URL: the last path segment without a .git suffix.
export function repoNameFromUrl(url: string): string {
  const trimmed = url.trim().replace(/[\\/]+$/u, '');
  if (trimmed === '') {
    return '';
  }
  const last = trimmed.split(/[/:]/u).pop() ?? '';
  return last.replace(/\.git$/u, '');
}

export interface CloneRepoFormProps {
  /** True on a remote machine: the parent is one of the server's shared roots. */
  readonly remote: boolean;
  /** Server roots; a remote clone must land in one of them. Unused locally. */
  readonly roots: readonly string[];
  /** Local mode only: the folder the picker is browsing, offered as the clone parent. */
  readonly defaultParentDir?: string;
  readonly onCloned: (path: string) => void;
  readonly onCancel: () => void;
}

/**
 * Clone a git URL into a new folder. Remotely the parent is picked from the server's shared
 * roots; locally it is typed or chosen with the OS folder dialog.
 */
export function CloneRepoForm(props: CloneRepoFormProps): JSX.Element {
  const [url, setUrl] = createSignal('');
  const [name, setName] = createSignal('');
  const [nameEdited, setNameEdited] = createSignal(false);
  // Empty until the user picks a folder: then the first root is the default, and it follows the
  // roots when they arrive after mount.
  const [chosenParent, setChosenParent] = createSignal('');
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal('');
  // Set by Cancel or unmount: a clone still running must not be reported as chosen afterwards.
  let cancelled = false;
  onCleanup(() => {
    cancelled = true;
  });

  const parent = (): string => {
    if (!props.remote) {
      return chosenParent() !== '' ? chosenParent() : (props.defaultParentDir ?? '');
    }
    const chosen = chosenParent();
    if (chosen !== '' && props.roots.includes(chosen)) {
      return chosen;
    }
    return props.roots[0] ?? '';
  };
  const noRoots = (): boolean => props.remote && props.roots.length === 0;

  const onUrlInput = (value: string): void => {
    setUrl(value);
    if (!nameEdited()) {
      setName(repoNameFromUrl(value));
    }
  };

  const browseParent = async (): Promise<void> => {
    const res = await api.selectDirectory(parent());
    if (res.isOk() && res.value !== '') {
      setChosenParent(res.value);
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (props.remote) {
      return;
    }
    if (
      (event.ctrlKey || event.metaKey) &&
      !event.altKey &&
      !event.shiftKey &&
      !busy() &&
      event.key.toLowerCase() === 'o'
    ) {
      event.preventDefault();
      void browseParent();
    }
  };

  onMount(() => {
    if (props.remote) {
      return;
    }
    window.addEventListener('keydown', handleKeyDown);
    onCleanup(() => {
      window.removeEventListener('keydown', handleKeyDown);
    });
  });

  const submit = async (event: Event): Promise<void> => {
    event.preventDefault();
    if (busy()) {
      return;
    }
    const cleanUrl = url().trim();
    const cleanName = name().trim();
    if (cleanUrl === '' || cleanName === '' || parent() === '') {
      setError(
        noRoots()
          ? 'The server has not reported its folders yet.'
          : 'Enter a git URL, a parent folder, and a folder name.',
      );
      return;
    }
    setBusy(true);
    setError('');
    const res = props.remote
      ? await cloneRepo(cleanUrl, parent(), cleanName)
      : await api.cloneRepo(cleanUrl, parent(), cleanName);
    setBusy(false);
    if (cancelled) {
      return;
    }
    if (res.isErr()) {
      setError(res.error.message);
      return;
    }
    props.onCloned(res.value);
  };

  return (
    <form class="flex flex-col gap-3 p-3" onSubmit={(event) => void submit(event)}>
      <Show when={noRoots()}>
        <p role="note" class="text-meta text-muted">
          Server folders are not available yet, so a clone cannot be placed. Clone unlocks once the
          server reports its folders.
        </p>
      </Show>
      <fieldset disabled={noRoots()} class="flex min-w-0 flex-col gap-3 border-0 p-0">
        <FormField label="Git URL">
          <Input
            aria-label="Git URL"
            placeholder="https://host/org/repo.git or git@host:org/repo.git"
            autocomplete="off"
            value={url()}
            onInput={(event) => onUrlInput(event.currentTarget.value)}
          />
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
              options={props.roots.map((root) => ({ value: root, label: root }))}
              onChange={(next) => setChosenParent(next)}
            />
          </FormField>
        </Show>
        <FormField label="Folder name">
          <Input
            aria-label="Folder name"
            autocomplete="off"
            value={name()}
            onInput={(event) => {
              setNameEdited(true);
              setName(event.currentTarget.value);
            }}
          />
        </FormField>
      </fieldset>
      <Show when={error() !== ''}>
        <p role="alert" class="text-meta text-danger">
          {error()}
        </p>
      </Show>
      <Show when={busy()}>
        <p class="text-meta text-muted">The clone keeps running on the server until it finishes.</p>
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
          <span>{busy() ? 'Cloning…' : 'Clone'}</span>
        </Button>
      </div>
    </form>
  );
}
