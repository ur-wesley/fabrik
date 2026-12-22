import { expect, test } from 'bun:test';
import { createSignal, Show } from 'solid-js';
import { render } from 'solid-js/web';
import { PaneSkeleton } from './pane-skeleton';

test('only the active slow pane announces loading, with decorative, motion-safe placeholders', async () => {
  const host = document.createElement('div');
  const [files, setFiles] = createSignal(true);
  const dispose = render(
    () => (
      <Show when={files()} fallback={<PaneSkeleton label="Loading checks" variant="checks" />}>
        <PaneSkeleton label="Loading files" variant="files" />
      </Show>
    ),
    host,
  );
  try {
    expect(host.querySelector('[role="status"]')).toBeNull();
    setFiles(false);
    await Bun.sleep(240);
    expect(host.querySelectorAll('[role="status"]')).toHaveLength(1);
    expect(host.textContent).toBe('Loading checks');
    expect(host.querySelectorAll('[aria-hidden="true"]')).toHaveLength(7);
    expect(host.querySelectorAll('[class*="motion-reduce:animate-none"]')).toHaveLength(7);
  } finally {
    dispose();
  }
});
