import { Show, createEffect, createMemo, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { createACPModelSelection } from '../../lib/use-acp-model-selection';
import { isCanvasACPProvider, normalizeCanvasACPProvider } from '../../types/canvas';
import { ModelPickerPopover } from '../chats/model-picker-popover';

export interface FlowModelSelectorProps {
  readonly provider?: string;
  readonly model?: string;
  readonly disabled?: boolean;
  readonly onChange: (provider: string, model: string) => void;
}

export function FlowModelSelector(props: FlowModelSelectorProps): JSX.Element {
  const [local] = splitProps(props, ['provider', 'model', 'disabled', 'onChange']);
  const acp = createACPModelSelection({ storageKey: '' });

  const trimmedProvider = (): string => (local.provider ?? '').trim();
  const trimmedModel = (): string => (local.model ?? '').trim();
  const hasOverride = (): boolean => trimmedProvider() !== '' || trimmedModel() !== '';

  createEffect(() => {
    const raw = trimmedProvider();
    if (isCanvasACPProvider(raw) && raw !== acp.provider()) {
      acp.setProvider(raw);
    }
  });

  const activeProvider = createMemo(() => {
    const raw = trimmedProvider();
    return isCanvasACPProvider(raw) ? normalizeCanvasACPProvider(raw) : acp.provider();
  });

  const activeModelOptions = createMemo(() => acp.modelsForProvider(activeProvider()));
  const activeModel = createMemo(() => trimmedModel() || acp.model());

  return (
    <div class="flex flex-col gap-1.5">
      <div class="flex items-center justify-between gap-2">
        <span class="text-meta font-medium text-muted">
          {hasOverride() ? 'Custom provider & model' : 'Workspace default model'}
        </span>
        <Show when={hasOverride()}>
          <Button
            size="sm"
            variant="ghost"
            disabled={local.disabled}
            onClick={() => local.onChange('', '')}
            class="h-control-sm px-1.5 text-meta text-muted hover:text-fg"
          >
            Use default
          </Button>
        </Show>
      </div>

      <ModelPickerPopover
        provider={activeProvider()}
        onProviderChange={(next) => {
          acp.setProvider(next);
          local.onChange(next, acp.model());
        }}
        providerOptions={acp.providerOptions()}
        providerLocked={acp.providerOptions().length <= 1}
        model={activeModel()}
        onModelChange={(next) => {
          acp.setModel(next);
          local.onChange(activeProvider(), next);
        }}
        modelOptions={activeModelOptions()}
        loading={acp.modelsLoading()}
        disabled={local.disabled || acp.allProvidersDisabled()}
        placement="bottom"
        shortcut={false}
        fullWidth
      />
    </div>
  );
}
