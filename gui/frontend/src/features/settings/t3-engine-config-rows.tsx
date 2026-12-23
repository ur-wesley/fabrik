import { Show, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Spinner } from '../../components/ui/spinner';
import { SettingRow } from './settings-ui';

export interface T3EngineConfigRowsProps {
  readonly baseDirDraft: string;
  readonly binaryPathDraft: string;
  readonly canEditConfig: boolean;
  readonly canResetConfig: boolean;
  readonly canSaveConfig: boolean;
  readonly hasNonEmptyConfig: boolean;
  readonly saving: boolean;
  readonly actionBlockReason: string;
  readonly saveConfigDisabledTitle: string;
  readonly showSaveRow: boolean;
  readonly onBaseDirInput: (value: string) => void;
  readonly onBinaryPathInput: (value: string) => void;
  readonly onReset: () => void;
  readonly onSave: () => void;
}

/**
 * Runtime override inputs (`base_dir`, `binary_path`) and save/reset action row
 * extracted from `T3EngineCard`.
 */
export function T3EngineConfigRows(props: T3EngineConfigRowsProps): JSX.Element {
  const [local] = splitProps(props, [
    'baseDirDraft',
    'binaryPathDraft',
    'canEditConfig',
    'canResetConfig',
    'canSaveConfig',
    'hasNonEmptyConfig',
    'saving',
    'actionBlockReason',
    'saveConfigDisabledTitle',
    'showSaveRow',
    'onBaseDirInput',
    'onBinaryPathInput',
    'onReset',
    'onSave',
  ]);

  return (
    <>
      <SettingRow
        label="T3 Home (base_dir)"
        hint="Optional T3CODE_HOME override in settings.toml (blank shares ~/.t3)"
        searchKeywords="t3 home base_dir directory override settings"
      >
        <Input
          value={local.baseDirDraft}
          onInput={(event) => {
            local.onBaseDirInput(event.currentTarget.value);
          }}
          placeholder="~/.t3 (default)"
          disabled={!local.canEditConfig}
          spellcheck={false}
          aria-label="T3 Home (base_dir)"
          data-testid="t3-engine-config-base-dir"
          class="h-8 w-64 font-mono text-code"
        />
      </SettingRow>

      <SettingRow
        label="Custom t3 binary (binary_path)"
        hint="Optional explicit t3 binary path in settings.toml"
        searchKeywords="t3 binary binary_path override custom executable"
      >
        <Input
          value={local.binaryPathDraft}
          onInput={(event) => {
            local.onBinaryPathInput(event.currentTarget.value);
          }}
          placeholder="Auto-detect"
          disabled={!local.canEditConfig}
          spellcheck={false}
          aria-label="Custom t3 binary (binary_path)"
          data-testid="t3-engine-config-binary-path"
          class="h-8 w-64 font-mono text-code"
        />
      </SettingRow>

      <Show when={local.showSaveRow}>
        <SettingRow
          label="Engine config"
          hint="Save custom T3 Home or binary path and reconfigure the engine"
          searchKeywords="t3 engine config save reset base_dir binary_path"
        >
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Show when={local.hasNonEmptyConfig}>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={!local.canResetConfig}
                title={local.canResetConfig ? undefined : local.actionBlockReason}
                onClick={() => local.onReset()}
                data-testid="t3-engine-config-reset"
              >
                Reset
              </Button>
            </Show>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={!local.canSaveConfig}
              title={local.canSaveConfig ? undefined : local.saveConfigDisabledTitle}
              onClick={() => local.onSave()}
              data-testid="t3-engine-config-save"
            >
              <Show when={local.saving}>
                <Spinner size="sm" />
              </Show>
              {local.saving ? 'Saving…' : 'Save'}
            </Button>
          </div>
        </SettingRow>
      </Show>
    </>
  );
}
