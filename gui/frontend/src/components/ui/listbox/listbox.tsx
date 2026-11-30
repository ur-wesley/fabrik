import { Listbox as ListboxPrimitive, useListboxContext } from '@kobalte/core/listbox';
import { createMemo, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { LISTBOX_ITEM_CLASS } from '../menu-classes';

export interface ListboxItemState {
  /** True when this option is the controlled selection. Read it inside JSX so it stays reactive. */
  readonly selected: boolean;
  /** True when keyboard focus is on this option. Read it inside JSX so it stays reactive. */
  readonly highlighted: boolean;
}

export interface ListboxGroup<T, G extends string = string> {
  readonly key: G;
  readonly label: string;
  readonly options: readonly T[];
}

export interface ListboxProps<T, G extends string = string> {
  /** Flat options. Ignored when `groups` is set. */
  readonly options?: readonly T[];
  /** Grouped options; empty groups are not rendered. */
  readonly groups?: readonly ListboxGroup<T, G>[];
  readonly optionValue: (option: T) => string;
  readonly optionTextValue: (option: T) => string;
  /** Single selected option value, or null for none. */
  readonly value: string | null;
  readonly onChange: (value: string) => void;
  readonly renderItem: (option: T, state: ListboxItemState) => JSX.Element;
  readonly renderGroupHeader?: (key: G, label: string) => JSX.Element;
  /** Optional DOM id for each option element (used by callers for scrolling). */
  readonly itemId?: (option: T) => string;
  /** Move selection when focus moves between options (arrow keys). */
  readonly selectOnFocus?: boolean;
  /** Set to false when letter keys are used as app shortcuts. Defaults to true. */
  readonly typeahead?: boolean;
  readonly 'aria-label': string;
  readonly class?: string;
  readonly itemClass?: string;
  readonly 'data-testid'?: string;
}

interface ItemRow<T> {
  readonly type: 'item';
  readonly key: string;
  readonly text: string;
  readonly option: T;
}

interface GroupRow<T, G extends string> {
  readonly type: 'group';
  readonly key: G;
  readonly label: string;
  readonly items: readonly ItemRow<T>[];
}

type Row<T, G extends string> = ItemRow<T> | GroupRow<T, G>;

/**
 * Single-select listbox built on Kobalte. Keyboard navigation, typeahead and
 * ARIA (role, aria-selected, activedescendant/roving focus) come from Kobalte.
 * Option look is `LISTBOX_ITEM_CLASS`; highlight and selection use the
 * `data-[highlighted]` and `data-[selected]` attributes.
 */
export function Listbox<T, G extends string = string>(props: ListboxProps<T, G>): JSX.Element {
  const rows = createMemo((): Row<T, G>[] => {
    const toItem = (option: T): ItemRow<T> => ({
      type: 'item',
      key: props.optionValue(option),
      text: props.optionTextValue(option),
      option,
    });
    if (props.groups !== undefined) {
      return props.groups
        .filter((group) => group.options.length > 0)
        .map((group) => ({
          type: 'group' as const,
          key: group.key,
          label: group.label,
          items: group.options.map(toItem),
        }));
    }
    return (props.options ?? []).map(toItem);
  });

  const selectedKeys = createMemo((): string[] => (props.value === null ? [] : [props.value]));

  return (
    <ListboxPrimitive<Row<T, G>, GroupRow<T, G>>
      options={rows()}
      optionValue={(row) => (row.type === 'item' ? row.key : 'group:'.concat(row.key))}
      optionTextValue={(row) => (row.type === 'item' ? row.text : row.label)}
      optionGroupChildren="items"
      value={selectedKeys()}
      onChange={(keys) => {
        const next = keys.values().next().value;
        if (next !== undefined && next !== props.value) {
          props.onChange(next);
        }
      }}
      selectionMode="single"
      disallowEmptySelection
      allowDuplicateSelectionEvents={false}
      selectOnFocus={props.selectOnFocus ?? false}
      disallowTypeAhead={props.typeahead === false}
      aria-label={props['aria-label']}
      data-testid={props['data-testid']}
      class={cn('m-0 list-none p-0 outline-none', props.class)}
      renderItem={(node) => {
        // Kobalte emits section items as top-level nodes after their section node,
        // so a section renders only its header.
        const row = node.rawValue;
        if (row.type !== 'item') {
          return null;
        }
        const ctx = useListboxContext();
        const state: ListboxItemState = {
          get selected() {
            return props.value === row.key;
          },
          get highlighted() {
            return ctx.listState().selectionManager().focusedKey() === row.key;
          },
        };
        const idProps = props.itemId !== undefined ? { id: props.itemId(row.option) } : {};
        return (
          <ListboxPrimitive.Item
            item={node}
            class={cn(LISTBOX_ITEM_CLASS, props.itemClass)}
            {...idProps}
          >
            {props.renderItem(row.option, state)}
          </ListboxPrimitive.Item>
        );
      }}
      renderSection={(section) => (
        <ListboxPrimitive.Section class="contents">
          {props.renderGroupHeader !== undefined
            ? props.renderGroupHeader(section.rawValue.key, section.rawValue.label)
            : section.rawValue.label}
        </ListboxPrimitive.Section>
      )}
    />
  );
}
