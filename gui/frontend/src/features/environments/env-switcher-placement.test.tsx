import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { DropdownMenuRoot } from '../../components/ui/dropdown-menu';
import { EnvironmentService } from '../../lib/api/services.gen';
import { EnvSwitcher } from './env-switcher';
import { localEnvView, resetEnvRuntimeForTest, resolvedCall } from './env-test-support';
import { resetEnvironmentsStoreForTest, useEnvironmentsStore } from './use-environments';

/** Placement values the switcher's menu root received, in render order. */
const rootPlacements: (string | undefined)[] = [];

/** Records the props the menu root receives, then renders the real root so the menu still works. */
function recordPlacement(options: { readonly placement?: string }): void {
  rootPlacements.push(options.placement);
}

function RecordingRoot(props: Parameters<typeof DropdownMenuRoot>[0]): JSX.Element {
  recordPlacement(props);
  return DropdownMenuRoot(props);
}

describe('EnvSwitcher menu placement', () => {
  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('gives the menu root placement top-start so the menu opens upward', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true })]),
    );
    await useEnvironmentsStore().refresh();
    rootPlacements.length = 0;

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <EnvSwitcher onManage={() => {}} menuRoot={RecordingRoot} />,
      host,
    );
    try {
      expect(rootPlacements.at(-1)).toBe('top-start');
    } finally {
      dispose();
      host.remove();
    }
  });
});
