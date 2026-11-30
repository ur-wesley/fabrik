import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from './index';

describe('themed table primitives', () => {
  test('table shell, sticky header, label head and body cell carry repo tokens', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <TableCell>fabrik</TableCell>
            </TableRow>
          </TableBody>
          <TableFooter>
            <TableRow>
              <TableCell>1 row</TableCell>
            </TableRow>
          </TableFooter>
        </Table>
      ),
      host,
    );
    try {
      const table = host.querySelector('table');
      for (const token of ['w-full', 'border-collapse', 'text-left']) {
        expect(table?.className.split(/\s+/)).toContain(token);
      }
      const thead = host.querySelector('thead');
      for (const token of ['sticky', 'top-0', 'bg-sunken']) {
        expect(thead?.className.split(/\s+/)).toContain(token);
      }
      const th = host.querySelector('th');
      for (const token of ['px-2', 'py-1.5', 'text-label']) {
        expect(th?.className.split(/\s+/)).toContain(token);
      }
      const td = host.querySelector('td');
      for (const token of ['px-2', 'py-1.5', 'align-middle']) {
        expect(td?.className.split(/\s+/)).toContain(token);
      }
      const row = host.querySelector('tbody tr');
      expect(row?.className.split(/\s+/)).toContain('border-b');
      expect(host.textContent).toContain('fabrik');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('selected and interactive rows expose selection state and hover affordance', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <table>
          <tbody>
            <TableRow selected interactive data-testid="row">
              <td>picked</td>
            </TableRow>
          </tbody>
        </table>
      ),
      host,
    );
    try {
      const row = host.querySelector('tr');
      expect(row?.getAttribute('data-selected')).toBe('true');
      expect(row?.className.split(/\s+/)).toContain('bg-accent/12');
      expect(row?.className.split(/\s+/)).toContain('cursor-pointer');
    } finally {
      dispose();
      host.remove();
    }
  });
});
