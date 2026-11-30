import { For, Show, splitProps, type JSX } from 'solid-js';
import { QUICK_REACH_ACCENTS, QUICK_REACH_CURATED_ICONS } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { IconButton } from '../ui/icon-button';
import { QuickReachIcon } from './quick-reach-icon';

export interface QuickReachAppearanceFieldsProps {
  readonly color: string;
  readonly icon: string;
  readonly allowAutoIcon: boolean;
  readonly previewKind?: string;
  readonly previewTarget?: string;
  readonly previewWorkingDir?: string;
  readonly onChangeColor: (next: string) => void;
  readonly onChangeIcon: (next: string) => void;
}

export function QuickReachAppearanceFields(props: QuickReachAppearanceFieldsProps): JSX.Element {
  const [local] = splitProps(props, [
    'color',
    'icon',
    'allowAutoIcon',
    'previewKind',
    'previewTarget',
    'previewWorkingDir',
    'onChangeColor',
    'onChangeIcon',
  ]);

  return (
    <>
      <div class="flex flex-col gap-1.5">
        <span class="text-meta">Accent Color</span>
        <div class="flex flex-wrap gap-1.5">
          <For each={QUICK_REACH_ACCENTS}>
            {(acc) => (
              <Button
                variant="ghost"
                size="sm"
                aria-pressed={local.color === acc.id}
                onClick={() => local.onChangeColor(acc.id)}
                class={cn(
                  'rounded-pill px-2.5',
                  local.color === acc.id
                    ? 'border-accent bg-accent-bg text-accent-text'
                    : 'border-line bg-panel text-muted hover:text-fg',
                )}
              >
                <span class={cn('size-2 rounded-pill', acc.dotClass)} aria-hidden="true" />
                <span>{acc.label}</span>
              </Button>
            )}
          </For>
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="text-meta">Icon</span>
            <Show when={local.allowAutoIcon && local.previewKind !== undefined}>
              <span class="inline-flex items-center gap-1 rounded-pill border border-line bg-panel px-2 py-0.5 text-meta">
                <QuickReachIcon
                  kind={local.previewKind ?? 'file'}
                  target={local.previewTarget ?? ''}
                  workingDir={local.previewWorkingDir ?? ''}
                  customIcon={local.icon}
                  class="size-3.5"
                />
                <span>{local.icon === '' ? 'App / Auto' : 'Custom'}</span>
              </span>
            </Show>
          </div>
          <Show when={local.icon !== '' && local.allowAutoIcon}>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => local.onChangeIcon('')}
              class="h-auto border-transparent px-1 text-accent-text hover:bg-transparent hover:underline"
            >
              Use App / Auto Icon
            </Button>
          </Show>
        </div>
        <div class="grid grid-cols-8 gap-1">
          <For each={QUICK_REACH_CURATED_ICONS}>
            {(entry) => (
              <IconButton
                icon={entry.icon}
                label={`Select ${entry.label} icon`}
                tooltip={false}
                aria-pressed={local.icon === entry.icon}
                onClick={() => local.onChangeIcon(entry.icon)}
                class={cn(
                  'size-8 border',
                  local.icon === entry.icon
                    ? 'border-accent bg-accent-bg text-accent-text'
                    : 'border-line bg-panel text-muted hover:text-fg',
                )}
              />
            )}
          </For>
        </div>
      </div>
    </>
  );
}
