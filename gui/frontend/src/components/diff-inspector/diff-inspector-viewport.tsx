import type { Virtualizer } from '@pierre/diffs';
import { For, onCleanup, Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { DiffLayoutMode, DiffLineGranularity, DiffScope } from '../../stores/diff-prefs';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { diffStatusTone, toneTintClass } from '../../lib/status-tone';
import type { DiffDocumentFile } from './diff-model';
import { PierreFileDiff, type LoadedFilePair } from './pierre-file-diff';
import { copyClipboard } from './use-diff-inspector';
import { Spinner } from '../ui/spinner';
import { Button } from '../ui/button';

export interface DiffInspectorViewportProps {
  readonly scope: DiffScope;
  readonly hasRepo: boolean;
  readonly mode: DiffLayoutMode;
  readonly wrap: boolean;
  readonly lineDiffType: DiffLineGranularity;
  readonly activeVirtualizer: Virtualizer | undefined;
  readonly windowedDocs: readonly DiffDocumentFile[];
  readonly topSpacerPx: number;
  readonly bottomSpacerPx: number;
  readonly collapsedPaths: ReadonlySet<string>;
  readonly loadedPairs: Readonly<Record<string, LoadedFilePair>>;
  readonly loadingContextPath: string | null;
  readonly isDiscardArmed: (path: string) => boolean;
  readonly onDisarmDiscard: () => void;
  readonly onToggleCollapse: (path: string) => void;
  readonly onLoadFilePair: (path: string) => Promise<LoadedFilePair | null>;
  readonly onOpenAtLine?: (path: string, line?: number) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
  readonly onStageToggle: (doc: DiffDocumentFile) => Promise<void>;
  readonly onDiscardFile: (doc: DiffDocumentFile) => void;
  /** Git write is required to stage, unstage or discard; the title explains a refusal. */
  readonly canGitWrite: boolean;
  readonly gitWriteDeniedTitle: string | undefined;
  readonly attachSectionMeasure: (el: HTMLElement, doc: DiffDocumentFile) => void;
  readonly setScrollHostRef: (el: HTMLDivElement) => void;
  readonly setContentHostRef: (el: HTMLDivElement) => void;
  readonly clearViewportRefs: () => void;
}

export function DiffInspectorViewport(props: DiffInspectorViewportProps): JSX.Element {
  onCleanup(() => {
    props.clearViewportRefs();
  });

  return (
    <div
      ref={(el) => {
        props.setScrollHostRef(el);
      }}
      class="h-full min-h-0 flex-1 overflow-auto bg-base"
    >
      <div
        ref={(el) => {
          props.setContentHostRef(el);
        }}
        class="flex min-w-0 flex-col"
      >
        <Show when={props.topSpacerPx > 0}>
          <div aria-hidden="true" class="shrink-0" style={{ height: `${props.topSpacerPx}px` }} />
        </Show>
        <For each={props.windowedDocs}>
          {(doc) => {
            const collapsed = (): boolean => props.collapsedPaths.has(doc.path);
            const pair = (): LoadedFilePair | null => props.loadedPairs[doc.path] ?? null;
            return (
              <section
                ref={(el) => {
                  props.attachSectionMeasure(el, doc);
                }}
                aria-label={doc.path}
                class="border-b border-line"
              >
                <header class="sticky top-0 z-[1] flex items-center gap-1.5 border-b border-line bg-card px-2.5 py-1.5">
                  <IconButton
                    size="sm"
                    label={collapsed() ? `Expand ${doc.path}` : `Collapse ${doc.path}`}
                    aria-label={collapsed() ? `Expand ${doc.path}` : `Collapse ${doc.path}`}
                    onClick={() => props.onToggleCollapse(doc.path)}
                    class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
                  >
                    <span
                      class={cn(
                        collapsed() ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
                        'size-4',
                      )}
                      aria-hidden="true"
                    />
                  </IconButton>

                  <span
                    class={cn(
                      'inline-flex size-4 shrink-0 items-center justify-center rounded-control text-code font-semibold',
                      toneTintClass(diffStatusTone(doc.status)),
                    )}
                  >
                    {doc.status}
                  </span>

                  <TruncateTooltip
                    title={doc.path}
                    triggerClass="min-w-0 flex-1 truncate text-code text-fg"
                  >
                    <Show when={doc.oldPath !== undefined && doc.oldPath !== doc.path}>
                      <span class="text-muted">{doc.oldPath} → </span>
                    </Show>
                    {doc.path}
                  </TruncateTooltip>

                  <span class="tnum shrink-0 text-code tabular-nums">
                    <span class="text-success">+{doc.additions}</span>{' '}
                    <span class="text-danger">-{doc.deletions}</span>
                  </span>

                  <Show when={props.hasRepo && !doc.binary && pair() === null}>
                    <FastTip
                      label="Load full file context to expand unmodified lines"
                      disabled={props.loadingContextPath === doc.path}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={props.loadingContextPath === doc.path}
                        onClick={() => void props.onLoadFilePair(doc.path)}
                        class="gap-1 border border-line px-1.5 text-meta hover:bg-panel hover:text-fg disabled:opacity-40"
                      >
                        <Show
                          when={props.loadingContextPath === doc.path}
                          fallback={
                            <span
                              class="size-3.5 i-mdi-unfold-more-horizontal"
                              aria-hidden="true"
                            />
                          }
                        >
                          <Spinner size="sm" />
                        </Show>
                        <span class="hidden md:inline">Context</span>
                      </Button>
                    </FastTip>
                  </Show>

                  <IconButton
                    size="sm"
                    label="Copy file path"
                    aria-label="Copy file path"
                    onClick={() => void copyClipboard(doc.path, 'Path')}
                    class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                  >
                    <span class="i-mdi-link-variant size-3.5" aria-hidden="true" />
                  </IconButton>

                  <IconButton
                    size="sm"
                    label="Copy file patch"
                    aria-label="Copy file patch"
                    onClick={() => void copyClipboard(doc.rawPatch, 'File patch')}
                    class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                  >
                    <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                  </IconButton>

                  <Show when={props.onOpenAtLine !== undefined}>
                    <IconButton
                      size="sm"
                      label="Open read-only view"
                      aria-label={`View ${doc.name}`}
                      onClick={() => props.onOpenAtLine?.(doc.path)}
                      class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-file-eye-outline size-3.5" aria-hidden="true" />
                    </IconButton>
                  </Show>

                  <Show when={props.hasRepo && props.onRevealInExplorer !== undefined}>
                    <IconButton
                      size="sm"
                      label="Reveal in Explorer"
                      aria-label={`Reveal ${doc.name} in Explorer`}
                      onClick={() => props.onRevealInExplorer?.(doc.path)}
                      class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-folder-open-outline size-3.5" aria-hidden="true" />
                    </IconButton>
                  </Show>

                  <Show when={props.hasRepo && props.onOpenInEditor !== undefined}>
                    <IconButton
                      size="sm"
                      label="Open in Code Editor"
                      aria-label={`Open ${doc.name} in Code Editor`}
                      onClick={() => props.onOpenInEditor?.(doc.path)}
                      class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                    </IconButton>
                  </Show>

                  <Show
                    when={props.hasRepo && (props.scope === 'working' || props.scope === 'staged')}
                  >
                    <IconButton
                      size="sm"
                      label={props.scope === 'staged' || doc.staged ? 'Unstage file' : 'Stage file'}
                      aria-label={
                        props.scope === 'staged' || doc.staged
                          ? `Unstage ${doc.name}`
                          : `Stage ${doc.name}`
                      }
                      disabled={!props.canGitWrite}
                      title={props.gitWriteDeniedTitle}
                      onClick={() => void props.onStageToggle(doc)}
                      class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span
                        class={cn(
                          props.scope === 'staged' || doc.staged ? 'i-mdi-minus' : 'i-mdi-plus',
                          'size-3.5',
                        )}
                        aria-hidden="true"
                      />
                    </IconButton>
                  </Show>

                  <Show when={props.hasRepo && props.scope === 'working' && doc.status !== 'D'}>
                    <IconButton
                      size="sm"
                      label={
                        props.isDiscardArmed(doc.path)
                          ? 'Click again to confirm discard'
                          : 'Discard working changes'
                      }
                      aria-label={`Discard ${doc.name}`}
                      disabled={!props.canGitWrite}
                      title={props.gitWriteDeniedTitle}
                      onBlur={() => {
                        if (props.isDiscardArmed(doc.path)) {
                          props.onDisarmDiscard();
                        }
                      }}
                      onClick={() => props.onDiscardFile(doc)}
                      class={cn(
                        'flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-control px-1.5 text-body transition-colors',
                        props.isDiscardArmed(doc.path)
                          ? 'bg-danger-bg font-semibold text-danger'
                          : 'text-muted hover:bg-danger-bg hover:text-danger',
                      )}
                    >
                      <span class="i-mdi-undo-variant size-3.5" aria-hidden="true" />
                      <Show when={props.isDiscardArmed(doc.path)}>
                        <span>Discard?</span>
                      </Show>
                    </IconButton>
                  </Show>
                </header>

                <Show when={!collapsed()}>
                  <Show
                    when={!doc.binary}
                    fallback={
                      <p class="px-4 py-4 text-code text-muted">Binary file changed ({doc.path})</p>
                    }
                  >
                    <PierreFileDiff
                      doc={doc}
                      mode={props.mode}
                      wrap={props.wrap}
                      lineDiffType={props.lineDiffType}
                      virtualizer={props.activeVirtualizer}
                      loadedPair={pair()}
                      onLoadFilePair={props.hasRepo ? props.onLoadFilePair : undefined}
                      onOpenAtLine={props.onOpenAtLine}
                    />
                  </Show>
                </Show>
              </section>
            );
          }}
        </For>
        <Show when={props.bottomSpacerPx > 0}>
          <div
            aria-hidden="true"
            class="shrink-0"
            style={{ height: `${props.bottomSpacerPx}px` }}
          />
        </Show>
      </div>
    </div>
  );
}
