import { createEffect, createMemo, createSignal, onCleanup, type Accessor } from 'solid-js';
import { entryMatches, type SettingsSearchEntry } from './settings-search';
import { SECTIONS, type SectionId } from './settings-ui';
import type { SettingsSearchContextValue } from './settings-highlight';

function visible(element: HTMLElement): boolean {
  return !element.closest('[hidden],[inert],[aria-hidden="true"],.hidden');
}

export function createSettingsNavigation(
  search: SettingsSearchContextValue,
  catalog: Accessor<readonly SettingsSearchEntry[]>,
  section: Accessor<SectionId>,
  options: { container: Accessor<HTMLElement | undefined>; open: (id: SectionId) => void },
) {
  let input: HTMLInputElement | undefined;
  const [target, setTarget] = createSignal<HTMLElement>();
  const results = createMemo(() => {
    const matches = catalog().filter((entry) => entryMatches(entry, search.query()));
    return SECTIONS.flatMap((item) => matches.filter((entry) => entry.section === item.id));
  });
  const index = createMemo(() => {
    const selected = search.selected();
    if (selected?.section === section()) {
      const position = results().findIndex(
        (entry) => entry.id === selected.id && entry.section === selected.section,
      );
      if (position >= 0) return position;
    }
    return results().findIndex((entry) => entry.section === section());
  });
  const step = (direction: 1 | -1): void => {
    const count = results().length;
    if (!count) return;
    const start = index() < 0 && direction < 0 ? 0 : index();
    const next = results()[(start + direction + count) % count];
    if (!next) return;
    search.select(next);
    if (next.section !== section()) options.open(next.section);
    input?.focus({ preventScroll: true });
  };
  const clear = (): void => {
    search.clearQuery();
    input?.focus();
  };
  const keyDown = (event: KeyboardEvent): void => {
    if (event.isComposing) return;
    if (event.key === 'Escape' && search.query() !== '') {
      event.preventDefault();
      event.stopPropagation();
      clear();
    } else if (event.key === 'Enter' && results().length) {
      event.preventDefault();
      event.stopPropagation();
      step(event.shiftKey ? -1 : 1);
    }
  };
  createEffect(() => {
    const root = options.container();
    const entry = results()[index()];
    if (!root || !entry) return;
    const ordinal = results()
      .slice(0, index())
      .filter(
        (other) =>
          other.section === entry.section &&
          other.providerTab === entry.providerTab &&
          other.decisionTab === entry.decisionTab,
      ).length;
    let current: HTMLElement | undefined;
    const locate = (): void => {
      const pane = root.querySelector<HTMLElement>(`[data-settings-pane="${entry.section}"]`);
      if (!pane || !visible(pane)) return;
      const rows = Array.from(
        pane.querySelectorAll<HTMLElement>('[data-search-match="true"]'),
      ).filter(visible);
      const label = entry.label.toLowerCase();
      const row =
        Array.from(pane.querySelectorAll<HTMLElement>('[data-search-label]')).find(
          (item) => item.dataset.searchLabel?.toLowerCase() === label && visible(item),
        ) ??
        rows.find((item) => item.textContent?.trim().toLowerCase().startsWith(label)) ??
        rows[ordinal] ??
        rows[0] ??
        Array.from(pane.querySelectorAll<HTMLElement>('mark')).find(visible);
      if (current === row) return;
      current?.removeAttribute('data-search-active');
      current = row;
      setTarget(row);
      if (row) {
        row.dataset.searchActive = 'true';
        row.scrollIntoView?.({ block: 'nearest', behavior: 'instant' });
      }
    };
    // Suspense and nested tabs can resolve after the section changes.
    const observer = new MutationObserver(locate);
    observer.observe(root, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ['data-search-match', 'hidden', 'inert', 'aria-hidden'],
    });
    locate();
    onCleanup(() => {
      observer.disconnect();
      current?.removeAttribute('data-search-active');
      setTarget(undefined);
    });
  });
  const focus = (): void => {
    const row = target();
    if (!row || !visible(row)) return;
    const control = Array.from(
      row.querySelectorAll<HTMLElement>(
        'input:not(:disabled):not([type=hidden]),textarea:not(:disabled),select:not(:disabled),button:not(:disabled),[tabindex="0"]',
      ),
    ).find(visible);
    if (!control && !row.hasAttribute('tabindex')) row.tabIndex = -1;
    (control ?? row).focus();
  };
  const summary = (): string => {
    const count = results().length;
    if (!count) return 'No matches';
    if (index() < 0) return count === 1 ? '1 match' : count + ' matches';
    return index() + 1 + ' of ' + count;
  };
  return {
    summary,
    step,
    clear,
    keyDown,
    focus,
    target,
    ref: (el: HTMLInputElement) => {
      input = el;
    },
  };
}
