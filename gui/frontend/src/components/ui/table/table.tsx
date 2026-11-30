import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface TableProps extends JSX.HTMLAttributes<HTMLTableElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableElement | ((el: HTMLTableElement) => void);
}

/** Themed table shell: full-width, collapsed borders, left-aligned body text. */
export function Table(props: TableProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <table class={cn('w-full border-collapse text-left', local.class)} {...others}>
      {local.children}
    </table>
  );
}

export interface TableHeaderProps extends JSX.HTMLAttributes<HTMLTableSectionElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableSectionElement | ((el: HTMLTableSectionElement) => void);
}

/** Sticky header group that keeps column labels visible while scrolling. */
export function TableHeader(props: TableHeaderProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <thead class={cn('sticky top-0 z-[1] bg-sunken', local.class)} {...others}>
      {local.children}
    </thead>
  );
}

export interface TableBodyProps extends JSX.HTMLAttributes<HTMLTableSectionElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableSectionElement | ((el: HTMLTableSectionElement) => void);
}

/** Table body group. */
export function TableBody(props: TableBodyProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <tbody class={cn('[&_tr:last-child]:border-0', local.class)} {...others}>
      {local.children}
    </tbody>
  );
}

export interface TableFooterProps extends JSX.HTMLAttributes<HTMLTableSectionElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableSectionElement | ((el: HTMLTableSectionElement) => void);
}

/** Table footer group rendered above the bottom border with a sunken wash. */
export function TableFooter(props: TableFooterProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <tfoot class={cn('border-t border-line-subtle bg-sunken', local.class)} {...others}>
      {local.children}
    </tfoot>
  );
}

export interface TableRowProps extends JSX.HTMLAttributes<HTMLTableRowElement> {
  /** Tinted selected state (e.g. active TanStack row selection). */
  readonly selected?: boolean;
  /** Hover affordance for clickable rows. */
  readonly interactive?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableRowElement | ((el: HTMLTableRowElement) => void);
}

/**
 * Themed table row. Forwards standard `tr` attributes so TanStack Table and
 * Kobalte `ContextMenuTrigger` (`as={TableRow}` or `as="tr"`) work cleanly.
 */
export function TableRow(props: TableRowProps): JSX.Element {
  const [local, others] = splitProps(props, ['selected', 'interactive', 'class', 'children']);
  return (
    <tr
      data-selected={local.selected === true ? 'true' : undefined}
      aria-selected={local.selected === true ? 'true' : undefined}
      class={cn(
        'border-b border-line-subtle transition-fast',
        local.interactive === true && 'cursor-pointer hover:bg-fg/5',
        local.selected === true && 'bg-accent/12 hover:bg-accent/16',
        local.class,
      )}
      {...others}
    >
      {local.children}
    </tr>
  );
}

export interface TableHeadProps extends JSX.ThHTMLAttributes<HTMLTableCellElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableCellElement | ((el: HTMLTableCellElement) => void);
}

/** Column header cell using the uppercase `text-label` style. */
export function TableHead(props: TableHeadProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'scope']);
  return (
    <th
      scope={local.scope ?? 'col'}
      class={cn('px-2 py-1.5 text-left text-label', local.class)}
      {...others}
    >
      {local.children}
    </th>
  );
}

export interface TableCellProps extends JSX.HTMLAttributes<HTMLTableCellElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLTableCellElement | ((el: HTMLTableCellElement) => void);
}

/** Body cell with comfortable padding and middle alignment. */
export function TableCell(props: TableCellProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <td class={cn('px-2 py-1.5 align-middle text-body text-fg', local.class)} {...others}>
      {local.children}
    </td>
  );
}
