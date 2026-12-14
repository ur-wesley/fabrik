import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type { CreateWorkspaceProjectResult } from '../../types/workspace';
import { invokeRemote } from './env-runtime';
import { callResult } from './runtime';

// ServerInfoService exists only on a remote server, so it is not in the Wails bindings and the
// types are written by hand. Callers use it only while a remote environment is active.
export interface ServerInfo {
  readonly hostname: string;
  readonly os: string;
  readonly arch: string;
  readonly app_version: string;
  readonly roots: readonly string[];
  readonly terminal: boolean;
  /** True when the server runs inside the sandbox container. */
  readonly sandbox?: boolean;
  /** Sandbox profile name, when the container sets FABRIK_SANDBOX_PROFILE. */
  readonly sandbox_profile?: string;
  /** Dev/test tools found on the server's PATH. */
  readonly tools?: readonly string[];
}

export function getServerInfo(): ResultAsync<ServerInfo, Error> {
  return callResult<ServerInfo>(
    () => invokeRemote<ServerInfo>('ServerInfoService.Info', []),
    'ServerInfoService.Info',
  );
}

export function cloneRepo(
  url: string,
  parentDir: string,
  name: string,
): ResultAsync<string, Error> {
  return callResult<string>(
    () => invokeRemote<string>('ServerInfoService.CloneRepo', [url, parentDir, name]),
    'ServerInfoService.CloneRepo',
  );
}

// oxlint-disable-next-line eslint/max-params -- positional arguments mirror the ServerInfoService.CreateProject RPC
export function createServerProject(
  name: string,
  parentDir: string,
  title: string,
  gitInit: boolean,
  fabrikInit: boolean,
): ResultAsync<CreateWorkspaceProjectResult, Error> {
  return callResult<CreateWorkspaceProjectResult>(
    () =>
      invokeRemote<CreateWorkspaceProjectResult>('ServerInfoService.CreateProject', [
        name,
        parentDir,
        title,
        gitInit,
        fabrikInit,
      ]),
    'ServerInfoService.CreateProject',
  );
}

export interface ServerDirEntry {
  readonly path: string;
  readonly name: string;
  readonly is_git_repo: boolean;
}

// base is the folder whose children were listed, or "" when the shared folders were listed.
export interface ServerDirSuggestions {
  readonly base: string;
  readonly entries: readonly ServerDirEntry[];
}

// suggestServerDirectories lists folders under the server's shared folders for a typed absolute
// path. The server refuses relative and "~" inputs with an error message that is shown as-is.
export function suggestServerDirectories(
  input: string,
  limit = 20,
): ResultAsync<ServerDirSuggestions, Error> {
  return callResult<ServerDirSuggestions>(
    () =>
      invokeRemote<ServerDirSuggestions>('ServerInfoService.SuggestDirectories', [input, limit]),
    'ServerInfoService.SuggestDirectories',
  );
}

// current_dir is empty when the shared folders themselves are listed; parent_dir is empty when
// browsing cannot go up (the shared roots or the folder above them).
export interface ServerDirBrowseResult {
  readonly current_dir: string;
  readonly parent_dir: string;
  readonly roots: readonly string[];
  readonly entries: readonly ServerDirEntry[];
}

// browseServerDirectories lists the folders inside one shared folder. The server confines every
// listed folder to its roots and refuses paths outside them.
export function browseServerDirectories(
  dir = '',
  showHidden = false,
): ResultAsync<ServerDirBrowseResult, Error> {
  return callResult<ServerDirBrowseResult>(
    () =>
      invokeRemote<ServerDirBrowseResult>('ServerInfoService.BrowseDirectories', [dir, showHidden]),
    'ServerInfoService.BrowseDirectories',
  );
}
