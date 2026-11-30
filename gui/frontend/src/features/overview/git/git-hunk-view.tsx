import { For, Show, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { GitDiffHunk } from './git-hunks';

export interface GitHunkViewProps {
  readonly hunk: GitDiffHunk;
  /** Buttons rendered on the hunk header row (stage / unstage / discard). */
  readonly actions?: JSX.Element;
}

function lineClass(line: string): string {
  if (line.startsWith('+')) {
    return 'bg-success/10 text-success';
  }
  if (line.startsWith('-')) {
    return 'bg-danger/10 text-danger';
  }
  if (line.startsWith('\\')) {
    return 'text-muted italic';
  }
  return 'text-fg';
}

/** One diff hunk: header row with actions and the colored body lines. */
export function GitHunkView(props: GitHunkViewProps): JSX.Element {
  return (
    <div class="overflow-hidden rounded-control border border-line" data-testid="git-hunk">
      <div class="flex items-center gap-2 border-b border-line bg-fg/4 px-2 py-1">
        <code class="min-w-0 flex-1 truncate text-code text-muted">{props.hunk.header}</code>
        <Show when={props.actions}>
          <div class="flex shrink-0 items-center gap-1">{props.actions}</div>
        </Show>
      </div>
      <pre class="m-0 overflow-x-auto py-1 text-code leading-5">
        <For each={props.hunk.lines}>
          {(line) => (
            <div class={cn('whitespace-pre px-2', lineClass(line))}>
              {line.replace(/\r$/, '') === '' ? ' ' : line.replace(/\r$/, '')}
            </div>
          )}
        </For>
      </pre>
    </div>
  );
}
