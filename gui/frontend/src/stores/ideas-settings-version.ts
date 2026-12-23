import { createSignal } from 'solid-js';

/** Goes up when the Ideas AI settings were saved, so an open Ideas screen reloads them. */
const [ideasSettingsVersion, setIdeasSettingsVersion] = createSignal(0);

export { ideasSettingsVersion };

export function markIdeasSettingsChanged(): void {
  setIdeasSettingsVersion((version) => version + 1);
}
