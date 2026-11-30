import { Show, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import type { WikiProvenance, WikiStatusResult } from '../../lib/api/wiki';
import { formatRelativeIsoTime } from './overview-wiki-header';
import { status } from './wiki-ui-store';

const ACP_GENERATOR_PREFIX = 'acp:';
const TOOLTIP_FILE_CAP = 8;

// Generator strings starting with "acp:" came from an AI build; anything else is a quick build.
export function describeGenerator(provenance: WikiProvenance | undefined): string {
  const generator = provenance?.generator ?? '';
  if (generator.startsWith(ACP_GENERATOR_PREFIX)) {
    const model = generator.slice(ACP_GENERATOR_PREFIX.length).trim();
    return model !== '' ? `AI (${model})` : 'AI';
  }
  return 'quick build';
}

export function wikiStatusTooltip(current: WikiStatusResult): string {
  const gen = current.generated;
  const lines = [
    `Version: ${gen.version}`,
    `Source: ${gen.git_branch ?? ''}@${gen.git_short_commit ?? ''}`,
    `Generated: ${gen.generated_at}`,
    `Generator: ${describeGenerator(gen)}`,
  ];
  if (current.stale) {
    const files = current.stale_files ?? [];
    if (files.length > 0) {
      lines.push('Changed files:', ...files.slice(0, TOOLTIP_FILE_CAP));
      if (files.length > TOOLTIP_FILE_CAP) {
        lines.push(`+${files.length - TOOLTIP_FILE_CAP} more`);
      }
    }
  }
  return lines.join('\n');
}

function outdatedLabel(current: WikiStatusResult): string {
  const count = current.stale_files?.length ?? 0;
  return count > 0 ? `Outdated · ${count} files` : 'Outdated';
}

export interface WikiStatusChipProps {
  readonly busy: boolean;
  readonly onUpdate: () => void;
}

// Freshness of the wiki on disk. When outdated it doubles as the Update action.
export function WikiStatusChip(props: WikiStatusChipProps): JSX.Element {
  return (
    <Show when={status()?.exists === true ? status() : null}>
      {(current) => (
        <FastTip label={wikiStatusTooltip(current())}>
          <Show
            when={current().stale}
            fallback={
              <span class="inline-flex h-7 cursor-default items-center gap-1.5 px-2 text-meta text-muted">
                <span class="size-1.5 shrink-0 rounded-pill bg-success" aria-hidden="true" />
                <span>
                  Up to date
                  {formatRelativeIsoTime(current().generated.generated_at) !== ''
                    ? ` · ${formatRelativeIsoTime(current().generated.generated_at)}`
                    : ''}
                </span>
              </span>
            }
          >
            <Button
              variant="ghost"
              size="sm"
              disabled={props.busy}
              onClick={() => props.onUpdate()}
            >
              <span class="size-1.5 shrink-0 rounded-pill bg-warning" aria-hidden="true" />
              <span>{outdatedLabel(current())}</span>
            </Button>
          </Show>
        </FastTip>
      )}
    </Show>
  );
}
