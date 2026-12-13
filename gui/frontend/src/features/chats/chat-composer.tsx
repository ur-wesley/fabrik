/* oxlint-disable eslint/max-lines -- Chat composer owns draft, overlays, and plus-menu in one cohesive module. */
import { Show, createEffect, createMemo, createSignal, createUniqueId, type JSX } from 'solid-js';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Textarea } from '../../components/ui/textarea';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { createPointerDropBinder } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type {
  CanvasAccessMode,
  CanvasChatAgentId,
  CanvasChatMCPStatus,
  CanvasProjectFile,
  ProviderCapabilities,
} from '../../types/canvas';
import { AccessModePopover } from './access-mode-popover';
import { AgentPickerPopover } from './agent-picker-popover';
import { TeammateStarterChips } from './teammate-starter-chips';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { CompressionPopover } from './compression-popover';
import { ComposerAskChip } from './composer-ask-chip';
import type { ChatAttachment } from './chat-attachments';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import type { FlowSlashCommand, SlashSubmitDecision } from './slash-commands';
import {
  AGENT_MENTIONS,
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  filterMentionOptions,
  type AgentMentionOption,
  type ComposerMentionOption,
} from './chats-types';
import { ComposerContextTray, ComposerPopupMenus, composerOptionId } from './composer-overlays';
import { ComposerDraftHighlight } from './composer-draft-highlight';
import { ComposerPlusMenu } from './composer-plus-menu';
import { ModelThinkingPicker } from './model-thinking-picker';
import { getComposerPrefsStore } from '../../stores/composer-prefs';
import { useComposerController } from './use-composer-controller';

export {
  AGENT_MENTIONS,
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  filterMentionOptions,
  type AgentMentionOption,
  type ComposerMentionOption,
};

export interface ChatComposerOption {
  readonly value: string;
  readonly label: string;
  /** Reasoning metadata; only model options carry it. */
  readonly reasoningMode?: string;
  readonly reasoningLevels?: readonly string[];
  readonly family?: string;
  readonly familyLabel?: string;
  readonly reasoning?: string;
}

export interface ChatComposerProps {
  readonly boardId?: string | null;
  readonly repoPath?: string | null;
  readonly sessionId?: string | null;
  readonly mcpServers?: readonly CanvasChatMCPStatus[];
  readonly onEnableMCPServer?: (serverName: string) => void;
  readonly projectFiles?: readonly CanvasProjectFile[];
  readonly draft: string;
  readonly onDraftChange: (value: string) => void;
  readonly agent: CanvasChatAgentId;
  readonly onAgentChange: (value: CanvasChatAgentId) => void;
  readonly accessMode: CanvasAccessMode;
  readonly onAccessModeChange: (value: CanvasAccessMode) => void;
  /** Native capability matrix for the active provider; gates the Ask access mode. */
  readonly accessModeCapabilities?: ProviderCapabilities | null;
  readonly provider: string;
  readonly onProviderChange: (value: string) => void;
  readonly providerOptions: readonly ChatComposerOption[];
  readonly providerLocked: boolean;
  readonly model: string;
  readonly onModelChange: (value: string) => void;
  readonly modelOptions: readonly ChatComposerOption[];
  readonly modelsLoading?: boolean;
  readonly thinkingLevel: string;
  readonly onThinkingChange: (value: string) => void;
  readonly thinkingOptions: readonly ChatComposerOption[];
  readonly sending: boolean;
  readonly canSend: boolean;
  readonly allProvidersDisabled: boolean;
  readonly noModels: boolean;
  readonly turnCount: number;
  readonly threadTokensEst: number;
  readonly discussDisabled: boolean;
  readonly showWorktreeToggle?: boolean;
  readonly worktreeNewThread?: boolean;
  readonly onWorktreeNewThreadChange?: (value: boolean) => void;
  readonly onSend: () => void;
  readonly onCancel: () => void;
  readonly onChatCommand?: (id: string, arg: string) => void;
  readonly onSpinDiscuss: (topic?: string) => void;
  readonly onCopyTranscript: () => void;
  readonly onCommitRename: (title: string) => void;
  readonly onBuildFlow?: (name: BuildFlowActionName) => void;
  /** Opens the rewind dialog on the latest turn (`/rewind`, double-Esc). */
  readonly onRewind?: () => void;
  readonly onSlashSubmit?: (decision: SlashSubmitDecision, text: string) => void;
  readonly onFlowCommand?: (cmd: FlowSlashCommand) => void;
  readonly placeholder?: string;
  readonly attachments: readonly ChatAttachment[];
  readonly onAddAttachments: (items: readonly ChatAttachment[]) => void;
  readonly onRemoveAttachment: (id: string) => void;
}

const WARN_CHARS = 4000;
const MAX_CHARS = 12000;
const COMPOSER_MAX = 192;

function autoGrow(element: HTMLTextAreaElement): void {
  element.style.height = 'auto';
  const next = Math.min(element.scrollHeight, COMPOSER_MAX);
  element.style.height = `${next}px`;
  element.style.overflowY = element.scrollHeight > COMPOSER_MAX ? 'auto' : 'hidden';
}

// The worktree toggle starts the thread on the project's checkout; only a remote machine has a
// repository checkout separate from the local folder.
function checkoutLabel(): string {
  return isLocalEnv() ? 'Local' : 'Checkout';
}

function checkoutTitle(): string {
  return isLocalEnv() ? 'Start on the local checkout' : 'Start on the repository checkout';
}

export function ChatComposer(props: ChatComposerProps): JSX.Element {
  const inputId = createUniqueId();
  let textareaRef: HTMLTextAreaElement | undefined;
  let fileInputRef: HTMLInputElement | undefined;
  let surfaceRef: HTMLDivElement | undefined;
  const [dragActive, setDragActive] = createSignal(false);
  // Mirrors the textarea's scroll offset so the mention highlight layer stays aligned.
  const [scrollTop, setScrollTop] = createSignal(0);
  // Only typing runs onInput, so a draft refilled from elsewhere (a rewind, a starter prompt, a
  // slash patch) reaches neither the field's height nor its scroll by itself.
  createEffect(() => {
    const draft = props.draft;
    const element = textareaRef;
    if (element === undefined) {
      return;
    }
    if (element.value !== draft) {
      element.value = draft;
      element.scrollTop = element.scrollHeight;
      setScrollTop(element.scrollTop);
    }
    autoGrow(element);
  });
  // On a remote machine without the chat capability the composer cannot send.
  const perms = useRemotePermissions();
  const composerPrefs = getComposerPrefsStore();
  const markdownEnabled = (): boolean => composerPrefs.prefs().markdown;
  const chatAllowed = (): boolean => perms.can(Capability.CapChat);
  const sendAllowed = (): boolean => props.canSend && chatAllowed();
  /** While a turn runs, a non-empty draft is queued instead of sent. */
  const queueable = (): boolean =>
    props.sending && (props.draft.trim() !== '' || props.attachments.length > 0);
  const submitAllowed = (): boolean => sendAllowed() || (queueable() && chatAllowed());

  const focusInput = (): void => {
    textareaRef?.focus();
  };

  const ctrl = useComposerController({
    boardId: () => props.boardId,
    repoPath: () => props.repoPath,
    sessionId: () => props.sessionId,
    mcpServers: () => props.mcpServers,
    onEnableMCPServer: (serverName) => props.onEnableMCPServer?.(serverName),
    projectFiles: () => props.projectFiles,
    draft: () => props.draft,
    onDraftChange: (v) => props.onDraftChange(v),
    agent: () => props.agent,
    onAgentChange: (v) => props.onAgentChange(v),
    sending: () => props.sending,
    canSend: () => submitAllowed(),
    onSend: () => props.onSend(),
    onCancel: () => props.onCancel(),
    onChatCommand: (id, arg) => props.onChatCommand?.(id, arg),
    onSpinDiscuss: (topic) => props.onSpinDiscuss(topic),
    onCopyTranscript: () => props.onCopyTranscript(),
    onCommitRename: (t) => props.onCommitRename(t),
    onBuildFlow: (name) => props.onBuildFlow?.(name),
    onSlashSubmit: (decision, text) => props.onSlashSubmit?.(decision, text),
    onFlowCommand: (cmd) => props.onFlowCommand?.(cmd),
    onRewind: () => props.onRewind?.(),
    onAddAttachments: (items) => props.onAddAttachments(items),
    attachments: () => props.attachments,
    focusInput,
    markdownEnabled,
    textarea: () => textareaRef,
  });

  // Slash and mention lists never mount together, so one listbox id serves both.
  const listboxId = createUniqueId();
  const overlayCount = (): number =>
    ctrl.filteredSlash().length > 0 ? ctrl.filteredSlash().length : ctrl.filteredMentions().length;
  const overlayOpen = (): boolean => overlayCount() > 0;
  const activeOptionId = (): string | undefined =>
    overlayOpen() ? composerOptionId(listboxId, ctrl.menuIndex() % overlayCount()) : undefined;

  const knownPaths = createMemo(() => {
    const set = new Set<string>();
    for (const file of props.projectFiles ?? []) {
      set.add(file.path);
    }
    for (const path of ctrl.knownFilePathSet()) {
      set.add(path);
    }
    return set;
  });

  const syncCaretFromElement = (element: HTMLTextAreaElement | null): void => {
    if (element === null) {
      return;
    }
    const pos = element.selectionStart;
    ctrl.setCaretIndex(typeof pos === 'number' ? pos : props.draft.length);
  };

  const handleInsertMention = (option: ComposerMentionOption): void => {
    const caret = textareaRef?.selectionStart ?? ctrl.caretIndex() ?? props.draft.length;
    const nextCaret = ctrl.insertMention(option, caret);
    const el = textareaRef;
    if (el !== undefined) {
      el.focus();
      try {
        el.setSelectionRange(nextCaret, nextCaret);
      } catch {
        /* non-text input */
      }
    }
  };

  const stats = createMemo(() => {
    const trimmed = props.draft.trim().length;
    return { chars: props.draft.length, tokens: trimmed === 0 ? 0 : Math.ceil(trimmed / 4) };
  });

  const composerBusy = (): boolean => props.allProvidersDisabled || props.sending;

  /** Teammate/squad pick from the agent picker; starters fill the empty composer. */
  const [teammateRef, setTeammateRef] = createSignal<string | null>(null);

  const fillStarter = (text: string): void => {
    const current = props.draft;
    props.onDraftChange(current === '' ? text : `${current}\n${text}`);
    focusInput();
  };

  /** Backspace in an empty composer moves focus onto the last attachment chip. */
  const handleEditorKeyDown = (event: KeyboardEvent): void => {
    if (
      event.key === 'Backspace' &&
      props.draft === '' &&
      props.attachments.length > 0 &&
      !overlayOpen()
    ) {
      const chips = surfaceRef?.querySelectorAll<HTMLElement>('[role="listitem"]');
      const last = chips?.[chips.length - 1];
      if (last !== undefined) {
        event.preventDefault();
        last.focus();
        return;
      }
    }
    ctrl.handleComposerKeyDown(event);
  };

  const bindComposerPointerDrop = createPointerDropBinder((detail) => {
    const repoClean = (props.repoPath ?? '').trim().replace(/[\\/]+$/u, '');
    const repoNorm = repoClean.replaceAll('\\', '/');
    const mentions = detail.sources.map((src) => {
      const srcNorm = src.replaceAll('\\', '/');
      if (repoNorm !== '' && srcNorm.toLowerCase().startsWith(`${repoNorm.toLowerCase()}/`)) {
        return `@${srcNorm.slice(repoNorm.length + 1)}`;
      }
      return `@${srcNorm}`;
    });
    if (mentions.length === 0) {
      return;
    }
    const sep = props.draft === '' || /\s$/u.test(props.draft) ? '' : ' ';
    props.onDraftChange(`${props.draft}${sep}${mentions.join(' ')} `);
  });

  return (
    <div class="pointer-events-none mx-auto w-full max-w-3xl px-4 pb-2.5 pt-1">
      <form
        class="pointer-events-auto relative"
        onSubmit={(event) => {
          event.preventDefault();
          ctrl.submitDraft();
        }}
      >
        <ComposerPopupMenus
          listboxId={listboxId}
          filteredSlash={ctrl.filteredSlash()}
          filteredMentions={ctrl.filteredMentions()}
          menuIndex={ctrl.menuIndex()}
          onHoverIndex={ctrl.setMenuIndex}
          onRunSlash={ctrl.acceptSlash}
          onInsertMention={handleInsertMention}
        />

        <div
          ref={(el) => {
            surfaceRef = el;
            bindComposerPointerDrop(el);
          }}
          data-drop-zone="chat-composer"
          onDragOver={(event) => {
            event.preventDefault();
            setDragActive(true);
          }}
          onDragLeave={(event) => {
            const rel = event.relatedTarget;
            if (!(rel instanceof Node) || !event.currentTarget.contains(rel)) {
              setDragActive(false);
            }
          }}
          onDrop={(event) => {
            event.preventDefault();
            setDragActive(false);
            const files = event.dataTransfer?.files;
            if (files !== undefined && files.length > 0) {
              void ctrl.attachFiles(files);
            }
          }}
          class="composer-surface @container/composer relative flex flex-col gap-2 rounded-dialog px-3 pb-2 pt-3"
        >
          <Show when={dragActive()}>
            <div class="composer-drop-overlay gap-1.5 text-meta font-medium text-accent-text">
              <span class="i-mdi-tray-arrow-down size-4" aria-hidden="true" />
              Drop to attach
            </div>
          </Show>

          <Input
            ref={(el) => {
              fileInputRef = el;
            }}
            type="file"
            multiple
            class="hidden"
            aria-label="Attach files"
            onChange={(event) => {
              const files = event.currentTarget.files;
              if (files !== null && files.length > 0) {
                void ctrl.attachFiles(files);
              }
              event.currentTarget.value = '';
            }}
          />

          <ComposerContextTray
            attachments={props.attachments}
            onRemoveAttachment={props.onRemoveAttachment}
          />

          <FormField label="Message" for={inputId} labelClass="sr-only" class="contents">
            <div class="relative">
              <ComposerDraftHighlight
                draft={props.draft}
                knownPaths={knownPaths()}
                scrollTop={scrollTop()}
                markdown={markdownEnabled()}
              />
              <Textarea
                ref={(element) => {
                  textareaRef = element;
                }}
                id={inputId}
                data-composer-input="true"
                variant="bare"
                spellcheck={false}
                role="combobox"
                aria-autocomplete="list"
                aria-expanded={overlayOpen()}
                aria-controls={overlayOpen() ? listboxId : undefined}
                aria-activedescendant={activeOptionId()}
                rows={1}
                value={props.draft}
                placeholder={props.placeholder ?? 'Ask Canvas…'}
                onPaste={(event) => ctrl.handlePaste(event)}
                class="relative max-h-48 min-h-7 text-transparent caret-fg selection:bg-accent/25 selection:text-transparent"
                onInput={(event) => {
                  props.onDraftChange(event.currentTarget.value);
                  autoGrow(event.currentTarget);
                  setScrollTop(event.currentTarget.scrollTop);
                  syncCaretFromElement(event.currentTarget);
                  ctrl.setMenuIndex(0);
                }}
                onClick={(event) => syncCaretFromElement(event.currentTarget)}
                onKeyUp={(event) => syncCaretFromElement(event.currentTarget)}
                onSelect={(event) => syncCaretFromElement(event.currentTarget)}
                onScroll={(event) => {
                  setScrollTop(event.currentTarget.scrollTop);
                }}
                onKeyDown={handleEditorKeyDown}
              />
            </div>
          </FormField>

          <TeammateStarterChips
            teammateRef={teammateRef()}
            draftEmpty={props.draft === ''}
            onFill={fillStarter}
          />
          <div
            data-testid="composer-toolbar"
            class="flex min-w-0 flex-wrap items-center justify-between gap-x-2 gap-y-1.5"
          >
            <div class="flex min-w-0 flex-wrap items-center gap-0.5">
              <ComposerPlusMenu
                disabled={composerBusy()}
                discussDisabled={props.discussDisabled}
                onAttach={() => fileInputRef?.click()}
                onCommands={() => {
                  ctrl.setForceMention(false);
                  ctrl.setForceSlash(true);
                  ctrl.setMenuIndex(0);
                  focusInput();
                }}
                onMention={() => {
                  ctrl.setForceSlash(false);
                  ctrl.setForceMention(true);
                  ctrl.setMenuIndex(0);
                  focusInput();
                }}
                onSpinDiscuss={() => props.onSpinDiscuss()}
                onCloseFocusInput={focusInput}
              />
              <AgentPickerPopover
                agent={props.agent}
                onAgentChange={props.onAgentChange}
                disabled={composerBusy()}
                onCloseFocusInput={focusInput}
                teammateRef={teammateRef()}
                onTeammateChange={setTeammateRef}
              />
              <AccessModePopover
                accessMode={props.accessMode}
                onAccessModeChange={props.onAccessModeChange}
                disabled={composerBusy()}
                capabilities={props.accessModeCapabilities}
                provider={props.provider}
                onCloseFocusInput={focusInput}
              />
              <ComposerAskChip
                draft={props.draft}
                onDraftChange={props.onDraftChange}
                onFocusInput={focusInput}
              />
              <CompressionPopover disabled={composerBusy()} onCloseFocusInput={focusInput} />
            </div>

            <div class="ml-auto flex max-w-full min-w-0 flex-wrap items-center justify-end gap-1">
              <Show when={props.showWorktreeToggle === true}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  data-testid="composer-worktree-toggle"
                  aria-pressed={props.worktreeNewThread === true}
                  disabled={!perms.can(Capability.CapEdit)}
                  title={
                    props.worktreeNewThread === true
                      ? 'Start in a new isolated worktree'
                      : checkoutTitle()
                  }
                  onClick={() =>
                    props.onWorktreeNewThreadChange?.(!(props.worktreeNewThread === true))
                  }
                  class={cn(
                    'rounded-pill border',
                    props.worktreeNewThread === true
                      ? 'border-success/40 bg-success-bg text-success'
                      : 'border-line bg-panel text-muted hover:text-fg',
                  )}
                >
                  <span
                    class={cn(
                      'size-3.5 shrink-0',
                      props.worktreeNewThread === true
                        ? 'i-mdi-source-branch-plus'
                        : 'i-mdi-source-branch',
                    )}
                    aria-hidden="true"
                  />
                  <span class="hidden @md/composer:inline">
                    {props.worktreeNewThread === true ? 'New Worktree' : checkoutLabel()}
                  </span>
                </Button>
              </Show>
              <Show when={stats().chars > WARN_CHARS}>
                <span
                  data-testid="composer-length-indicator"
                  class={cn(
                    'shrink-0 px-1 text-code tabular-nums',
                    stats().chars > MAX_CHARS ? 'text-danger' : 'text-warning',
                  )}
                >
                  ~{stats().tokens} tok
                </span>
              </Show>
              <div class="flex max-w-full min-w-0 items-center gap-1">
                <ModelThinkingPicker
                  provider={props.provider}
                  onProviderChange={props.onProviderChange}
                  providerOptions={props.providerOptions}
                  providerLocked={props.providerLocked}
                  model={props.model}
                  onModelChange={props.onModelChange}
                  modelOptions={props.modelOptions}
                  modelsLoading={props.modelsLoading}
                  thinkingLevel={props.thinkingLevel}
                  onThinkingChange={props.onThinkingChange}
                  thinkingOptions={props.thinkingOptions}
                  disabled={props.allProvidersDisabled}
                  streaming={props.sending}
                  noModels={props.noModels}
                />
                <Show
                  when={props.sending}
                  fallback={
                    <IconButton
                      type="submit"
                      icon="i-mdi-arrow-up"
                      label="Send (Enter)"
                      aria-label="Send message"
                      disabled={!sendAllowed()}
                      title={perms.deniedTitle(Capability.CapChat)}
                      class="size-8 shrink-0 rounded-pill border border-fg/10 bg-btn-primary text-btn-primary-fg shadow-xs hover:bg-btn-primary-hover active:scale-[0.98]"
                    />
                  }
                >
                  <IconButton
                    type="submit"
                    icon="i-mdi-send-clock-outline"
                    label="Queue message (Enter)"
                    aria-label="Queue message"
                    disabled={!submitAllowed()}
                    title={perms.deniedTitle(Capability.CapChat)}
                    class="size-8 shrink-0 rounded-pill border border-fg/10 bg-btn-primary text-btn-primary-fg shadow-xs hover:bg-btn-primary-hover active:scale-[0.98]"
                  />
                  <IconButton
                    label="Cancel streaming (Esc)"
                    aria-label="Cancel streaming"
                    disabled={!chatAllowed()}
                    title={perms.deniedTitle(Capability.CapChat)}
                    onClick={() => props.onCancel()}
                    class="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-pill border border-danger/30 bg-danger-bg text-danger transition-colors hover:bg-danger hover:text-on-accent"
                  >
                    <span class="i-mdi-stop size-4" aria-hidden="true" />
                  </IconButton>
                </Show>
              </div>
            </div>
          </div>
        </div>
      </form>
    </div>
  );
}
