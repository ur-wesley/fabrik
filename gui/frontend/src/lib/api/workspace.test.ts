import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { setActiveEnvForTest } from './env-runtime';
import { WorkspaceService } from './services.gen';
import { workspaceApi } from './workspace';

let defaultDirSpy: ReturnType<typeof spyOn<typeof WorkspaceService, 'DefaultProjectsDir'>>;

beforeEach(() => {
  setActiveEnvForTest('local');
  defaultDirSpy = spyOn(WorkspaceService, 'DefaultProjectsDir');
});

afterEach(() => {
  defaultDirSpy.mockRestore();
  setActiveEnvForTest('local');
});

describe('workspaceApi.defaultProjectsDir', () => {
  it('returns the trimmed real default directory', async () => {
    defaultDirSpy.mockImplementation(() => Promise.resolve('  /home/me/projects  ') as never);

    expect(await workspaceApi.defaultProjectsDir()).toBe('/home/me/projects');
  });

  it('returns an empty string when the real backend reports no directory', async () => {
    defaultDirSpy.mockImplementation(() => Promise.resolve('   ') as never);

    expect(await workspaceApi.defaultProjectsDir()).toBe('');
  });

  it('returns an empty string when the real backend fails instead of using the mock fallback', async () => {
    const err = new Error('DefaultProjectsDir failed (500)');
    err.name = 'RuntimeError';
    defaultDirSpy.mockImplementation(() => Promise.reject(err) as never);

    expect(await workspaceApi.defaultProjectsDir()).toBe('');
  });

  it('returns an empty string on a remote machine without calling the local binding', async () => {
    setActiveEnvForTest('remote-1');

    expect(await workspaceApi.defaultProjectsDir()).toBe('');
    expect(defaultDirSpy).not.toHaveBeenCalled();
  });
});
