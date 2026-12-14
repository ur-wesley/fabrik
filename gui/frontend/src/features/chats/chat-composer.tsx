/* oxlint-disable eslint/max-lines -- Chat composer owns draft, overlays, and plus-menu in one cohesive module. */
import {
  Show,
  createEffect,
  createMemo,
  createSignal,
  createUniqueId,
  onCleanup,
  type JSX,
} from 'solid-js';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Kbd } from '../../components/ui/kbd';
import { IconButton } from '../../components/ui/icon-button';
import { Textarea } from '../../components/ui/textarea';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { createPointerDropBinder } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type {
  CanvasAccessMode,
  CanvasChatAgentId,
  CanvasChatMCPStatus,
  CanvasProjectFile,
  ProviderCapabilities,
} from '../../types/canvas';
import { AgentPickerPopover } from './agent-picker-popover';
import { TeammateStarterChips } from './teammate-starter-chips';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { ComposerActiveOptions } from './composer-active-options';
import { ComposerOptionsPopover } from './composer-options-popover';
import {
  DEFAULT_COMPRESSION_SETTINGS,
  buildActiveComposerOptions,
  type ActiveComposerOptionKind,
  type CompressionSettings,
} from './composer-options-model';
import { toggleAskDraft } from './chat-ask-mode';
import { useSettingsConfigStore } from '../settings/settings-config-store';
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
import { getComposerPrefsStore, type FollowUpBehavior } from '../../stores/composer-prefs';
import { formatCompactTokens } from '../../stores/provider-usage-store';
import { useComposerController } from './use-composer-controller';
import {
  isSlashCommandDraft,
  parseQueuedAttachmentsCount,
  resolveComposerDispatchMode,
} from './chat-queue-dispatch';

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
  /** Mode the thread resets to; the active-options strip treats it as "default". */
  readonly defaultAccessMode?: CanvasAccessMode;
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
  /** What Enter does while a turn runs; Mod inverts it for one message. */
  readonly followUpBehavior?: FollowUpBehavior;
  /** Whether the active session/provider can steer a running turn. */
  readonly canSteer?: boolean;
  readonly onSendWithMode?: (mode: 'queue' | 'steer') => void;
  readonly editingQueued?: CanvasChatQueueItem | null;
  readonly editingQueuedSaving?: boolean;
  readonly onSaveQueuedEdit?: (steerAfter: boolean) => void;
  readonly onCancelQueuedEdit?: () => void;
  readonly onSteerNextQueued?: () => boolean;
  readonly onEditLatestQueued?: () => boolean;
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
  /** Compacts the thread context (`/compact [focus]`). */
  readonly onCompact?: (instructions: string) => void | Promise<void>;
  /** Non-null when the prompt cache expired and the thread should compact before sending. */
  readonly staleCompactTokens?: number | null;
  readonly compacting?: boolean;
  readonly onCompactAndSend?: () => void;
  readonly onDismissCompactionPrompt?: () => void;
  readonly onSlashSubmit?: (decision: SlashSubmitDecision, text: string) => void;
  readonly onFlowCommand?: (cmd: FlowSlashCommand) => void;
  readonly placeholder?: string;
  readonly attachments: readonly ChatAttachment[];
  readonly onAddAttachments: (items: readonly ChatAttachment[]) => void;
  readonly onRemoveAttachment: (id: string) => void;
}

const WARN_CHARS = 4000;
const MAX_CHARS = 12000;
const COMPOSER_MAX = 224;

function autoGrow(element: HTMLTextAreaElement): void {
  element.style.height = 'auto';
  const next = Math.min(element.scrollHeight, COMPOSER_MAX);
  element.style.height = `${next}px`;
  element.style.overflowY = element.scrollHeight > COMPOSER_MAX ? 'auto' : 'hidden';
}

export function ChatComposer(props: ChatComposerProps): JSX.Element {
  const inputId = createUniqueId();
  const defaultAccessMode = (): CanvasAccessMode => props.defaultAccessMode ?? 'full';
  let textareaRef: HTMLTextAreaElement | undefined;
  let fileInputRef: HTMLInputElement | undefined;
  let surfaceRef: HTMLDivElement | undefined;
  const [dragActive, setDragActive] = createSignal(false);
  // Mirrors the textarea's scroll offset so the mention highlight layer stays aligned.
  const [scrollTop, setScrollTop] = createSignal(0);
  const [modHeld, setModHeld] = createSignal(false);
  const isEditingQueued = (): boolean => props.editingQueued != null;
  const handleModKey = (event: KeyboardEvent): void => {
    setModHeld(event.metaKey || event.ctrlKey);
  };
  const handleModBlur = (): void => {
    setModHeld(false);
  };
  // Track the platform modifier live while the primary button can flip between queue and steer.
  createEffect(() => {
    if (!(props.sending || props.editingQueued != null)) {
      setModHeld(false);
      return;
    }
    window.addEventListener('keydown', handleModKey);
    window.addEventListener('keyup', handleModKey);
    window.addEventListener('blur', handleModBlur);
    onCleanup(() => {
      window.removeEventListener('keydown', handleModKey);
      window.removeEventListener('keyup', handleModKey);
      window.removeEventListener('blur', handleModBlur);
    });
  });
  const resolvedFollowUp = () =>
    resolveComposerDispatchMode({
      running: props.sending,
      alternateModifier: modHeld(),
      followUpBehavior: props.followUpBehavior ?? 'queue',
      canSteer: props.canSteer === true,
      isSlashCommand: isSlashCommandDraft(props.draft),
      hasAttachments: props.attachments.length > 0,
    });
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
  const editingHasContent = (): boolean =>
    props.draft.trim() !== '' ||
    parseQueuedAttachmentsCount(props.editingQueued?.attachments_json ?? '') > 0;
  const submitAllowed = (): boolean =>
    sendAllowed() ||
    (queueable() && chatAllowed()) ||
    (isEditingQueued() && editingHasContent() && chatAllowed());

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
    onSendWithMode: (mode) => props.onSendWithMode?.(mode),
    followUpBehavior: () => props.followUpBehavior ?? 'queue',
    canSteer: () => props.canSteer === true,
    isEditingQueued,
    onSaveQueuedEdit: (steerAfter) => props.onSaveQueuedEdit?.(steerAfter),
    onCancelQueuedEdit: () => props.onCancelQueuedEdit?.(),
    onSteerNextQueued: () => props.onSteerNextQueued?.() === true,
    onEditLatestQueued: () => props.onEditLatestQueued?.() === true,
    onCancel: () => props.onCancel(),
    onChatCommand: (id, arg) => props.onChatCommand?.(id, arg),
    onSpinDiscuss: (topic) => props.onSpinDiscuss(topic),
    onCopyTranscript: () => props.onCopyTranscript(),
    onCommitRename: (t) => props.onCommitRename(t),
    onBuildFlow: (name) => props.onBuildFlow?.(name),
    onSlashSubmit: (decision, text) => props.onSlashSubmit?.(decision, text),
    onFlowCommand: (cmd) => props.onFlowCommand?.(cmd),
    onRewind: () => props.onRewind?.(),
    onCompact: (instructions) => props.onCompact?.(instructions),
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

  // One popover owns permissions, Answer only, worktree and compression; the strip beside
  // the toolbar only echoes the settings that differ from their defaults.
  const settingsStore = useSettingsConfigStore();
  const [optionsOpen, setOptionsOpen] = createSignal(false);
  const compressionCfg = (): CompressionSettings =>
    settingsStore.config().compression ?? DEFAULT_COMPRESSION_SETTINGS;
  const activeOptions = createMemo(() =>
    buildActiveComposerOptions({
      accessMode: props.accessMode,
      defaultAccessMode: defaultAccessMode(),
      draft: props.draft,
      showWorktreeToggle: props.showWorktreeToggle,
      worktreeNewThread: props.worktreeNewThread,
      compression: compressionCfg(),
    }),
  );

  const handleRemoveActiveOption = (kind: ActiveComposerOptionKind): void => {
    if (kind === 'permissions') {
      props.onAccessModeChange(defaultAccessMode());
    } else if (kind === 'ask') {
      props.onDraftChange(toggleAskDraft(props.draft));
    } else if (kind === 'worktree') {
      props.onWorktreeNewThreadChange?.(false);
    } else {
      const cur = compressionCfg();
      void settingsStore.persistCompression({ ...cur, in_enabled: false, out_enabled: false });
    }
    focusInput();
  };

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
          if (props.sending && !isEditingQueued()) {
            ctrl.submitDraft(resolvedFollowUp() === 'steer' ? 'steer' : 'queue');
            return;
          }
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
          class="composer-surface @container/composer relative flex flex-col gap-2.5 rounded-dialog px-3.5 pb-2.5 pt-3.5"
        >
          <Show when={dragActive()}>
            <div class="composer-drop-overlay gap-1.5 text-meta font-medium text-accent-text">
              <span class="i-mdi-tray-arrow-down size-4" aria-hidden="true" />
              Drop to attach
            </div>
          </Show>

          <Show when={isEditingQueued()}>
            <div class="flex min-w-0 flex-wrap items-center gap-2 rounded-card border border-accent-border bg-accent/6 px-2.5 py-1.5 text-meta text-fg">
              <span
                class="i-mdi-pencil-outline size-3.5 shrink-0 text-accent-text"
                aria-hidden="true"
              />
              <span class="min-w-0 flex-1 text-body-strong text-fg">Editing queued message</span>
              <span class="hidden items-center gap-1 text-meta text-muted sm:inline-flex">
                <Kbd combo="Enter" variant="inline" />
                <span>save</span>
                <Kbd combo="Escape" variant="inline" />
                <span>cancel</span>
              </span>
              <div class="flex shrink-0 items-center gap-1">
                <Button size="sm" variant="ghost" onClick={() => props.onCancelQueuedEdit?.()}>
                  Cancel
                </Button>
                <Button
                  size="sm"
                  variant="default"
                  disabled={
                    !editingHasContent() || !chatAllowed() || props.editingQueuedSaving === true
                  }
                  onClick={() => props.onSaveQueuedEdit?.(modHeld())}
                >
                  Save
                </Button>
              </div>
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

          <Show when={props.staleCompactTokens !== null && props.staleCompactTokens !== undefined}>
            <div
              data-testid="stale-compact-banner"
              class="flex flex-wrap items-center justify-between gap-2 border-b border-line-subtle bg-panel px-3 py-1.5 text-meta"
            >
              <span class="min-w-0 flex-1">
                Session cache expired (~{formatCompactTokens(props.staleCompactTokens ?? 0)}{' '}
                tokens). Compact before sending to avoid a cold re-read.
              </span>
              <div class="flex shrink-0 flex-wrap items-center gap-1">
                <Button
                  size="sm"
                  variant="primary"
                  disabled={props.compacting === true}
                  onClick={() => props.onCompactAndSend?.()}
                >
                  Compact &amp; send
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={props.compacting === true}
                  onClick={() => props.onSend()}
                >
                  Send as-is
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={props.compacting === true}
                  onClick={() => props.onDismissCompactionPrompt?.()}
                >
                  Don&apos;t ask again
                </Button>
              </div>
            </div>
          </Show>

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
                class="relative max-h-56 min-h-10 text-composer text-transparent caret-fg selection:bg-accent/25 selection:text-transparent"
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
          <ComposerActiveOptions
            items={activeOptions()}
            disabled={composerBusy()}
            onOpenOptions={() => setOptionsOpen(true)}
            onRemove={handleRemoveActiveOption}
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
              <ComposerOptionsPopover
                open={optionsOpen()}
                onOpenChange={setOptionsOpen}
                accessMode={props.accessMode}
                defaultAccessMode={defaultAccessMode()}
                onAccessModeChange={props.onAccessModeChange}
                capabilities={props.accessModeCapabilities}
                provider={props.provider}
                draft={props.draft}
                onDraftChange={props.onDraftChange}
                showWorktreeToggle={props.showWorktreeToggle}
                worktreeNewThread={props.worktreeNewThread}
                onWorktreeNewThreadChange={props.onWorktreeNewThreadChange}
                disabled={composerBusy()}
                onCloseFocusInput={focusInput}
              />
            </div>

            <div class="ml-auto flex max-w-full min-w-0 flex-wrap items-center justify-end gap-1">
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
                  when={isEditingQueued() || props.sending}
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
                  <Show
                    when={isEditingQueued()}
                    fallback={
                      <Show
                        when={resolvedFollowUp() === 'steer'}
                        fallback={
                          <IconButton
                            type="submit"
                            icon="i-mdi-playlist-plus"
                            label="Queue message"
                            aria-label="Queue message"
                            disabled={!submitAllowed()}
                            title={perms.deniedTitle(Capability.CapChat)}
                            class="size-8 shrink-0 rounded-pill border border-fg/10 bg-btn-primary text-btn-primary-fg shadow-xs hover:bg-btn-primary-hover active:scale-[0.98]"
                          />
                        }
                      >
                        <IconButton
                          type="submit"
                          icon="i-mdi-subdirectory-arrow-right"
                          label="Steer current turn"
                          aria-label="Steer current turn"
                          disabled={!submitAllowed()}
                          title={perms.deniedTitle(Capability.CapChat)}
                          class="size-8 shrink-0 rounded-pill border border-fg/10 bg-btn-primary text-btn-primary-fg shadow-xs hover:bg-btn-primary-hover active:scale-[0.98]"
                        />
                      </Show>
                    }
                  >
                    <IconButton
                      type="button"
                      icon="i-mdi-check"
                      label="Save queued edit (Enter)"
                      aria-label="Save queued edit"
                      disabled={
                        !editingHasContent() || !chatAllowed() || props.editingQueuedSaving === true
                      }
                      title={perms.deniedTitle(Capability.CapChat)}
                      onClick={() => props.onSaveQueuedEdit?.(modHeld())}
                      class="size-8 shrink-0 rounded-pill border border-fg/10 bg-btn-primary text-btn-primary-fg shadow-xs hover:bg-btn-primary-hover active:scale-[0.98]"
                    />
                  </Show>
                  <Show when={props.sending}>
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
                </Show>
              </div>
            </div>
          </div>
        </div>
      </form>
    </div>
  );
}
