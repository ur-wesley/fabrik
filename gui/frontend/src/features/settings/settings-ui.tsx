import { Show, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { SettingsScopeBadge } from './settings-scope';
import { matchesSearchQuery } from './settings-search';
import type { SectionMeta } from './settings-sections';

export {
  SECTIONS,
  isSettingsSection,
  normalizeSettingsSection,
  sectionById,
} from './settings-sections';
export type { SectionId, SectionMeta, SettingsScope } from './settings-sections';

export function PaneTitle(props: {
  readonly section: SectionMeta;
  readonly actions?: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['section', 'actions']);
  return (
    <header class="mb-6 flex flex-wrap items-start justify-between gap-4 border-b border-line pb-4">
      <div class="flex items-start gap-3">
        <span class={cn(local.section.icon, 'mt-1 size-5 text-fg')} aria-hidden="true" />
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-heading text-fg">
              <HighlightText text={local.section.title} />
            </h2>
            <SettingsScopeBadge scope={local.section.scope} />
          </div>
          <p class="mt-1 text-body text-muted">
            <HighlightText text={local.section.blurb} />
          </p>
        </div>
      </div>
      <Show when={local.actions !== undefined}>
        <div class="flex flex-wrap items-center gap-2">{local.actions}</div>
      </Show>
    </header>
  );
}

export function SettingCard(props: {
  readonly class?: string;
  readonly children?: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return (
    <div class={cn('surface-card overflow-hidden rounded-card text-card-fg', local.class)}>
      {local.children}
    </div>
  );
}

export function SettingRow(props: {
  readonly label: string;
  readonly hint?: string;
  readonly searchKeywords?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['label', 'hint', 'searchKeywords', 'children']);
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const isMatch = (): boolean =>
    hasQuery() && matchesSearchQuery(search.query(), local.label, local.hint, local.searchKeywords);

  return (
    <div
      data-search-label={local.label}
      data-search-match={isMatch() ? 'true' : undefined}
      class={cn(
        'flex items-center justify-between gap-6 border-b border-line px-4 py-3 last:border-b-0',
        searchRowClass(search.query(), isMatch()),
      )}
    >
      <div class="min-w-0">
        <div class="text-body text-fg">
          <HighlightText text={local.label} />
        </div>
        <Show when={local.hint !== undefined && local.hint !== ''}>
          <TruncateTooltip
            title={local.hint ?? ''}
            triggerClass="mt-0.5 block truncate text-meta text-muted"
          >
            <HighlightText text={local.hint ?? ''} />
          </TruncateTooltip>
        </Show>
      </div>
      <div class="shrink-0 text-right text-body text-fg">{local.children}</div>
    </div>
  );
}

export function Field(props: {
  readonly label: string;
  readonly hint?: string;
  readonly searchKeywords?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  const [local] = splitProps(props, ['label', 'hint', 'searchKeywords', 'children']);
  return (
    <SettingRow label={local.label} hint={local.hint} searchKeywords={local.searchKeywords}>
      {local.children}
    </SettingRow>
  );
}

export function GroupLabel(props: { readonly children: JSX.Element }): JSX.Element {
  const [local] = splitProps(props, ['children']);
  return (
    <SectionLabel as="h3" class="mb-2 px-1">
      {typeof local.children === 'string' ? (
        <HighlightText text={local.children} />
      ) : (
        local.children
      )}
    </SectionLabel>
  );
}
