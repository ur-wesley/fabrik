import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { api } from './index';
import { setActiveEnvForTest } from './env-runtime';
import { EnvironmentService } from './services.gen';

let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;

beforeEach(() => {
  invoke = spyOn(EnvironmentService, 'Invoke');
});

afterEach(() => {
  invoke.mockRestore();
  setActiveEnvForTest('local');
});

describe('file viewer API routes through FilesService', () => {
  it('readRepoFile on a remote calls FilesService.ReadRepoFile', async () => {
    setActiveEnvForTest('remote-1');
    invoke.mockImplementation(
      () =>
        Promise.resolve(
          JSON.stringify({ path: 'src/main.go', content: 'package main', exists: true }),
        ) as never,
    );

    const res = await api.readRepoFile('/srv/repo', 'src/main.go');

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'FilesService.ReadRepoFile',
      JSON.stringify(['/srv/repo', 'src/main.go']),
    );
    expect(res.isOk() ? res.value.content : '').toBe('package main');
  });

  it('existingRepoFiles on a remote calls FilesService.ExistingRepoFiles', async () => {
    setActiveEnvForTest('remote-1');
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify(['a.go'])) as never);

    const res = await api.existingRepoFiles('/srv/repo', ['a.go', 'b.go']);

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'FilesService.ExistingRepoFiles',
      JSON.stringify(['/srv/repo', ['a.go', 'b.go']]),
    );
    expect(res.isOk() ? res.value : null).toEqual(['a.go']);
  });
});
