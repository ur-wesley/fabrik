import { For, Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { GlassSurface } from '../../components/ui/glass-surface';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { AgentGlyph, agentGlyphForHandle } from '../../components/ui/agent-glyph';
import { useAppContext } from '../../context/app-context';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import {
  attachmentPreviewUrl,
  formatAttachmentBytes,
  type ChatAttachment,
} from './chat-attachments';
import type { ComposerMentionOption } from './chats-types';
import type { SlashCommand } from './use-composer-controller';

function mentionRowClass(active: boolean, kind: ComposerMentionOption['kind']): string {
  if (!active) {
    return 'text-muted';
  }
  return kind === 'agent' ? 'bg-purple-bg/60 text-fg' : 'bg-accent/15 text-fg';
}

export interface ComposerPopupMenusProps {
  readonly listboxId: string;
  readonly filteredSlash: readonly SlashCommand[];
  readonly filteredMentions: readonly ComposerMentionOption[];
  readonly menuIndex: number;
  readonly onHoverIndex: (idx: number) => void;
  readonly onRunSlash: (id: string) => void;
  readonly onInsertMention: (option: ComposerMentionOption) => void;
}

/**
 * DOM id of the option at `index` inside the composer popup listbox. The textarea's
 * aria-activedescendant points here, so the id must match what the option renders.
 */
export function composerOptionId(listboxId: string, index: number): string {
  return `${listboxId}-opt-${index}`;
}

/**
 * Slash-command and `@`-mention popup menus positioned above ChatComposer.
 * Only one list is mounted at a time, so both share `listboxId`.
 */
export function ComposerPopupMenus(props: ComposerPopupMenusProps): JSX.Element {
  const [state] = useAppContext();
  return (
    <>
      <Show when={props.filteredSlash.length > 0}>
        <GlassSurface
          id={props.listboxId}
          // guard-allow no-role-widgets: textarea-driven combobox popup; arrow/Enter handled in use-composer-controller via aria-activedescendant, Kobalte Listbox focus management would steal it
          role="listbox"
          aria-label="Slash commands"
          class="absolute bottom-full left-0 right-0 z-30 mb-1.5 overflow-hidden p-1 text-fg"
        >
          <For each={props.filteredSlash}>
            {(cmd, position) => (
              <RowButton
                id={composerOptionId(props.listboxId, position())}
                role="option"
                aria-selected={props.menuIndex % props.filteredSlash.length === position()}
                onClick={() => props.onRunSlash(cmd.id)}
                onMouseEnter={() => props.onHoverIndex(position())}
                class={cn(
                  'gap-2 rounded-card px-2.5 py-1.5 text-body outline-none',
                  props.menuIndex % props.filteredSlash.length === position()
                    ? 'bg-accent/15 text-fg'
                    : 'text-muted',
                )}
              >
                <span class="min-w-0 flex-1 truncate text-code font-medium text-fg">
                  {cmd.hint}
                </span>
                <span class="shrink-0 text-meta">{cmd.desc}</span>
              </RowButton>
            )}
          </For>
        </GlassSurface>
      </Show>

      <Show when={props.filteredMentions.length > 0}>
        <GlassSurface
          id={props.listboxId}
          // guard-allow no-role-widgets: textarea-driven combobox popup; arrow/Enter handled in use-composer-controller via aria-activedescendant, Kobalte Listbox focus management would steal it
          role="listbox"
          aria-label="Subagent and project file mentions"
          class="absolute bottom-full left-0 right-0 z-30 mb-1.5 max-h-64 overflow-y-auto p-1 text-fg"
        >
          <For each={props.filteredMentions}>
            {(item, position) => (
              <RowButton
                id={composerOptionId(props.listboxId, position())}
                role="option"
                aria-selected={props.menuIndex % props.filteredMentions.length === position()}
                {...(item.kind === 'file'
                  ? repoFileDragAttrs(state.currentRepo, item.file.path, false)
                  : {})}
                onClick={() => props.onInsertMention(item)}
                onMouseEnter={() => props.onHoverIndex(position())}
                class={cn(
                  'gap-2 rounded-card px-2.5 py-1.5 text-body outline-none',
                  mentionRowClass(
                    props.menuIndex % props.filteredMentions.length === position(),
                    item.kind,
                  ),
                )}
              >
                <Show
                  when={item.kind === 'agent'}
                  fallback={
                    <Show
                      when={item.kind === 'mcp'}
                      fallback={
                        <Show
                          when={item.kind === 'hint'}
                          fallback={
                            <>
                              <span
                                class="i-mdi-file-code-outline size-3.5 shrink-0 text-accent"
                                aria-hidden="true"
                              />
                              <span class="min-w-0 flex-1 truncate text-code font-medium text-fg">
                                {item.kind === 'file' ? item.handle : ''}
                              </span>
                              <span class="shrink-0 text-code text-muted">
                                {item.kind === 'file' && item.file.dir !== ''
                                  ? item.file.dir
                                  : 'project file'}
                              </span>
                            </>
                          }
                        >
                          <span class="i-mdi-at size-3.5 shrink-0 text-accent" aria-hidden="true" />
                          <span class="shrink-0 text-code font-medium text-accent-text">
                            {item.kind === 'hint' ? item.handle : ''}
                          </span>
                          <span class="min-w-0 flex-1 truncate text-meta text-fg">
                            {item.kind === 'hint' ? item.hint.desc : ''}
                          </span>
                        </Show>
                      }
                    >
                      <span
                        class="i-mdi-puzzle-outline size-3.5 shrink-0 text-accent"
                        aria-hidden="true"
                      />
                      <span class="shrink-0 text-code font-medium text-accent-text">
                        {item.kind === 'mcp' ? item.handle : ''}
                      </span>
                      <span class="min-w-0 flex-1 truncate text-meta text-fg">
                        {item.kind === 'mcp' ? `${item.server.source} MCP server` : ''}
                      </span>
                      <Show
                        when={
                          item.kind === 'mcp' &&
                          item.server.repoLocal === true &&
                          item.server.probeState === 'untrusted'
                        }
                        fallback={
                          <Show
                            when={item.kind === 'mcp' && item.server.available === false}
                            fallback={
                              <Show when={item.kind === 'mcp' && !item.server.enabled}>
                                <Badge variant="neutral">off</Badge>
                              </Show>
                            }
                          >
                            <Badge variant="danger">unavailable</Badge>
                          </Show>
                        }
                      >
                        <Badge variant="warning">repo-local</Badge>
                      </Show>
                      <span class="hidden shrink-0 text-code text-muted sm:inline">
                        {item.kind === 'mcp' ? item.server.transport : ''}
                      </span>
                    </Show>
                  }
                >
                  <Show
                    when={agentGlyphForHandle(item.kind === 'agent' ? item.agent.id : null)}
                    fallback={
                      <span
                        class="i-mdi-robot-outline size-3.5 shrink-0 text-purple"
                        aria-hidden="true"
                      />
                    }
                  >
                    {(name) => <AgentGlyph name={name()} class="size-3.5 shrink-0" />}
                  </Show>
                  <span class="shrink-0 text-code font-medium text-purple">
                    {item.kind === 'agent' ? item.agent.handle : ''}
                  </span>
                  <span class="min-w-0 flex-1 truncate text-meta text-fg">
                    {item.kind === 'agent' ? item.agent.role : ''}
                  </span>
                  <span class="hidden shrink-0 text-code text-muted sm:inline">
                    {item.kind === 'agent' ? item.agent.tools : ''}
                  </span>
                </Show>
              </RowButton>
            )}
          </For>
        </GlassSurface>
      </Show>
    </>
  );
}

export interface ComposerContextTrayProps {
  readonly attachments: readonly ChatAttachment[];
  readonly onRemoveAttachment: (id: string) => void;
}

/**
 * Attachment chips (files, images, pasted text) rendered above the composer textarea.
 * Mentions are highlighted inside the textarea itself, so they are not shown here.
 */
export function ComposerContextTray(props: ComposerContextTrayProps): JSX.Element {
  return (
    <Show when={props.attachments.length > 0}>
      <div
        role="list"
        aria-label="Attachments"
        class="-mx-1 flex items-center gap-1.5 overflow-x-auto px-1 pb-0.5"
      >
        <For each={props.attachments}>
          {(att) => (
            <ContextChip attachment={att} onRemove={() => props.onRemoveAttachment(att.id)} />
          )}
        </For>
      </div>
    </Show>
  );
}

interface ContextChipProps {
  readonly attachment: ChatAttachment;
  readonly onRemove: () => void;
}

function ContextChip(props: ContextChipProps): JSX.Element {
  const [state] = useAppContext();
  const preview = (): string | null => attachmentPreviewUrl(props.attachment);
  const attPath = (): string => (props.attachment.path ?? '').trim();
  const canDrag = (): boolean => attPath() !== '';
  const tooltip = (): string =>
    `${props.attachment.name} · ${formatAttachmentBytes(props.attachment.size)}`;

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'Backspace' || event.key === 'Delete') {
      event.preventDefault();
      props.onRemove();
    }
  };

  return (
    <div
      role="listitem"
      tabIndex={0}
      {...repoFileDragAttrs(state.currentRepo, attPath(), false)}
      onKeyDown={handleKeyDown}
      class={cn(
        'group/chip relative inline-flex h-7 max-w-48 shrink-0 items-center gap-1.5 rounded-control border border-line bg-panel/60 pl-1 pr-1.5 text-meta text-fg transition-colors hover:bg-panel',
        canDrag() && 'cursor-grab active:cursor-grabbing',
      )}
    >
      <span class="flex size-5 shrink-0 items-center justify-center">
        <Show
          when={preview() !== null}
          fallback={
            <span
              class={cn(
                props.attachment.kind === 'pasted'
                  ? 'i-mdi-text-box-outline'
                  : 'i-mdi-file-document-outline',
                'size-3.5 shrink-0 text-muted',
              )}
              aria-hidden="true"
            />
          }
        >
          <img
            src={preview() ?? ''}
            alt={props.attachment.name}
            class="size-5 rounded-control object-cover"
          />
        </Show>
      </span>
      <TruncateTip title={tooltip()} triggerClass="block min-w-0 truncate font-mono">
        {props.attachment.name}
      </TruncateTip>
      <IconButton
        size="sm"
        icon="i-mdi-close"
        label={`Remove ${props.attachment.name}`}
        onClick={() => props.onRemove()}
        class="size-4 opacity-0 group-hover/chip:opacity-100 group-focus-within/chip:opacity-100 focus-visible:opacity-100 hover:bg-danger-bg hover:text-danger"
      />
    </div>
  );
}
