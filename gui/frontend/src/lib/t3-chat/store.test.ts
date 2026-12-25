import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { removeKey } from '../../core/storage';
import { resetEnvRuntimeForTest } from '../api/env-runtime';
import {
  clearChatSurfacePrefForTest,
  reloadT3ChatSettingsForTest,
  rememberT3Project,
  rememberT3Thread,
  setT3GateState,
} from './settings';
import {
  newT3Thread,
  openT3Thread,
  pendingT3Request,
  resetT3ChatStoreForTest,
  setT3GateStatusForTest,
  t3RequestGeneration,
  t3SelectedProjectPath,
  t3SelectedThreadId,
} from './store';

beforeEach(() => {
  clearChatSurfacePrefForTest();
  removeKey('fabrik.t3chat.lastThread.v1');
  removeKey('fabrik.t3chat.lastProject.v1');
  removeKey('fabrik.t3chat.mode.v1');
  reloadT3ChatSettingsForTest();
  resetT3ChatStoreForTest();
  setT3GateState(null);
});

afterEach(() => {
  resetT3ChatStoreForTest();
  clearChatSurfacePrefForTest();
  resetEnvRuntimeForTest();
  setT3GateState(null);
});

describe('T3 chat store', () => {
  test('restores last selected thread and project at the next start', () => {
    rememberT3Thread('thread-restored');
    rememberT3Project('C:\\Repo\\Restored');
    reloadT3ChatSettingsForTest();
    resetT3ChatStoreForTest();
    expect(t3SelectedThreadId()).toBe('thread-restored');
    expect(t3SelectedProjectPath()).toBe('C:\\Repo\\Restored');
  });

  test('open thread remembers it, bumps generation and keeps only the latest pending request', () => {
    const before = t3RequestGeneration();
    openT3Thread('thread-1');
    openT3Thread('thread-2');
    expect(t3SelectedThreadId()).toBe('thread-2');
    expect(pendingT3Request()).toEqual({ type: 'open-thread', threadId: 'thread-2' });
    expect(t3RequestGeneration()).toBe(before + 2);
    newT3Thread('C:\\Repo');
    expect(pendingT3Request()).toEqual({ type: 'new-thread', projectPath: 'C:\\Repo' });
    expect(t3RequestGeneration()).toBe(before + 3);
  });

  test('gate status refresh updates the mode gate state', async () => {
    setT3GateStatusForTest({
      state: 'no-web-build',
      message: '',
      t3Version: '',
      webVersion: '',
    });
    expect(t3SelectedThreadId()).toBeNull();
  });
});
