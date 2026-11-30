import { Show, createSignal, onMount, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Tooltip } from '../../components/ui/tooltip';
import { cn } from '../../lib/utils';
import { useSettingsConfigStore } from '../settings/settings-config-store';

export interface CompressionPopoverProps {
  readonly disabled?: boolean;
  readonly onCloseFocusInput?: () => void;
}

const IN_MODE_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'smart_max', label: 'Smart Max (Recommended)' },
  { value: 'balanced', label: 'Balanced' },
  { value: 'conservative', label: 'Safe' },
  { value: 'aggressive', label: 'Aggressive' },
  { value: 'max', label: 'Max' },
];

const OUT_MODE_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'lite', label: 'Lite — drop filler' },
  { value: 'full', label: 'Full — terse caveman' },
  { value: 'ultra', label: 'Ultra — telegraphic' },
];

export function CompressionPopover(props: CompressionPopoverProps): JSX.Element {
  const [local] = splitProps(props, ['disabled', 'onCloseFocusInput']);
  const store = useSettingsConfigStore();
  const [open, setOpen] = createSignal(false);

  onMount(() => {
    store.ensureLoaded();
  });

  const cfg = () =>
    store.config().compression ?? {
      in_enabled: false,
      in_mode: 'smart_max',
      out_enabled: false,
      out_mode: 'full',
    };

  const anyActive = (): boolean => cfg().in_enabled || cfg().out_enabled;

  const summaryBadge = (): string => {
    const c = cfg();
    if (c.in_enabled && c.out_enabled) return 'In+Out';
    if (c.in_enabled) return 'In';
    if (c.out_enabled) return 'Out';
    return 'Off';
  };

  const updateCompression = (patch: Partial<ReturnType<typeof cfg>>): void => {
    const cur = cfg();
    void store.persistCompression({
      in_enabled: patch.in_enabled ?? cur.in_enabled,
      in_mode: patch.in_mode ?? cur.in_mode,
      out_enabled: patch.out_enabled ?? cur.out_enabled,
      out_mode: patch.out_mode ?? cur.out_mode,
    });
  };

  return (
    <div class="relative shrink-0" data-testid="compression-popover-root">
      <PopoverRoot
        open={open()}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) {
            local.onCloseFocusInput?.();
          }
        }}
        placement="top-start"
        gutter={8}
      >
        <FastTip
          label={`Token compression: ${summaryBadge()}`}
          disabled={local.disabled === true}
          triggerClass="inline-flex shrink-0"
        >
          <PopoverTrigger
            aria-label="Token compression settings"
            data-testid="compression-popover-trigger"
            disabled={local.disabled === true}
            class={cn(
              'flex h-7 cursor-pointer items-center gap-1 rounded-control border border-transparent px-2 text-meta font-medium text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
              (open() || anyActive()) && 'bg-panel text-fg',
            )}
          >
            <span
              class={cn(
                'i-mdi-content-cut size-3.5 shrink-0',
                anyActive() ? 'text-accent' : 'text-muted',
              )}
              aria-hidden="true"
            />
            <span class="hidden @lg/composer:inline">Trim</span>
            <Show when={anyActive()}>
              <Badge variant="info" class="px-1 py-0 text-badge">
                {summaryBadge()}
              </Badge>
            </Show>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </PopoverTrigger>
        </FastTip>

        <PopoverContent size="md" class="gap-3 p-3" data-testid="compression-popover-content">
          <PopoverHeader
            title="Token Compression"
            description="Trim bulky inputs and keep agent replies concise"
            actions={
              <Tooltip
                placement="right-start"
                delay={150}
                triggerAs="button"
                triggerClass="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                triggerProps={{
                  'aria-label': 'Compression help',
                  'data-testid': 'compression-help-trigger',
                }}
                content={
                  <div
                    class="flex max-w-64 flex-col gap-2 p-1 text-meta text-muted"
                    data-testid="compression-help-content"
                  >
                    <p class="font-medium text-fg">How Compression Works</p>
                    <div>
                      <p class="font-medium text-fg">In — Trim-2 (Input)</p>
                      <p>
                        Runs Caveman&apos;s pure-Go ML line selector on bulky tool outputs and board
                        context. Drops noise verbatim while keeping code, paths, and errors
                        byte-for-byte exact.
                      </p>
                      <p class="mt-1 text-caption">
                        <strong class="text-fg">Smart Max</strong> keeps code/diffs safe and prunes
                        logs aggressively.
                      </p>
                    </div>
                    <div class="border-t border-line pt-2">
                      <p class="font-medium text-fg">Out — Caveman (Output)</p>
                      <p>
                        Instructs the agent to drop filler words and pleasantries while preserving
                        exact code blocks, commands, and errors.
                      </p>
                    </div>
                  </div>
                }
              >
                <span class="i-mdi-help-circle-outline size-4" aria-hidden="true" />
              </Tooltip>
            }
          />

          <PopoverBody class="flex flex-col gap-3">
            <div class="flex flex-col gap-2 rounded-control border border-line bg-base/40 p-2.5">
              <div class="flex items-center justify-between gap-2">
                <Switch
                  size="sm"
                  checked={cfg().in_enabled}
                  disabled={store.saving()}
                  onChange={(checked) => updateCompression({ in_enabled: checked })}
                  label="In: Trim-2 inputs"
                  description="Compress tool results & context"
                  aria-label="Enable input compression"
                />
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-meta text-muted">Preset</span>
                <SelectField
                  value={cfg().in_mode}
                  options={IN_MODE_OPTIONS}
                  disabled={!cfg().in_enabled || store.saving()}
                  onChange={(value) => updateCompression({ in_mode: value })}
                  aria-label="Input compression mode"
                  data-testid="compression-in-mode"
                  class="w-48"
                />
              </div>
            </div>

            <div class="flex flex-col gap-2 rounded-control border border-line bg-base/40 p-2.5">
              <div class="flex items-center justify-between gap-2">
                <Switch
                  size="sm"
                  checked={cfg().out_enabled}
                  disabled={store.saving()}
                  onChange={(checked) => updateCompression({ out_enabled: checked })}
                  label="Out: Caveman replies"
                  description="Terse responses, exact code"
                  aria-label="Enable output compression"
                />
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-meta text-muted">Style</span>
                <SelectField
                  value={cfg().out_mode}
                  options={OUT_MODE_OPTIONS}
                  disabled={!cfg().out_enabled || store.saving()}
                  onChange={(value) => updateCompression({ out_mode: value })}
                  aria-label="Output compression mode"
                  data-testid="compression-out-mode"
                  class="w-48"
                />
              </div>
            </div>
          </PopoverBody>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
