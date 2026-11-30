import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AccessModePopover } from './access-mode-popover';

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the access mode picker');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function radioName(input: HTMLInputElement): string {
  const labelId = input.getAttribute('aria-labelledby') ?? '';
  return document.getElementById(labelId)?.textContent?.trim() ?? '';
}

function segmentFor(input: HTMLInputElement): HTMLElement {
  const control = input.closest('[role="group"]')?.querySelector<HTMLElement>('[id$="-control"]');
  if (control === null || control === undefined) throw new Error('segment control missing');
  return control;
}

describe('AccessModePopover', () => {
  test('opens a Permissions panel with four segments in restrictive-to-permissive order', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <AccessModePopover accessMode="ask" onAccessModeChange={() => undefined} />,
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Directory access mode"]'),
      );
      trigger.click();
      const panel = await waitFor(
        () =>
          Array.from(document.body.querySelectorAll<HTMLElement>('div')).find(
            (el) => el.querySelector('[role="radiogroup"]') !== null,
          ) ?? null,
      );
      expect(panel.textContent).toContain('Permissions');
      const radios = Array.from(panel.querySelectorAll<HTMLInputElement>('input[type="radio"]'));
      expect(radios.map(radioName)).toEqual(['Read-only', 'Ask', 'Auto', 'Full access']);
      // The selected mode's title and description are shown below the segments.
      expect(panel.textContent).toContain('Agents ask before editing files or running commands.');
      await new Promise((resolve) => setTimeout(resolve, 100));
    } finally {
      dispose();
      host.remove();
    }
  });

  test('reports the picked access mode and stays open', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const picked: string[] = [];
    const dispose = render(
      () => (
        <AccessModePopover
          accessMode="full"
          onAccessModeChange={(value) => {
            picked.push(value);
          }}
        />
      ),
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Directory access mode"]'),
      );
      trigger.click();
      const auto = await waitFor(() =>
        document.body.querySelector<HTMLInputElement>('input[type="radio"][value="auto"]'),
      );
      expect(radioName(auto)).toBe('Auto');
      segmentFor(auto).click();
      expect(picked).toEqual(['auto']);
      await new Promise((resolve) => setTimeout(resolve, 100));
      expect(document.body.querySelector('input[type="radio"][value="auto"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('selecting the already-selected mode reports no change', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const picked: string[] = [];
    const dispose = render(
      () => (
        <AccessModePopover
          accessMode="read-only"
          onAccessModeChange={(value) => {
            picked.push(value);
          }}
        />
      ),
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Directory access mode"]'),
      );
      trigger.click();
      const readOnly = await waitFor(() =>
        document.body.querySelector<HTMLInputElement>('input[type="radio"][value="read-only"]'),
      );
      segmentFor(readOnly).click();
      expect(picked).toEqual([]);
      await new Promise((resolve) => setTimeout(resolve, 100));
    } finally {
      dispose();
      host.remove();
    }
  });
});
