import { afterEach, beforeEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import {
  accentPreset,
  ditherStrength,
  ligaturesEnabled,
  reduceMotionPref,
  reduceTransparency,
  resetAppearancePrefs,
  uiDensity,
} from '../../lib/appearance';
import { setThemePref } from '../../lib/theme';
import { AppearanceSettingsCard } from './appearance-settings-card';
import { SettingsSearchProvider } from './settings-highlight';

async function flush(): Promise<void> {
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
}

function clearRootAppearance(): void {
  const root = document.documentElement;
  delete root.dataset.theme;
  delete root.dataset.accent;
  delete root.dataset.dither;
  delete root.dataset.reduceTransparency;
  delete root.dataset.reduceMotion;
  delete root.dataset.ligatures;
  delete root.dataset.density;
  root.style.removeProperty('--fabrik-dither-strength');
}

/** Segmented options render as `div#…-control` inside the `[aria-label]` radio group. */
function clickSegmentedOption(host: ParentNode, ariaLabel: string, label: string): boolean {
  const root = host.querySelector(`[aria-label="${ariaLabel}"]`);
  if (root === null) {
    return false;
  }
  const control = [...root.querySelectorAll<HTMLElement>('div[id$="-control"]')].find(
    (element) => element.textContent?.trim() === label,
  );
  if (control === undefined) {
    return false;
  }
  control.click();
  return true;
}

/** Switch toggles on the control div that wraps the native checkbox. */
function toggleSwitch(host: ParentNode, ariaLabel: string): boolean {
  const input = host.querySelector<HTMLInputElement>(`input[aria-label="${ariaLabel}"]`);
  const control = input?.parentElement ?? null;
  if (control === null) {
    return false;
  }
  control.click();
  return true;
}

function clickButtonByText(host: ParentNode, text: string): boolean {
  const button = [...host.querySelectorAll('button')].find(
    (element) => element.textContent?.trim() === text,
  );
  if (button === undefined) {
    return false;
  }
  button.click();
  return true;
}

describe('AppearanceSettingsCard', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  beforeEach(() => {
    setThemePref('system');
    resetAppearancePrefs();
    clearRootAppearance();
    host = document.createElement('div');
    document.body.appendChild(host);
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
    setThemePref('system');
    resetAppearancePrefs();
    clearRootAppearance();
  });

  function mount(): void {
    dispose = render(
      () => (
        <SettingsSearchProvider>
          <AppearanceSettingsCard />
        </SettingsSearchProvider>
      ),
      host,
    );
  }

  it('renders the appearance controls', () => {
    mount();
    const text = host.textContent ?? '';
    expect(text).toContain('Theme');
    expect(text).toContain('Accent color');
    expect(text).toContain('UI dither');
    expect(text).toContain('UI density');
    expect(text).toContain('Reduce transparency');
    expect(text).toContain('Reduce motion');
    expect(text).toContain('Font ligatures');
    expect(host.querySelector('[aria-label="Theme"]')).not.toBeNull();
    expect(host.querySelector('[aria-label="UI dither"]')).not.toBeNull();
    expect(host.querySelector('[aria-label="UI density"]')).not.toBeNull();
    // Dither intensity is progressively disclosed, hidden while dither is off.
    expect(text).not.toContain('Dither intensity');
  });

  it('reveals the dither slider only when a dither mode is active and persists strength', async () => {
    mount();
    expect(host.querySelector('input[aria-label="Dither intensity"]')).toBeNull();

    expect(clickSegmentedOption(host, 'UI dither', 'Bayer')).toBe(true);
    await flush();

    const slider = host.querySelector<HTMLInputElement>('input[aria-label="Dither intensity"]');
    expect(slider).not.toBeNull();
    if (slider === null) {
      return;
    }

    slider.value = '80';
    slider.dispatchEvent(new window.Event('input', { bubbles: true }));
    await flush();

    expect(ditherStrength()).toBe(0.8);
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('0.8');

    expect(clickSegmentedOption(host, 'UI dither', 'Off')).toBe(true);
    await flush();
    expect(host.querySelector('input[aria-label="Dither intensity"]')).toBeNull();
  });

  it('updates the accent preset and html dataset when a swatch is clicked', async () => {
    mount();
    expect(clickButtonByText(host, 'Emerald')).toBe(true);
    await flush();
    expect(accentPreset()).toBe('emerald');
    expect(document.documentElement.dataset.accent).toBe('emerald');

    expect(clickButtonByText(host, 'Cobalt')).toBe(true);
    await flush();
    expect(accentPreset()).toBe('cobalt');
    expect(document.documentElement.dataset.accent).toBeUndefined();
  });

  it('toggles reduce transparency, reduce motion, density, and ligatures', async () => {
    mount();

    expect(toggleSwitch(host, 'Reduce transparency')).toBe(true);
    await flush();
    expect(reduceTransparency()).toBe(true);
    expect(document.documentElement.dataset.reduceTransparency).toBe('true');

    expect(toggleSwitch(host, 'Font ligatures')).toBe(true);
    await flush();
    expect(ligaturesEnabled()).toBe(false);
    expect(document.documentElement.dataset.ligatures).toBe('off');

    expect(clickSegmentedOption(host, 'Reduce motion', 'Reduce')).toBe(true);
    await flush();
    expect(reduceMotionPref()).toBe('reduce');
    expect(document.documentElement.dataset.reduceMotion).toBe('reduce');

    expect(clickSegmentedOption(host, 'UI density', 'Comfortable')).toBe(true);
    await flush();
    expect(uiDensity()).toBe('comfortable');
    expect(document.documentElement.dataset.density).toBe('comfortable');
  });

  it('shows Reset only when customized and restores defaults', async () => {
    mount();
    expect(clickButtonByText(host, 'Reset')).toBe(false);

    expect(clickButtonByText(host, 'Rose')).toBe(true);
    await flush();
    expect(clickButtonByText(host, 'Reset')).toBe(true);

    await flush();
    expect(accentPreset()).toBe('cobalt');
    expect(uiDensity()).toBe('default');
    expect(document.documentElement.dataset.accent).toBeUndefined();
    expect(clickButtonByText(host, 'Reset')).toBe(false);
  });
});
