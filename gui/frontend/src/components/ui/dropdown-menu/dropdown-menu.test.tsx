import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from './index';

async function waitForRole(role: string, timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const item = document.body.querySelector(`[role="${role}"]`);
    if (item !== null) {
      return item;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error(`Timed out waiting for role=${role}`);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function openMenu(trigger: Element): void {
  trigger.dispatchEvent(
    new PointerEvent('pointerdown', {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerType: 'mouse',
    }),
  );
}

function cleanup(host: HTMLElement, dispose: () => void): void {
  dispose();
  host.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

describe('dropdown menu checkbox and radio items', () => {
  test('checked checkbox item exposes menuitemcheckbox with aria-checked', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <DropdownMenuRoot>
          <DropdownMenuTrigger data-testid="trigger">Open</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuCheckboxItem checked={true} onChange={() => {}}>
              Cursor blink
            </DropdownMenuCheckboxItem>
            <DropdownMenuCheckboxItem checked={false} onChange={() => {}}>
              Copy on selection
            </DropdownMenuCheckboxItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>
      ),
      host,
    );
    try {
      openMenu(host.querySelector('[data-testid="trigger"]') as Element);
      const blink = await waitForRole('menuitemcheckbox');
      expect(blink.getAttribute('aria-checked')).toBe('true');
      const copy = Array.from(document.body.querySelectorAll('[role="menuitemcheckbox"]')).find(
        (el) => el.textContent?.includes('Copy on selection'),
      );
      expect(copy?.getAttribute('aria-checked')).toBe('false');
    } finally {
      cleanup(host, dispose);
    }
  });

  test('radio group marks only the selected item with aria-checked', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [value, setValue] = createSignal('block');
    const dispose = render(
      () => (
        <DropdownMenuRoot>
          <DropdownMenuTrigger data-testid="trigger">Open</DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuRadioGroup value={value()} onChange={setValue}>
              <DropdownMenuRadioItem value="bar">Bar</DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="block">Block</DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenuRoot>
      ),
      host,
    );
    try {
      openMenu(host.querySelector('[data-testid="trigger"]') as Element);
      await waitForRole('menuitemradio');
      const radios = Array.from(document.body.querySelectorAll('[role="menuitemradio"]'));
      expect(radios.length).toBe(2);
      const block = radios.find((el) => el.textContent?.includes('Block'));
      const bar = radios.find((el) => el.textContent?.includes('Bar'));
      expect(block?.getAttribute('aria-checked')).toBe('true');
      expect(bar?.getAttribute('aria-checked')).toBe('false');
    } finally {
      cleanup(host, dispose);
    }
  });
});

describe('dropdown menu content prop forwarding', () => {
  test('DropdownMenuContent forwards aria-label and data-testid to the menu element', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <DropdownMenuRoot>
          <DropdownMenuTrigger>Open</DropdownMenuTrigger>
          <DropdownMenuContent aria-label="Row actions" data-testid="row-actions-menu">
            <DropdownMenuCheckboxItem checked={false} onChange={() => {}}>
              Pin
            </DropdownMenuCheckboxItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>
      ),
      host,
    );
    try {
      openMenu(host.querySelector('button') as Element);
      const menu = await waitForRole('menu');
      expect(menu.getAttribute('aria-label')).toBe('Row actions');
      expect(menu.getAttribute('data-testid')).toBe('row-actions-menu');
    } finally {
      cleanup(host, dispose);
    }
  });
});
