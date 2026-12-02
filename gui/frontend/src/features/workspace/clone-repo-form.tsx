import { createSignal, For, type JSX, Show } from 'solid-js';
import { cloneRepo } from '../../lib/api/server-info';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';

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
  // Server roots; the clone parent must be one of them or inside one.
  readonly roots: readonly string[];
  readonly onCloned: (path: string) => void;
  readonly onCancel: () => void;
}

const FIELD_CLASS =
  'h-8 w-full rounded-control border border-pop-line bg-panel px-2 text-body text-fg outline-none focus-visible:ring-2 focus-visible:ring-accent';

export function CloneRepoForm(props: CloneRepoFormProps): JSX.Element {
  const [url, setUrl] = createSignal('');
  const [name, setName] = createSignal('');
  const [nameEdited, setNameEdited] = createSignal(false);
  // Empty until the user picks a folder: then the first root is the default, and it follows the
  // roots when they arrive after mount.
  const [chosenParent, setChosenParent] = createSignal('');
  const parent = (): string =>
    chosenParent() !== '' && props.roots.includes(chosenParent())
      ? chosenParent()
      : (props.roots[0] ?? '');
  const noRoots = (): boolean => props.roots.length === 0;
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal('');
  // Set by Cancel: a clone still running on the server must not be reported as chosen afterwards.
  let cancelled = false;

  const onUrlInput = (value: string): void => {
    setUrl(value);
    if (!nameEdited()) {
      setName(repoNameFromUrl(value));
    }
  };

  const submit = async (event: Event): Promise<void> => {
    event.preventDefault();
    if (busy()) {
      return;
    }
    const cleanUrl = url().trim();
    const cleanName = name().trim();
    if (noRoots()) {
      setError('The server has not reported its folders yet.');
      return;
    }
    if (cleanUrl === '' || cleanName === '' || parent() === '') {
      setError('Enter a git URL, a parent folder, and a folder name.');
      return;
    }
    setBusy(true);
    setError('');
    const res = await cloneRepo(cleanUrl, parent(), cleanName);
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
        <label class="flex flex-col gap-1 text-meta text-muted">
          <span>Git URL</span>
          <input
            aria-label="Git URL"
            class={FIELD_CLASS}
            placeholder="https://host/org/repo.git or git@host:org/repo.git"
            value={url()}
            onInput={(event) => onUrlInput(event.currentTarget.value)}
            autocomplete="off"
          />
        </label>
        <label class="flex flex-col gap-1 text-meta text-muted">
          <span>Parent folder on the server</span>
          <select
            aria-label="Parent folder"
            class={FIELD_CLASS}
            value={parent()}
            onChange={(event) => setChosenParent(event.currentTarget.value)}
          >
            <For each={props.roots}>{(root) => <option value={root}>{root}</option>}</For>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-meta text-muted">
          <span>Folder name</span>
          <input
            aria-label="Folder name"
            class={FIELD_CLASS}
            value={name()}
            onInput={(event) => {
              setNameEdited(true);
              setName(event.currentTarget.value);
            }}
            autocomplete="off"
          />
        </label>
      </fieldset>
      {error() !== '' ? (
        <p role="alert" class="text-meta text-danger">
          {error()}
        </p>
      ) : null}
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
          {busy() ? <Spinner size="sm" /> : null}
          <span>{busy() ? 'Cloning…' : 'Clone'}</span>
        </Button>
      </div>
    </form>
  );
}
