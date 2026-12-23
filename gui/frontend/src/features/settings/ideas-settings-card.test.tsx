import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { IdeaAIStatusView, IdeaSettings } from '../../types/ideas';
import { IdeasSettingsCard } from './ideas-settings-card';
import { SettingsSearchProvider } from './settings-highlight';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (cause) =>
    cause instanceof Error ? cause : new Error(String(cause)),
  );
}

function status(overrides: Partial<IdeaAIStatusView> = {}): IdeaAIStatusView {
  return {
    settings: {
      ai_enabled: true,
      notice_seen: true,
      provider: '',
      model: '',
      daily_limit: 100,
      auto_nudges: false,
    },
    resolved_provider: 'opencode',
    resolved_model: 'default',
    unavailable_reason: '',
    runs_today: 3,
    last_error: '',
    ...overrides,
  };
}

async function waitFor(check: () => boolean, timeoutMs = 3000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (check()) {
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('IdeasSettingsCard', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;
  let spies: Array<{ mockRestore: () => void }> = [];

  beforeEach(() => {
    host = document.createElement('div');
    document.body.appendChild(host);
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
    for (const spy of spies.toReversed()) {
      spy.mockRestore();
    }
    spies = [];
  });

  test('shows AI state, provider, model, limit, runs today, last error and unavailable reason', async () => {
    spies.push(
      spyOn(api, 'ideasAIStatus').mockImplementation(() =>
        okResult(
          status({
            unavailable_reason: 'Provider is not installed',
            last_error: 'timeout after 60s',
          }),
        ),
      ),
      spyOn(api, 'ideasSaveSettings').mockImplementation((settings: IdeaSettings) =>
        okResult(settings),
      ),
    );
    dispose = render(
      () => (
        <SettingsSearchProvider>
          <IdeasSettingsCard />
        </SettingsSearchProvider>
      ),
      host,
    );
    await waitFor(() => (host.textContent ?? '').includes('Runs today'));
    const text = host.textContent ?? '';
    expect(text).toContain('Runs today');
    expect(text).toContain('3');
    expect(text).toContain('Provider is not installed');
    expect(text).toContain('timeout after 60s');
    expect(text).toContain('Resolved: opencode');
  });

  test('saves toggles and clamps the daily limit', async () => {
    const saved: IdeaSettings[] = [];
    spies.push(
      spyOn(api, 'ideasAIStatus').mockImplementation(() => okResult(status())),
      spyOn(api, 'ideasSaveSettings').mockImplementation((settings: IdeaSettings) => {
        saved.push(settings);
        return okResult(settings);
      }),
    );
    dispose = render(
      () => (
        <SettingsSearchProvider>
          <IdeasSettingsCard />
        </SettingsSearchProvider>
      ),
      host,
    );
    await waitFor(() => host.querySelector('[role="switch"]') !== null);
    host.querySelector<HTMLElement>('[role="switch"]')?.click();
    await waitFor(() => saved.length === 1);
    expect(saved[0]?.ai_enabled).toBe(false);

    const limit = host.querySelector<HTMLInputElement>('input[aria-label="Ideas AI daily limit"]');
    await waitFor(() => limit !== null && !limit.disabled);
    if (limit !== null) {
      limit.value = '5000';
      limit.dispatchEvent(new Event('input', { bubbles: true }));
      limit.dispatchEvent(new Event('change', { bubbles: true }));
    }
    await waitFor(() => saved.length === 2);
    expect(saved[1]?.daily_limit).toBe(1000);
  });

  test('offers consent while the notice was not confirmed', async () => {
    const saved: IdeaSettings[] = [];
    const waiting = status();
    spies.push(
      spyOn(api, 'ideasAIStatus').mockImplementation(() =>
        okResult({ ...waiting, settings: { ...waiting.settings, notice_seen: false } }),
      ),
      spyOn(api, 'ideasSaveSettings').mockImplementation((settings: IdeaSettings) => {
        saved.push(settings);
        return okResult(settings);
      }),
    );
    dispose = render(
      () => (
        <SettingsSearchProvider>
          <IdeasSettingsCard />
        </SettingsSearchProvider>
      ),
      host,
    );
    await waitFor(() => (host.textContent ?? '').includes('Allow sending ideas'));
    [...host.querySelectorAll('button')]
      .find((button) => button.textContent?.trim() === 'Allow sending ideas')
      ?.click();
    await waitFor(() => saved.length === 1);
    expect(saved[0]?.notice_seen).toBe(true);
  });
});
