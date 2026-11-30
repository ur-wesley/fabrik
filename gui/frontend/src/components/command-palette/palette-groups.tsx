import { For, Show, splitProps, type JSX } from 'solid-js';
import { repoPathKey } from '../../lib/repo';
import { cn } from '../../lib/utils';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import type { CanvasProjectFile } from '../../types/canvas';
import type { Observation } from '../../types/memory';
import type { TerminalShellProfile } from '../../types/terminal';
import type { Screen } from '../../types/workspace';
import { CommandGroup } from '../ui/command/command-group';
import { CommandItem } from '../ui/command/command-item';
import type { ActionEntry } from './palette-actions';
import type {
  CommandPaletteIssue,
  CommandPaletteNode,
  CommandPaletteProject,
  CommandPaletteThread,
  PaletteMode,
} from './palette-types';
import { Kbd } from '../ui/kbd';
import { Spinner } from '../ui/spinner';
import { paletteProjectRecentKey } from './palette-filters';

export interface PaletteScreenEntry {
  readonly screen: Screen;
  readonly label: string;
  readonly icon: string;
  readonly shortcut: string;
}

export interface PaletteRootGroupsProps {
  readonly activeScreen?: Screen;
  readonly mode: PaletteMode;
  readonly search: string;
  readonly capture: string | null;
  readonly contextActions: readonly ActionEntry[];
  readonly generalActions: readonly ActionEntry[];
  readonly threads: readonly CommandPaletteThread[];
  readonly projects?: readonly CommandPaletteProject[];
  readonly activeRepo?: string | null;
  readonly files: readonly CanvasProjectFile[];
  readonly memory: readonly Observation[];
  readonly nodes: readonly CommandPaletteNode[];
  readonly issues: readonly CommandPaletteIssue[];
  readonly screens: readonly PaletteScreenEntry[];
  readonly shells: readonly TerminalShellProfile[];
  readonly providers: readonly string[];
  readonly activeProvider?: string;
  readonly hasOpenShell: boolean;
  readonly onQuickCapture?: (body: string) => void;
  readonly onSelectThread?: (boardId: string, sessionId: string) => void;
  readonly onSelectProject?: (path: string) => void;
  readonly onSelectFile?: (filePath: string) => void;
  readonly onRevealFileInExplorer?: (filePath: string) => void;
  readonly onOpenFileInEditor?: (filePath: string) => void;
  readonly onSelectMemory?: (obsId: string) => void;
  readonly onSelectNode?: (id: string) => void;
  readonly onSelectIssue?: (id: string) => void;
  readonly onNavigate?: (screen: Screen) => void;
  readonly onSpinDiscuss?: (query: string) => void;
  readonly onOpenShell?: (shell: TerminalShellProfile) => void;
  readonly onSwitchProvider?: (provider: string) => void;
  readonly onCommitPick: (recentKey: string) => void;
}

function contextGroupHeading(screen: Screen | undefined): string {
  if (screen === 'chats') {
    return 'Chat actions';
  }
  if (screen === 'graph') {
    return 'Canvas actions';
  }
  return 'In this view';
}

export function PaletteRootGroups(props: PaletteRootGroupsProps): JSX.Element {
  const [local] = splitProps(props, [
    'activeScreen',
    'mode',
    'search',
    'capture',
    'contextActions',
    'generalActions',
    'threads',
    'projects',
    'activeRepo',
    'files',
    'memory',
    'nodes',
    'issues',
    'screens',
    'shells',
    'providers',
    'activeProvider',
    'hasOpenShell',
    'onQuickCapture',
    'onSelectThread',
    'onSelectProject',
    'onSelectFile',
    'onRevealFileInExplorer',
    'onOpenFileInEditor',
    'onSelectMemory',
    'onSelectNode',
    'onSelectIssue',
    'onNavigate',
    'onSpinDiscuss',
    'onOpenShell',
    'onSwitchProvider',
    'onCommitPick',
  ]);

  return (
    <>
      <Show when={local.capture !== null}>
        <CommandGroup heading="Quick capture">
          <CommandItem
            value={`drop-${local.capture ?? ''}`}
            onSelect={() => {
              if (local.capture !== null) {
                local.onQuickCapture?.(local.capture);
              }
              local.onCommitPick('action:drop');
            }}
          >
            <span class="i-mdi-tray-arrow-down size-4 shrink-0 text-muted" aria-hidden="true" />
            <TruncateTooltip title={local.capture ?? ''} triggerClass="truncate">
              Drop: {local.capture ?? ''}
            </TruncateTooltip>
          </CommandItem>
        </CommandGroup>
      </Show>

      <Show when={local.contextActions.length > 0}>
        <CommandGroup heading={contextGroupHeading(local.activeScreen)}>
          <For each={local.contextActions}>
            {(act) => (
              <CommandItem value={`ctx-${act.id}`} onSelect={() => act.run()}>
                <span class={cn('size-4 shrink-0 text-muted', act.icon)} aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate">{act.label}</span>
                <Show when={act.shortcut !== undefined}>
                  <Kbd variant="inline" combo={act.shortcut} class="flex-none" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={(local.projects ?? []).length > 0}>
        <CommandGroup heading="Projects">
          <For each={local.projects ?? []}>
            {(project) => {
              const isActive = (): boolean =>
                repoPathKey(project.path) === repoPathKey(local.activeRepo ?? '');
              return (
                <CommandItem
                  value={`project-${project.path}`}
                  onSelect={() => {
                    if (!isActive()) {
                      local.onSelectProject?.(project.path);
                    }
                    local.onCommitPick(paletteProjectRecentKey(project.path));
                  }}
                >
                  <span
                    class={cn(
                      'size-4 shrink-0',
                      project.open ? 'i-mdi-folder text-accent' : 'i-mdi-folder-outline text-muted',
                    )}
                    aria-hidden="true"
                  />
                  <TruncateTooltip title={project.path} triggerClass="min-w-0 flex-none truncate">
                    {project.name}
                  </TruncateTooltip>
                  <span class="min-w-0 flex-1 truncate text-code text-muted">
                    {formatCurrentDisplayPath(
                      project.parent !== '' ? project.parent : project.path,
                    )}
                  </span>
                  <Show
                    when={isActive()}
                    fallback={
                      <Show when={project.open}>
                        <span class="flex-none text-meta">open</span>
                      </Show>
                    }
                  >
                    <span class="i-mdi-check size-4 flex-none text-success" aria-hidden="true" />
                  </Show>
                </CommandItem>
              );
            }}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.threads.length > 0}>
        <CommandGroup heading="Chat threads">
          <For each={local.threads}>
            {(thread) => (
              <CommandItem
                value={`thread-${thread.id}`}
                onSelect={() => {
                  local.onSelectThread?.(thread.boardId, thread.id);
                  local.onCommitPick(`thread:${thread.id}`);
                }}
              >
                <Show
                  when={thread.working}
                  fallback={
                    <span
                      class="size-4 shrink-0 i-mdi-forum-outline text-muted"
                      aria-hidden="true"
                    />
                  }
                >
                  <Spinner size="md" class="shrink-0 text-purple" />
                </Show>
                <TruncateTooltip title={thread.title} triggerClass="min-w-0 flex-1 truncate">
                  {thread.title}
                </TruncateTooltip>
                <span class="hidden max-w-36 truncate text-code text-muted sm:inline">
                  {thread.model}
                </span>
                <span class="flex-none rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                  {thread.provider}
                </span>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.files.length > 0}>
        <CommandGroup heading="Project files">
          <For each={local.files}>
            {(file) => (
              <CommandItem
                value={`file-${file.path}`}
                class="group"
                onSelect={() => {
                  local.onSelectFile?.(file.path);
                  local.onCommitPick(`file:${file.path}`);
                }}
              >
                <span
                  class="i-mdi-file-code-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <TruncateTooltip title={file.path} triggerClass="min-w-0 flex-1 truncate text-code">
                  {file.path}
                </TruncateTooltip>
                <Show when={file.dir !== ''}>
                  <span class="hidden max-w-40 truncate text-code text-muted sm:inline">
                    {file.dir}
                  </span>
                </Show>
                <Show when={local.onRevealFileInExplorer !== undefined}>
                  <FastTip label="Reveal in Explorer" triggerClass="inline-flex shrink-0">
                    <IconButton
                      variant="ghost"
                      size="sm"
                      icon="i-mdi-folder-open-outline"
                      label={`Reveal ${file.path} in Explorer`}
                      tooltip={false}
                      onClick={(e) => {
                        e.stopPropagation();
                        local.onRevealFileInExplorer?.(file.path);
                        local.onCommitPick(`file:${file.path}`);
                      }}
                      class="opacity-70 group-hover:opacity-100 group-data-[selected=true]:opacity-100"
                    />
                  </FastTip>
                </Show>
                <Show when={local.onOpenFileInEditor !== undefined}>
                  <FastTip label="Open in Code Editor" triggerClass="inline-flex shrink-0">
                    <IconButton
                      variant="ghost"
                      size="sm"
                      icon="i-mdi-open-in-new"
                      label={`Open ${file.path} in Code Editor`}
                      tooltip={false}
                      onClick={(e) => {
                        e.stopPropagation();
                        local.onOpenFileInEditor?.(file.path);
                        local.onCommitPick(`file:${file.path}`);
                      }}
                      class="opacity-70 group-hover:opacity-100 group-data-[selected=true]:opacity-100"
                    />
                  </FastTip>
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.memory.length > 0}>
        <CommandGroup heading="Fabrik memory">
          <For each={local.memory}>
            {(obs) => (
              <CommandItem
                value={`mem-${obs.id}`}
                onSelect={() => {
                  local.onSelectMemory?.(obs.id);
                  local.onCommitPick(`mem:${obs.id}`);
                }}
              >
                <span
                  class="i-mdi-database-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <TruncateTooltip title={obs.title} triggerClass="min-w-0 flex-1 truncate">
                  {obs.title}
                </TruncateTooltip>
                <span class="flex-none rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                  {obs.kind}
                </span>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.nodes.length > 0}>
        <CommandGroup heading="Graph nodes">
          <For each={local.nodes}>
            {(node) => (
              <CommandItem
                value={`node-${node.id}`}
                onSelect={() => {
                  local.onSelectNode?.(node.id);
                  local.onCommitPick(`node:${node.id}`);
                }}
              >
                <span class="i-mdi-graph-outline size-4 shrink-0 text-muted" aria-hidden="true" />
                <TruncateTooltip title={node.title} triggerClass="min-w-0 flex-1 truncate">
                  {node.title}
                </TruncateTooltip>
                <span class="flex-none rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                  {node.kind}
                </span>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.issues.length > 0}>
        <CommandGroup heading="Fabrik issues">
          <For each={local.issues}>
            {(issue) => (
              <CommandItem
                value={`issue-${issue.id}`}
                onSelect={() => {
                  local.onSelectIssue?.(issue.id);
                  local.onCommitPick(`issue:${issue.id}`);
                }}
              >
                <span
                  class="i-mdi-checkbox-marked-outline size-4 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <TruncateTooltip title={issue.title} triggerClass="min-w-0 flex-1 truncate">
                  {issue.title}
                </TruncateTooltip>
                <span class="flex-none text-code text-muted">{issue.id}</span>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.screens.length > 0}>
        <CommandGroup heading="Go to">
          <For each={local.screens}>
            {(entry) => (
              <CommandItem
                value={`go-${entry.screen}`}
                onSelect={() => {
                  local.onNavigate?.(entry.screen);
                  local.onCommitPick(`screen:${entry.screen}`);
                }}
              >
                <span class={cn('size-4 shrink-0 text-muted', entry.icon)} aria-hidden="true" />
                <TruncateTooltip title={entry.label} triggerClass="flex-1 truncate">
                  {entry.label}
                </TruncateTooltip>
                <Kbd variant="inline" combo={entry.shortcut} class="flex-none" />
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show
        when={local.generalActions.length > 0 || (local.search !== '' && local.capture === null)}
      >
        <CommandGroup heading="Actions">
          <Show when={local.search !== '' && local.capture === null && local.mode === 'all'}>
            <CommandItem
              value={`discuss-${local.search}`}
              onSelect={() => {
                local.onSpinDiscuss?.(local.search);
                local.onCommitPick('action:spin-discuss');
              }}
            >
              <span class="i-mdi-call-split size-4 shrink-0 text-muted" aria-hidden="true" />
              <TruncateTooltip title={local.search} triggerClass="truncate">
                Spin up Discuss: {local.search}
              </TruncateTooltip>
            </CommandItem>
          </Show>
          <For each={local.generalActions}>
            {(act) => (
              <CommandItem value={`act-${act.id}`} onSelect={() => act.run()}>
                <span class={cn('size-4 shrink-0 text-muted', act.icon)} aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate">{act.label}</span>
                <Show when={act.shortcut !== undefined}>
                  <Kbd variant="inline" combo={act.shortcut} class="flex-none" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.shells.length > 0 && local.hasOpenShell}>
        <CommandGroup heading="Terminal shells">
          <For each={local.shells}>
            {(shell) => (
              <CommandItem
                value={`shell-${shell.id}`}
                onSelect={() => {
                  local.onOpenShell?.(shell);
                  local.onCommitPick(`shell:${shell.id}`);
                }}
              >
                <span class={cn('size-4 shrink-0 text-muted', shell.icon)} aria-hidden="true" />
                <TruncateTooltip title={`Open ${shell.label}`} triggerClass="flex-1 truncate">
                  Open {shell.label}
                </TruncateTooltip>
                <Show when={shell.default}>
                  <span class="flex-none text-meta">default</span>
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>

      <Show when={local.providers.length > 0}>
        <CommandGroup heading="Provider">
          <For each={local.providers}>
            {(provider) => (
              <CommandItem
                value={`provider-${provider}`}
                onSelect={() => {
                  local.onSwitchProvider?.(provider);
                  local.onCommitPick(`provider:${provider}`);
                }}
              >
                <span class="i-mdi-swap-horizontal size-4 shrink-0 text-muted" aria-hidden="true" />
                <TruncateTooltip title={provider} triggerClass="flex-1 truncate">
                  {provider}
                </TruncateTooltip>
                <Show when={provider === local.activeProvider}>
                  <span class="i-mdi-check size-4 flex-none text-success" aria-hidden="true" />
                </Show>
              </CommandItem>
            )}
          </For>
        </CommandGroup>
      </Show>
    </>
  );
}
