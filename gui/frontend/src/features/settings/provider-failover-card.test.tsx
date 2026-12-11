import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ProviderFailoverCard, type FailoverChainSavePatch } from './provider-failover-card';

function mountCard(chain: string[], autoFailover: boolean) {
  const patches: FailoverChainSavePatch[] = [];
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ProviderFailoverCard
        chain={chain}
        autoFailover={autoFailover}
        saving={false}
        onSave={(patch) => {
          patches.push(patch);
        }}
      />
    ),
    host,
  );
  return { host, dispose, patches };
}

function typeInto(host: HTMLElement, value: string): void {
  const input = host.querySelector<HTMLInputElement>('input[aria-label="New failover target"]');
  if (input === null) {
    throw new Error('new-target input missing');
  }
  input.value = value;
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
}

function clickByLabel(host: HTMLElement, label: string): void {
  const el = host.querySelector<HTMLElement>(`[aria-label="${label}"]`);
  if (el === null) {
    throw new Error(`control ${label} missing`);
  }
  el.click();
}

const flush = (): Promise<void> => new Promise((r) => setTimeout(r, 0));

describe('ProviderFailoverCard', () => {
  test('toggle persists auto_failover alongside the unchanged chain', async () => {
    const { host, dispose, patches } = mountCard(['claude'], true);
    try {
      // A synthetic click double-toggles the Kobalte switch under happy-dom,
      // so drive the toggle through a single change event like a real toggle.
      const input = host.querySelector<HTMLInputElement>(
        'input[aria-label="Toggle automatic provider failover"]',
      );
      if (input === null) {
        throw new Error('failover toggle missing');
      }
      input.checked = false;
      input.dispatchEvent(new window.Event('change', { bubbles: true }));
      await flush();
      expect(patches).toEqual([{ failover_chain: ['claude'], auto_failover: false }]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('add appends a trimmed target and ignores blanks and duplicates', async () => {
    const { host, dispose, patches } = mountCard(['claude'], true);
    try {
      typeInto(host, '  cursor:composer-1  ');
      const add = [...host.querySelectorAll('button')].find((b) => b.textContent === 'Add');
      if (add === undefined) {
        throw new Error('Add button missing');
      }
      add.click();
      await flush();
      expect(patches).toEqual([
        { failover_chain: ['claude', 'cursor:composer-1'], auto_failover: true },
      ]);

      typeInto(host, 'CLAUDE');
      add.click();
      await flush();
      expect(patches).toHaveLength(1);

      typeInto(host, '   ');
      add.click();
      await flush();
      expect(patches).toHaveLength(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('move-up reorders and remove drops entries', async () => {
    const { host, dispose, patches } = mountCard(['opencode', 'claude'], true);
    try {
      const upClaude = host.querySelector('[aria-label="Move claude up"]');
      expect(upClaude).not.toBeNull();
      // The first row's up button is disabled.
      const upOpencode = host.querySelector('[aria-label="Move opencode up"]');
      expect((upOpencode as HTMLButtonElement | null)?.disabled).toBe(true);

      clickByLabel(host, 'Move claude up');
      await flush();
      expect(patches).toEqual([{ failover_chain: ['claude', 'opencode'], auto_failover: true }]);

      clickByLabel(host, 'Remove opencode');
      await flush();
      expect(patches).toEqual([
        { failover_chain: ['claude', 'opencode'], auto_failover: true },
        { failover_chain: ['claude'], auto_failover: true },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
