import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { setActiveEnvForTest } from './env-runtime';
import { EnvironmentService } from './services.gen';
import {
  browseServerDirectories,
  cloneRepo,
  createServerProject,
  getServerInfo,
  suggestServerDirectories,
} from './server-info';

let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;

beforeEach(() => {
  setActiveEnvForTest('remote-1');
  invoke = spyOn(EnvironmentService, 'Invoke');
});

afterEach(() => {
  invoke.mockRestore();
  setActiveEnvForTest('local');
});

describe('server-info API', () => {
  it('getServerInfo calls ServerInfoService.Info on the active remote', async () => {
    const info = {
      hostname: 'box',
      os: 'linux',
      arch: 'amd64',
      app_version: '1.2.3',
      roots: ['/home/u/fabrik-projects'],
      terminal: true,
    };
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify(info)) as never);

    const res = await getServerInfo();

    expect(invoke).toHaveBeenCalledWith('remote-1', 'ServerInfoService.Info', '[]');
    expect(res.isOk()).toBe(true);
    expect(res.isOk() ? res.value : null).toEqual(info);
  });

  it('cloneRepo calls ServerInfoService.CloneRepo with url, parent and name', async () => {
    invoke.mockImplementation(
      () => Promise.resolve(JSON.stringify('/home/u/fabrik-projects/repo')) as never,
    );

    const res = await cloneRepo(
      'https://example.com/org/repo.git',
      '/home/u/fabrik-projects',
      'repo',
    );

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CloneRepo',
      JSON.stringify(['https://example.com/org/repo.git', '/home/u/fabrik-projects', 'repo']),
    );
    expect(res.isOk() ? res.value : null).toBe('/home/u/fabrik-projects/repo');
  });

  it('cloneRepo surfaces the server error message', async () => {
    invoke.mockImplementation(() => Promise.reject(new Error('clone failed: boom')) as never);

    const res = await cloneRepo('https://example.com/r.git', '/x', 'r');

    expect(res.isErr()).toBe(true);
    expect(res.isErr() ? res.error.message : '').toContain('clone failed: boom');
  });

  it('createServerProject calls ServerInfoService.CreateProject with all project options', async () => {
    const created = {
      path: '/home/u/fabrik-projects/widgets',
      title: 'Widgets',
      project_id: 'cp-1',
      board_id: 'cb-1',
      git_initialized: true,
      fabrik_initialized: true,
      warnings: ['git identity not set'],
    };
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify(created)) as never);

    const res = await createServerProject(
      'widgets',
      '/home/u/fabrik-projects',
      'Widgets',
      true,
      true,
    );

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CreateProject',
      JSON.stringify(['widgets', '/home/u/fabrik-projects', 'Widgets', true, true]),
    );
    expect(res.isOk()).toBe(true);
    expect(res.isOk() ? res.value : null).toEqual(created);
  });

  it('createServerProject passes false booleans for disabled initializers', async () => {
    invoke.mockImplementation(
      () =>
        Promise.resolve(
          JSON.stringify({
            path: '/srv/plain',
            title: 'plain',
            project_id: 'cp-2',
            board_id: 'cb-2',
            git_initialized: false,
            fabrik_initialized: false,
          }),
        ) as never,
    );

    await createServerProject('plain', '/srv', 'plain', false, false);

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CreateProject',
      JSON.stringify(['plain', '/srv', 'plain', false, false]),
    );
  });

  it('createServerProject surfaces the server error message', async () => {
    invoke.mockImplementation(
      () =>
        Promise.reject(new Error('create project: parent folder: outside shared roots')) as never,
    );

    const res = await createServerProject('widgets', '/etc', 'Widgets', true, true);

    expect(res.isErr()).toBe(true);
    expect(res.isErr() ? res.error.message : '').toContain('outside shared roots');
  });
});

describe('suggestServerDirectories', () => {
  it('calls ServerInfoService.SuggestDirectories with input and limit, default 20', async () => {
    const suggestions = {
      base: '/srv/projects',
      entries: [{ path: '/srv/projects/proj-a', name: 'proj-a', is_git_repo: true }],
    };
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify(suggestions)) as never);

    const res = await suggestServerDirectories('/srv/projects/proj');

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.SuggestDirectories',
      JSON.stringify(['/srv/projects/proj', 20]),
    );
    expect(res.isOk() ? res.value : null).toEqual(suggestions);
  });

  it('passes an explicit limit through', async () => {
    invoke.mockImplementation(
      () => Promise.resolve(JSON.stringify({ base: '', entries: [] })) as never,
    );

    await suggestServerDirectories('/srv/projects/', 25);

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.SuggestDirectories',
      JSON.stringify(['/srv/projects/', 25]),
    );
  });

  it('surfaces the server error text', async () => {
    invoke.mockImplementation(
      () => Promise.reject(new Error('enter an absolute path inside a shared folder')) as never,
    );

    const res = await suggestServerDirectories('projects');

    expect(res.isErr() ? res.error.message : '').toContain('enter an absolute path');
  });
});

describe('browseServerDirectories', () => {
  const listing = {
    current_dir: '/srv/projects',
    parent_dir: '',
    roots: ['/srv/projects'],
    entries: [{ path: '/srv/projects/proj-a', name: 'proj-a', is_git_repo: true }],
  };

  it('calls ServerInfoService.BrowseDirectories with dir and showHidden', async () => {
    invoke.mockImplementation(() => Promise.resolve(JSON.stringify(listing)) as never);

    const res = await browseServerDirectories('/srv/projects', true);

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.BrowseDirectories',
      JSON.stringify(['/srv/projects', true]),
    );
    expect(res.isOk() ? res.value : null).toEqual(listing);
  });

  it('defaults to the shared roots with an empty dir and hidden folders off', async () => {
    invoke.mockImplementation(
      () =>
        Promise.resolve(
          JSON.stringify({ current_dir: '', parent_dir: '', roots: [], entries: [] }),
        ) as never,
    );

    await browseServerDirectories();

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.BrowseDirectories',
      JSON.stringify(['', false]),
    );
  });

  it('surfaces the server error text', async () => {
    invoke.mockImplementation(
      () => Promise.reject(new Error('browse: not a directory: /srv/x')) as never,
    );

    const res = await browseServerDirectories('/srv/x');

    expect(res.isErr() ? res.error.message : '').toContain('browse: not a directory');
  });
});
