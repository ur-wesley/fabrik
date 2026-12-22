import { expect, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { createWorkbenchRead } from './workbench-checks-read';

const settle = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

test('a failed refresh retains a verified zero only for the same repo, ignoring late retries', async () => {
  const late = Promise.withResolvers<number>();
  let attempt = 0;
  const fixture = createRoot((dispose) => {
    const [repo, setRepo] = createSignal('old');
    const read = createWorkbenchRead('test:git', repo, async (r) => {
      if (r === 'new') throw new Error('unavailable');
      attempt++;
      if (attempt === 1) return 0;
      if (attempt === 2) throw new Error('refresh failed');
      return late.promise;
    });
    return { read, setRepo, dispose };
  });
  const { read, setRepo, dispose } = fixture;
  try {
    expect(read.loading()).toBe(true);
    await settle();
    expect(read.data()).toBe(0);
    read.refresh();
    expect(read.data()).toBe(0);
    await settle();
    expect(read.failed()).toBe(true);
    expect(read.data()).toBe(0);
    read.refresh();
    await settle();
    setRepo('new');
    expect(read.data()).toBeNull();
    late.resolve(42);
    await settle();
    expect(read.failed()).toBe(true);
    expect(read.data()).toBeNull();
  } finally {
    dispose();
  }
});

test('rapid query changes clear rows during debounce and isolate independent failures', async () => {
  const first = Promise.withResolvers<string[]>();
  const fixture = createRoot((dispose) => {
    const [scope, setScope] = createSignal<{ query: string } | null>({ query: 'first' });
    const list = createWorkbenchRead('test:list', scope, async (input) =>
      input.query === 'first' ? first.promise : [input.query],
    );
    const git = createWorkbenchRead(
      'test:diff',
      () => 'repo',
      async () => {
        throw new Error('git unavailable');
      },
    );
    return { list, git, setScope, dispose };
  });
  const { list, git, setScope, dispose } = fixture;
  try {
    await settle();
    setScope({ query: 'second' });
    await settle();
    expect(list.data()).toEqual(['second']);
    expect(git.failed()).toBe(true);
    setScope(null);
    expect(list.data()).toBeNull();
    setScope({ query: 'third' });
    first.resolve(['old']);
    await settle();
    expect(list.data()).toEqual(['third']);
    expect(list.failed()).toBe(false);
  } finally {
    dispose();
  }
});
