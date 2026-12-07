import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { RichMarkdown } from '../../components/markdown/rich-markdown';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Spinner } from '../../components/ui/spinner';
import { resolveFileIconClass } from '../../lib/file-icons';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { OverviewFileContextTarget } from './overview-file-context-target';
import { overviewDocsOutlineScope } from './overview-outline-model';
import type { OverviewController } from './use-overview-controller';

export interface OverviewMarkdownCardProps {
  readonly ctrl: OverviewController;
}

interface QuickDocItem {
  readonly label: string;
  readonly path: string;
}

export function OverviewMarkdownCard(props: OverviewMarkdownCardProps): JSX.Element {
  const [rawMode, setRawMode] = createSignal(false);
  const ov = () => props.ctrl.overview();
  const doc = () => props.ctrl.markdownDoc();
  const activePath = () => props.ctrl.activeMdPath();

  const quickDocs = createMemo((): readonly QuickDocItem[] => {
    const info = ov();
    if (info === null) {
      return [];
    }
    const seen = new Set<string>();
    const out: QuickDocItem[] = [];
    const push = (label: string, path: string): void => {
      const clean = path.trim();
      if (clean === '' || seen.has(clean)) {
        return;
      }
      seen.add(clean);
      out.push({ label, path: clean });
    };

    if (info.readme_path !== '') {
      push(info.readme_path, info.readme_path);
    }
    for (const kf of info.key_files) {
      if (/\.(?:md|mdx|markdown)$/iu.test(kf.name)) {
        push(kf.name, kf.path);
      }
    }
    for (const d of info.docs.slice(0, 3)) {
      push(d.name, d.path);
    }
    for (const s of info.specs.slice(0, 3)) {
      push(s.name, s.path);
    }
    const current = activePath();
    if (current !== '' && !seen.has(current)) {
      push(current.split('/').at(-1) ?? current, current);
    }
    return out;
  });

  return (
    <section
      aria-label="Markdown document reader"
      class="overflow-hidden rounded-card border border-line bg-card/60"
    >
      <div
        role="group"
        aria-label="Document header"
        class="flex min-h-10 shrink-0 flex-wrap items-center gap-x-2 gap-y-1 border-b border-line bg-panel/30 px-4 py-1"
      >
        <div class="flex min-w-0 flex-1 items-center gap-2 overflow-x-auto no-scrollbar">
          <span
            class={cn(resolveFileIconClass(activePath()), 'size-4 shrink-0')}
            aria-hidden="true"
          />
          <Show
            when={quickDocs().length > 0}
            fallback={
              <OverviewFileContextTarget
                path={activePath()}
                isDir={false}
                isActiveMarkdown={true}
                ctrl={props.ctrl}
                class="min-w-0"
              >
                <span
                  {...repoFileDragAttrs(props.ctrl.repo(), activePath(), false)}
                  class="inline-flex min-w-0 max-w-full cursor-grab active:cursor-grabbing"
                >
                  <TruncateTooltip
                    title={activePath()}
                    triggerClass="truncate text-code font-semibold text-fg"
                  >
                    {activePath()}
                  </TruncateTooltip>
                </span>
              </OverviewFileContextTarget>
            }
          >
            <div class="flex items-center gap-1">
              <For each={quickDocs()}>
                {(item) => {
                  const selected = (): boolean => activePath() === item.path;
                  return (
                    <OverviewFileContextTarget
                      path={item.path}
                      isDir={false}
                      isActiveMarkdown={selected()}
                      ctrl={props.ctrl}
                      class="inline-flex shrink-0"
                    >
                      <RowButton
                        {...repoFileDragAttrs(props.ctrl.repo(), item.path, false)}
                        onClick={() => props.ctrl.selectMarkdownFile(item.path)}
                        class={cn(
                          'inline-flex w-auto shrink-0 cursor-pointer gap-1.5 rounded-none border-b-2 px-2 py-1 text-code transition-colors hover:bg-transparent',
                          selected()
                            ? 'border-accent font-semibold text-fg'
                            : 'border-transparent text-muted hover:text-fg',
                        )}
                      >
                        <span
                          class={cn(resolveFileIconClass(item.path), 'size-3.5 shrink-0')}
                          aria-hidden="true"
                        />
                        <span>{item.label}</span>
                      </RowButton>
                    </OverviewFileContextTarget>
                  );
                }}
              </For>
            </div>
          </Show>
        </div>

        <div class="ml-auto flex shrink-0 items-center gap-2">
          <Show when={(props.ctrl.mdLoading() || props.ctrl.mdStale()) && doc() !== null}>
            <Spinner size="xs" label="Loading document" />
          </Show>
          <SegmentedControl
            size="sm"
            aria-label="Markdown render mode"
            value={rawMode() ? 'raw' : 'preview'}
            onChange={(next) => setRawMode(next === 'raw')}
            options={[
              { value: 'preview', label: 'Preview' },
              { value: 'raw', label: 'Raw' },
            ]}
          />
          <IconButton
            label="Open markdown file in File Viewer"
            icon="i-mdi-arrow-expand-all"
            onClick={() => props.ctrl.handleOpenFile(activePath())}
            class="size-7"
          />
        </div>
      </div>

      <Show
        when={!props.ctrl.mdLoading() || doc() !== null}
        fallback={
          <div class="flex items-center gap-2 p-6 text-meta text-muted">
            <Spinner size="md" />
            <span>Rendering {activePath()}…</span>
          </div>
        }
      >
        <div
          aria-busy={props.ctrl.mdStale() ? 'true' : undefined}
          class={cn(props.ctrl.mdStale() && 'opacity-65 transition-fast')}
        >
          <Show
            when={doc()?.exists === true && doc()?.binary === false}
            fallback={
              <EmptyState
                variant="compact"
                title={<>No markdown document found at {activePath()}</>}
              />
            }
          >
            <Show
              when={!rawMode()}
              fallback={
                <pre class="m-0 max-h-[68vh] overflow-auto p-5 text-code leading-relaxed text-fg">
                  {doc()?.content ?? ''}
                </pre>
              }
            >
              <div class="px-6 py-5">
                <RichMarkdown
                  source={doc()?.content ?? ''}
                  repoPath={props.ctrl.repo()}
                  allowWidgetActions={false}
                  outlineScopeId={overviewDocsOutlineScope(activePath())}
                />
              </div>
            </Show>
          </Show>
        </div>
      </Show>
    </section>
  );
}
