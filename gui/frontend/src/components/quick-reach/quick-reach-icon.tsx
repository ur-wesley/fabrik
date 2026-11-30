import { createEffect, Show, splitProps, type JSX } from 'solid-js';
import { buildIconLookupKey, resolveQuickReachIcon } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { useQuickReachStore } from '../../stores/quick-reach-store';

export interface QuickReachIconProps {
  readonly kind: string;
  readonly target: string;
  readonly workingDir?: string;
  readonly customIcon?: string;
  readonly repoPath?: string | null;
  readonly class?: string;
}

export function QuickReachIcon(props: QuickReachIconProps): JSX.Element {
  const [local] = splitProps(props, [
    'kind',
    'target',
    'workingDir',
    'customIcon',
    'repoPath',
    'class',
  ]);
  const store = useQuickReachStore();

  const custom = (): string => (local.customIcon ?? '').trim();
  const lookupKey = (): string =>
    buildIconLookupKey(local.kind, local.target, local.workingDir ?? '');

  createEffect(() => {
    if (custom() !== '') {
      return;
    }
    const t = local.target.trim();
    if (t === '') {
      return;
    }
    store.actions.requestIconResolution(
      {
        kind: local.kind,
        target: t,
        working_dir: local.workingDir ?? '',
      },
      local.repoPath,
    );
  });

  const nativeSrc = (): string => {
    if (custom() !== '') {
      return '';
    }
    return store.state.iconDataUrls()[lookupKey()] ?? '';
  };

  const fallbackClass = (): string =>
    resolveQuickReachIcon({
      kind: local.kind,
      target: local.target,
      customIcon: local.customIcon,
    });

  return (
    <Show
      when={nativeSrc() !== ''}
      fallback={
        <span class={cn(fallbackClass(), 'size-4 shrink-0', local.class)} aria-hidden="true" />
      }
    >
      <img
        src={nativeSrc()}
        alt=""
        aria-hidden="true"
        class={cn('size-4 shrink-0 rounded-control object-contain', local.class)}
      />
    </Show>
  );
}
