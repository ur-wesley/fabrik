import { Show, createEffect, createSignal, onMount, type JSX } from 'solid-js';
import { Input } from '../../components/ui/input';
import { Button } from '../../components/ui/button';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { chatGateApi } from '../../lib/t3-chat/api';
import {
  activeChatSurfaceMode,
  chatSurfacePref,
  isT3ChatEligible,
  setChatSurfacePref,
} from '../../lib/t3-chat/settings';
import { refreshT3GateStatus, t3GateStatus, t3GateLoading } from '../../lib/t3-chat/store';
import { SettingRow } from './settings-ui';

type SaveState = 'idle' | 'saving' | 'saved' | 'failed';

const SAVE_LABELS: Readonly<Record<SaveState, string>> = {
  idle: 'Save',
  saving: 'Saving…',
  saved: 'Saved',
  failed: 'Save',
};

function storedWebDir(): string {
  return t3GateStatus()?.webDir ?? '';
}

/**
 * Chat surface + web build folder rows inside the existing T3 Engine settings card.
 * The surface is a UI preference; the folder is saved in settings.toml for the Go gate.
 */
export function T3ChatSettingsRows(): JSX.Element {
  const [draft, setDraft] = createSignal(storedWebDir());
  const [saveState, setSaveState] = createSignal<SaveState>('idle');

  onMount(() => {
    if (isT3ChatEligible() && t3GateStatus() === null && !t3GateLoading()) {
      void refreshT3GateStatus();
    }
  });

  createEffect(() => {
    // Show the folder Go uses once the status arrives.
    const stored = storedWebDir();
    if (saveState() !== 'saving') {
      setDraft(stored);
    }
  });

  const dirty = (): boolean => draft().trim() !== storedWebDir().trim();
  const saveDisabled = (): boolean => !dirty() || saveState() === 'saving';
  const saveWebDir = async (): Promise<void> => {
    if (saveDisabled()) {
      return;
    }
    const next = draft().trim();
    setSaveState('saving');
    const ok = await chatGateApi.setWebDir(next);
    if (ok) {
      await refreshT3GateStatus();
    }
    setSaveState(ok ? 'saved' : 'failed');
  };

  return (
    <>
      <SettingRow
        label="Chat"
        hint="Chat surface shown on Fabrik's Chats screen"
        searchKeywords="chat surface t3 chat classic fabrik chat setting"
      >
        <div class="flex flex-col items-end gap-1">
          <SegmentedControl
            size="sm"
            aria-label="Chat surface"
            data-testid="t3-chat-surface-select"
            value={activeChatSurfaceMode()}
            disabled={!isT3ChatEligible()}
            onChange={(value) => {
              if (!isT3ChatEligible()) {
                return;
              }
              if (value === 't3' || value === 'classic') {
                setChatSurfacePref(value);
              }
            }}
            options={[
              { value: 't3', label: 'T3 chat' },
              { value: 'classic', label: 'Classic Fabrik chat' },
            ]}
          />
          <Show when={!isT3ChatEligible()}>
            <span class="text-meta text-muted" data-testid="t3-chat-remote-note">
              Remote and embedded windows always use Classic Fabrik chat.
            </span>
          </Show>
          <Show
            when={
              isT3ChatEligible() &&
              chatSurfacePref() === null &&
              t3GateStatus()?.state === 'no-web-build'
            }
          >
            <span class="text-meta text-muted" data-testid="t3-chat-default-classic-note">
              Defaulted to Classic because no T3 web build was found.
            </span>
          </Show>
        </div>
      </SettingRow>

      <SettingRow
        label="T3 chat web build folder"
        hint="Folder containing the T3 fork web build (apps/web/dist)"
        searchKeywords="t3 chat web build folder apps web dist html"
      >
        <div class="flex flex-col items-end gap-1.5">
          <div class="flex items-center justify-end gap-2">
            <Input
              value={draft()}
              onInput={(event) => {
                setDraft(event.currentTarget.value);
                setSaveState('idle');
              }}
              placeholder="C:\\path\\to\\t3\\apps\\web\\dist"
              spellcheck={false}
              aria-label="T3 chat web build folder"
              data-testid="t3-chat-web-dir"
              class="h-8 w-72 font-mono text-code"
            />
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={saveDisabled()}
              onClick={() => void saveWebDir()}
              data-testid="t3-chat-web-dir-save"
            >
              {SAVE_LABELS[saveState()]}
            </Button>
          </div>
          <Show when={saveState() === 'failed'}>
            <span class="text-meta text-danger" role="alert">
              Could not save the folder.
            </span>
          </Show>
          <span class="text-meta text-muted">
            Used by the local chat gate; changes apply to the next chat load.
          </span>
        </div>
      </SettingRow>
    </>
  );
}
