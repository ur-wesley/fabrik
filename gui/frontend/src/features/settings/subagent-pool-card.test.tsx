import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { SettingsSearchProvider } from './settings-highlight';
import { SubagentPoolCard, type SubagentPoolSavePatch } from './subagent-pool-card';

function mountCard(pool: readonly string[], prefer: boolean) {
  const patches: SubagentPoolSavePatch[] = [];
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <SettingsSearchProvider>
        <SubagentPoolCard
          pool={pool}
          preferCrossProvider={prefer}
          knownTargets={['opencode', 'claude', 'cursor', 'vibe']}
          saving={false}
          onSave={(patch) => {
            patches.push(patch);
            return undefined;
          }}
        />
      </SettingsSearchProvider>
    ),
    host,
  );
  return { host, dispose, patches };
}

function typeInto(host: HTMLElement, value: string): void {
  const input = host.querySelector<HTMLInputElement>('input[aria-label="New pool target"]');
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

describe('SubagentPoolCard', () => {
  test('toggle persists prefer_cross_provider alongside the unchanged pool', async () => {
    const { host, dispose, patches } = mountCard(['opencode'], true);
    try {
      // A synthetic click double-toggles the Kobalte switch under happy-dom,
      // so drive the toggle through a single change event like a real toggle.
      const input = host.querySelector<HTMLInputElement>(
        'input[aria-label="Toggle prefer other providers"]',
      );
      if (input === null) {
        throw new Error('prefer toggle missing');
      }
      input.checked = false;
      input.dispatchEvent(new window.Event('change', { bubbles: true }));
      await flush();
      expect(patches).toEqual([{ subagent_pool: ['opencode'], prefer_cross_provider: false }]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('add appends a trimmed target and ignores blanks and duplicates', async () => {
    const { host, dispose, patches } = mountCard(['cursor:composer-1'], true);
    try {
      typeInto(host, '  opencode:x  ');
      const add = [...host.querySelectorAll('button')].find((b) => b.textContent === 'Add');
      if (add === undefined) {
        throw new Error('Add button missing');
      }
      add.click();
      await flush();
      expect(patches).toEqual([
        { subagent_pool: ['cursor:composer-1', 'opencode:x'], prefer_cross_provider: true },
      ]);

      typeInto(host, 'CURSOR:composer-1');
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

  test('known targets are suggested and move-up reorders, remove drops entries', async () => {
    const { host, dispose, patches } = mountCard(['opencode', 'claude'], true);
    try {
      const options = [...host.querySelectorAll('datalist#subagent-pool-known-targets option')].map(
        (o) => o.getAttribute('value'),
      );
      expect(options).toContain('vibe');

      const upClaude = host.querySelector('[aria-label="Move claude up"]');
      expect(upClaude).not.toBeNull();
      // The first row's up button is disabled.
      const upOpencode = host.querySelector('[aria-label="Move opencode up"]');
      expect((upOpencode as HTMLButtonElement | null)?.disabled).toBe(true);

      clickByLabel(host, 'Move claude up');
      await flush();
      expect(patches).toEqual([
        { subagent_pool: ['claude', 'opencode'], prefer_cross_provider: true },
      ]);

      clickByLabel(host, 'Remove opencode');
      await flush();
      expect(patches).toEqual([
        { subagent_pool: ['claude', 'opencode'], prefer_cross_provider: true },
        { subagent_pool: ['claude'], prefer_cross_provider: true },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
