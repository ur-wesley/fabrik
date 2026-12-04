import { For, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { improveCategoryTone, improveStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { formatSnippetLines, improveCategoryLabel, rangeLabel } from './improve-helpers';

export interface ImproveDetailPaneProps {
  readonly selected: CanvasImproveItem | null;
  readonly actingId: string | null;
  readonly onImport: (item: CanvasImproveItem, createIssue: boolean) => void;
  readonly onDismiss: (item: CanvasImproveItem) => void;
  readonly onDelete: (item: CanvasImproveItem) => void;
  readonly onUndoDismiss: (item: CanvasImproveItem) => void;
  readonly onOpenInGraph: (thoughtId: string) => void;
  readonly onOpenWorkbenchFiles: () => void;
  readonly onOpenFile?: (fileRef: string) => void;
}

function fileTargetForItem(item: CanvasImproveItem): string {
  const file = item.file_path.trim();
  if (file === '') return '';
  return item.line_start > 0 ? `${file}:${item.line_start}` : file;
}

function copyLocation(item: CanvasImproveItem): void {
  const loc = rangeLabel(item);
  if (loc === '—') return;
  const clipboard = typeof navigator !== 'undefined' ? navigator.clipboard : undefined;
  if (clipboard === undefined) {
    toast.error('Clipboard unavailable');
    return;
  }
  void clipboard.writeText(loc).then(
    () => toast.success(`Copied ${loc}`),
    () => toast.error('Copy failed'),
  );
}

export function ImproveDetailPane(props: ImproveDetailPaneProps): JSX.Element {
  return (
    <section
      aria-label="Improve detail"
      class="surface-workspace flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
    >
      <Show
        when={props.selected}
        fallback={
          <EmptyState
            icon="i-mdi-text-box-search-outline"
            title="No suggestion selected"
            hint="Select a suggestion from the list to inspect its code location and rationale."
            class="flex-1"
          />
        }
      >
        {(item) => {
          const snippetLines = (): ReturnType<typeof formatSnippetLines> =>
            formatSnippetLines(item().code_snippet, item().line_start);
          const rootThoughtId = (): string => item().root_thought_id ?? '';
          const issueId = (): string => item().issue_id ?? '';

          return (
            <div class="flex min-h-0 flex-1 flex-col">
              <div class="flex shrink-0 flex-col gap-2 border-b border-line-subtle px-4 py-3 text-left">
                <div class="flex flex-wrap items-center gap-1.5">
                  <Badge
                    variant={toneBadgeVariant(improveCategoryTone(item().category))}
                    dot
                    class="shrink-0"
                  >
                    {improveCategoryLabel(item().category)}
                  </Badge>
                  <Badge
                    variant={toneBadgeVariant(improveStatusTone(item().status))}
                    class="shrink-0 capitalize"
                  >
                    {item().status}
                  </Badge>
                </div>
                <h3 class="text-title text-fg break-words">{item().title}</h3>
                <div class="flex min-w-0 items-center gap-1.5">
                  <span
                    class="i-mdi-file-code-outline size-3.5 shrink-0 text-muted"
                    aria-hidden="true"
                  />
                  <Show
                    when={item().file_path.trim() !== ''}
                    fallback={
                      <span class="tnum min-w-0 flex-1 truncate text-code text-muted">
                        {rangeLabel(item())}
                      </span>
                    }
                  >
                    <RowButton
                      onClick={() => {
                        const target = fileTargetForItem(item());
                        if (target !== '' && props.onOpenFile !== undefined) {
                          props.onOpenFile(target);
                        } else {
                          props.onOpenWorkbenchFiles();
                        }
                      }}
                      title={`Open ${rangeLabel(item())}`}
                      class="tnum min-w-0 flex-1 truncate text-left text-code text-accent-text hover:underline"
                    >
                      {rangeLabel(item())}
                    </RowButton>
                  </Show>
                  <Show when={item().file_path.trim() !== ''}>
                    <IconButton
                      icon="i-mdi-content-copy"
                      label="Copy file location"
                      size="sm"
                      onClick={() => copyLocation(item())}
                    />
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={props.onOpenWorkbenchFiles}
                      class="h-control-sm shrink-0 px-2"
                    >
                      <span class="i-mdi-file-tree-outline size-3.5" aria-hidden="true" />
                      <span>Files</span>
                    </Button>
                  </Show>
                </div>
              </div>

              <Show when={item().status === 'imported'}>
                <div class="flex shrink-0 items-center justify-between gap-2 border-b border-line-subtle bg-success-bg/50 px-4 py-2">
                  <div class="flex min-w-0 items-center gap-2 text-meta text-fg">
                    <span
                      class="i-mdi-check-circle-outline size-4 shrink-0 text-success"
                      aria-hidden="true"
                    />
                    <span class="font-medium">Adopted in Graph</span>
                    <Show when={issueId() !== ''}>
                      <Badge variant="neutral" class="text-code">
                        {issueId()}
                      </Badge>
                    </Show>
                  </div>
                  <Show when={rootThoughtId() !== ''}>
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => props.onOpenInGraph(rootThoughtId())}
                      class="h-control-sm shrink-0"
                    >
                      <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
                      <span>Open in Graph</span>
                    </Button>
                  </Show>
                </div>
              </Show>

              <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3 text-left">
                <SectionLabel class="mb-1.5">Code location</SectionLabel>
                <Show
                  when={snippetLines().length > 0}
                  fallback={<EmptyState variant="compact" title="No code snippet available" />}
                >
                  <div class="overflow-x-auto rounded-card border border-line-subtle bg-raised py-2">
                    <table class="w-full border-collapse text-code leading-relaxed">
                      <tbody>
                        <For each={snippetLines()}>
                          {(entry) => (
                            <tr>
                              <td class="tnum w-10 select-none pr-3 pl-3 text-right align-top text-muted">
                                {entry.lineNumber}
                              </td>
                              <td class="pr-3 whitespace-pre text-fg">{entry.text || ' '}</td>
                            </tr>
                          )}
                        </For>
                      </tbody>
                    </table>
                  </div>
                </Show>

                <SectionLabel class="mt-4 mb-1.5">Rationale</SectionLabel>
                <p class="text-body leading-relaxed whitespace-pre-wrap text-fg">
                  {item().rationale}
                </p>
              </div>

              <ActionBar
                variant="footer"
                density="md"
                compactBelow={440}
                aria-label="Improve suggestion actions"
                class="border-line-subtle bg-transparent"
              >
                <Show when={item().status === 'open'}>
                  <ActionBarGroup variant="attached" label="Adopt suggestion">
                    <ActionBarButton
                      label="Adopt as root node"
                      tooltip="Adopt as root node in Graph"
                      icon="i-mdi-source-commit-start"
                      variant="primary"
                      collapseLabel="never"
                      disabled={props.actingId === item().id}
                      onClick={() => props.onImport(item(), false)}
                    />
                    <ActionBarButton
                      label="Issue + root node"
                      tooltip="Create Fabrik issue + root node in Graph"
                      icon="i-mdi-checkbox-marked-outline"
                      variant="secondary"
                      collapseLabel="never"
                      disabled={props.actingId === item().id}
                      onClick={() => props.onImport(item(), true)}
                    />
                  </ActionBarGroup>
                </Show>

                <Show when={item().status === 'imported'}>
                  <ActionBarGroup variant="attached" label="Adopted suggestion">
                    <ActionBarButton
                      label="Open in Graph"
                      tooltip="Focus root node in Graph"
                      icon="i-mdi-graph-outline"
                      variant="primary"
                      collapseLabel="never"
                      disabled={rootThoughtId() === ''}
                      onClick={() => props.onOpenInGraph(rootThoughtId())}
                    />
                    <Show when={issueId() === ''}>
                      <ActionBarButton
                        label="Create Fabrik issue"
                        tooltip="Attach a Fabrik issue to this root node"
                        icon="i-mdi-checkbox-marked-outline"
                        variant="secondary"
                        collapseLabel="never"
                        disabled={props.actingId === item().id}
                        onClick={() => props.onImport(item(), true)}
                      />
                    </Show>
                  </ActionBarGroup>
                </Show>

                <Show when={item().status === 'dismissed'}>
                  <ActionBarGroup variant="attached" label="Restore suggestion">
                    <ActionBarButton
                      label="Restore to Open"
                      tooltip="Move suggestion back to Open"
                      icon="i-mdi-undo"
                      variant="primary"
                      collapseLabel="never"
                      disabled={props.actingId === item().id}
                      onClick={() => props.onUndoDismiss(item())}
                    />
                  </ActionBarGroup>
                </Show>

                <ActionBarSpacer />

                <ActionBarGroup variant="attached" label="Manage suggestion">
                  <Show when={item().status === 'open'}>
                    <ActionBarButton
                      label="Dismiss"
                      tooltip="Dismiss improve item"
                      icon="i-mdi-close"
                      variant="ghost"
                      collapseLabel="auto"
                      disabled={props.actingId === item().id}
                      onClick={() => props.onDismiss(item())}
                      class="text-muted hover:text-danger"
                    />
                  </Show>
                  <ActionBarButton
                    label={`Delete improve item ${item().id}`}
                    tooltip={`Delete improve item ${item().id}`}
                    icon="i-mdi-trash-can-outline"
                    variant="ghost"
                    collapseLabel="always"
                    disabled={props.actingId === item().id}
                    onClick={() => props.onDelete(item())}
                    aria-label={`Delete improve item ${item().id}`}
                    class="text-muted hover:text-danger"
                  />
                </ActionBarGroup>
              </ActionBar>
            </div>
          );
        }}
      </Show>
    </section>
  );
}
