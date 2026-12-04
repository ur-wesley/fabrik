import { mock, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import type {
  EnvironmentView,
  ShareState,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  initActiveEnv,
  resetEnvRuntimeForTest as resetEnvRuntime,
} from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';

/** A Wails-style call promise that resolves immediately with `value`. */
export function resolvedCall<T>(value: T): CancellablePromise<T> {
  const result = CancellablePromise.withResolvers<T>();
  result.resolve(value);
  return result.promise;
}

/** A Wails-style call promise that rejects immediately with `error`. */
export function rejectedCall<T>(error: Error): CancellablePromise<T> {
  const result = CancellablePromise.withResolvers<T>();
  result.reject(error);
  return result.promise;
}

export function envView(
  overrides: Partial<EnvironmentView> & Pick<EnvironmentView, 'id'>,
): EnvironmentView {
  return {
    name: overrides.id,
    url: '',
    fingerprint: '',
    status: 'connected',
    status_detail: '',
    server_version: '',
    active: false,
    local: false,
    ...overrides,
  };
}

export function localEnvView(overrides: Partial<EnvironmentView> = {}): EnvironmentView {
  return envView({
    id: 'local',
    name: 'This machine',
    local: true,
    status: 'connected',
    ...overrides,
  });
}

export function shareStateView(overrides: Partial<ShareState> = {}): ShareState {
  return {
    enabled: false,
    running: false,
    addr: '',
    url: '',
    fingerprint: '',
    error: '',
    roots: [],
    terminal: false,
    port_forward: false,
    suggested_addrs: ['192.168.1.20:7443'],
    discovery: true,
    discovery_active: false,
    connected: [],
    ...overrides,
  };
}

/**
 * Makes the env runtime report `id` as the active environment. Marks the page as running under
 * Wails so initActiveEnv asks the (spied) EnvironmentService.Active binding.
 */
export async function makeRemoteActive(id: string): Promise<void> {
  Reflect.set(window, '_wails', { environment: {} });
  spyOn(EnvironmentService, 'Active').mockImplementation(() => resolvedCall(id));
  await initActiveEnv({ attemptTimeoutMs: 100 });
}

/**
 * Leaves the local runtime with the active environment unconfirmed: Active never answers within
 * the tiny budget, so initActiveEnv falls back to This machine and marks the choice uncertain.
 */
export async function makeActiveUncertain(): Promise<void> {
  mock.restore();
  Reflect.set(window, '_wails', { environment: {} });
  spyOn(EnvironmentService, 'Active').mockImplementation(
    () => CancellablePromise.withResolvers<string>().promise,
  );
  const warn = spyOn(console, 'warn').mockImplementation(() => undefined);
  try {
    await initActiveEnv({ attemptTimeoutMs: 1, attempts: 1, budgetMs: 100 });
  } finally {
    warn.mockRestore();
  }
}

/** Restores the local runtime and every spy created through this helper module. */
export async function resetEnvRuntimeForTest(): Promise<void> {
  mock.restore();
  Reflect.deleteProperty(window, '_wails');
  resetEnvRuntime();
}
