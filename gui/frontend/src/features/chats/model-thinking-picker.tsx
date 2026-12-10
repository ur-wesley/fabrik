import type { JSX } from 'solid-js';
import type { SelectFieldOption } from '../../components/ui/select';
import { ModelPickerPopover, type ModelPickerOption } from './model-picker-popover';

export interface ModelThinkingPickerProps {
  readonly provider: string;
  readonly onProviderChange: (value: string) => void;
  readonly providerOptions: readonly ModelPickerOption[];
  readonly providerLocked: boolean;
  readonly model: string;
  readonly onModelChange: (value: string) => void;
  readonly modelOptions: readonly ModelPickerOption[];
  readonly modelsLoading?: boolean;
  readonly thinkingLevel: string;
  readonly onThinkingChange: (value: string) => void;
  readonly thinkingOptions: readonly SelectFieldOption[];
  readonly disabled?: boolean;
  readonly streaming?: boolean;
  /**
   * Kept for callers that report an empty catalog. An empty list never disables the trigger:
   * the user must still be able to open the picker, read the status and switch providers.
   */
  readonly noModels?: boolean;
}

export function ModelThinkingPicker(props: ModelThinkingPickerProps): JSX.Element {
  return (
    <ModelPickerPopover
      provider={props.provider}
      onProviderChange={props.onProviderChange}
      providerOptions={props.providerOptions}
      providerLocked={props.providerLocked}
      model={props.model}
      onModelChange={props.onModelChange}
      modelOptions={props.modelOptions}
      loading={props.modelsLoading}
      thinkingLevel={props.thinkingLevel}
      onThinkingChange={props.onThinkingChange}
      thinkingOptions={props.thinkingOptions}
      disabled={props.disabled === true}
      streaming={props.streaming}
      bare
    />
  );
}
