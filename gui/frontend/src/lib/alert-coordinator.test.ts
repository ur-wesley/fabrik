import { describe, expect, test } from 'bun:test';
import { defaultNotificationPrefs, type NotificationPrefs } from '../stores/notification-prefs';
import type { TerminalSessionInfo } from '../types/terminal';
import type { DesktopNotificationPayload } from './api';
import {
  classifyChatDoneAlert,
  classifyChatErrorAlert,
  classifyChatPatchAlert,
  classifyFlowNotifyAlert,
  classifyFlowStepAlert,
  classifyFlowUpdatedAlert,
  classifyQueueUpdateAlert,
  classifyTerminalTransitionAlert,
  dispatchAlert,
  resolveChatPatchResolveKey,
  type AlertDescriptor,
  type AlertDispatchDeps,
} from './alert-coordinator';

describe('alert-coordinator classifiers', () => {
  test('classifies pending question and permission patches as inputRequired', () => {
    const qAlert = classifyChatPatchAlert({
      session_id: 'sess-1',
      index: 1,
      event: {
        kind: 'question',
        status: 'pending',
        question: { id: 'q-9', title: 'Which branch?', fields: [] },
      },
    });
    expect(qAlert?.alertKind).toBe('inputRequired');
    expect(qAlert?.dedupeKey).toBe('question:q-9');
    expect(qAlert?.body).toBe('Which branch?');

    const pAlert = classifyChatPatchAlert({
      session_id: 'sess-1',
      index: 2,
      event: {
        kind: 'permission',
        status: 'pending',
        permission: { id: 'perm-3', action: 'bash', message: 'Run tests?' },
      },
    });
    expect(pAlert?.alertKind).toBe('inputRequired');
    expect(pAlert?.dedupeKey).toBe('permission:perm-3');

    const ignored = classifyChatPatchAlert({
      session_id: 'sess-1',
      index: 3,
      event: { kind: 'question', status: 'replied', task_id: 'q-9' },
    });
    expect(ignored).toBeNull();
  });

  test('classifies chat done, chat error, and terminal queue events', () => {
    const done = classifyChatDoneAlert({
      session_id: 'sess-2',
      replies: ['   ', 'Implemented the endpoint and verified tests.'],
    });
    expect(done.alertKind).toBe('chatReady');
    expect(done.body).toBe('Implemented the endpoint and verified tests.');

    const err = classifyChatErrorAlert({ session_id: 'sess-2', error: 'timeout' });
    expect(err.alertKind).toBe('errorAlert');

    expect(
      classifyQueueUpdateAlert({
        board_id: 'b-1',
        job_id: 'j-1',
        event: 'running',
        status: 'running',
      }),
    ).toBeNull();

    const jobDone = classifyQueueUpdateAlert({
      board_id: 'b-1',
      job_id: 'j-1',
      event: 'done',
      status: 'done',
      message: 'Build passed',
    });
    expect(jobDone?.alertKind).toBe('jobReady');
    expect(jobDone?.screen).toBe('tracker');

    const jobFailed = classifyQueueUpdateAlert({
      board_id: 'b-1',
      job_id: 'j-2',
      event: 'failed',
      status: 'failed',
    });
    expect(jobFailed?.alertKind).toBe('errorAlert');
  });
});

function makeDeps(
  overrides: Partial<NotificationPrefs> = {},
  focused = true,
): {
  readonly deps: AlertDispatchDeps;
  readonly sounds: string[];
  readonly osCalls: DesktopNotificationPayload[];
} {
  const prefs: NotificationPrefs = { ...defaultNotificationPrefs(), ...overrides };
  const sounds: string[] = [];
  const osCalls: DesktopNotificationPayload[] = [];
  return {
    sounds,
    osCalls,
    deps: {
      getPrefs: () => prefs,
      isWindowFocused: () => focused,
      seenKeys: new Set<string>(),
      playSound(preset) {
        sounds.push(preset);
        return true;
      },
      notifyOS(payload) {
        osCalls.push(payload);
      },
    },
  };
}

describe('dispatchAlert', () => {
  test('plays calm sound when focused and skips OS notification when onlyWhenUnfocusedOS is true', () => {
    const { deps, sounds, osCalls } = makeDeps({}, true);
    const alert = classifyChatDoneAlert({ session_id: 's-1', replies: ['Done'] });
    const res = dispatchAlert(alert, deps);

    expect(res).toEqual({ soundPlayed: true, osSent: false });
    expect(sounds).toEqual(['soft-chime']);
    expect(osCalls.length).toBe(0);
  });

  test('sends silent OS notification when unfocused and sound also played, forwarding deep-link fields', () => {
    const { deps, sounds, osCalls } = makeDeps({}, false);
    const alert = classifyChatDoneAlert({
      session_id: 's-1',
      board_id: 'cb-1',
      repo_path: 'C:\\Arbeit\\fabrik',
      replies: ['Done'],
    });
    const res = dispatchAlert(alert, deps);

    expect(res).toEqual({ soundPlayed: true, osSent: true });
    expect(sounds).toEqual(['soft-chime']);
    expect(osCalls[0]?.silent).toBe(true);
    expect(osCalls[0]?.screen).toBe('chats');
    expect(osCalls[0]?.source).toBe('chat');
    expect(osCalls[0]?.repo_path).toBe('C:\\Arbeit\\fabrik');
    expect(osCalls[0]?.board_id).toBe('cb-1');
    expect(osCalls[0]?.session_id).toBe('s-1');
  });

  test('classifies connector.notify flow-notify payloads for info and error levels', () => {
    const okNotify = classifyFlowNotifyAlert({
      run_id: 'run-77',
      node_id: 'n_notify',
      title: 'CI Passed',
      message: 'All checks passed cleanly.',
      level: 'info',
      repo_path: 'C:\\Arbeit\\fabrik',
    });
    expect(okNotify?.alertKind).toBe('jobReady');
    expect(okNotify?.inboxKind).toBe('taskDone');
    expect(okNotify?.source).toBe('flow');
    expect(okNotify?.screen).toBe('flows');
    expect(okNotify?.dedupeKey).toBe('flow-notify:run-77:n_notify');

    const errNotify = classifyFlowNotifyAlert(
      {
        run_id: 'run-78',
        node_id: 'n_fail',
        title: 'CI Failed',
        message: 'Tests failed.',
        level: 'error',
      },
      'C:\\Arbeit\\beta',
    );
    expect(errNotify?.alertKind).toBe('errorAlert');
    expect(errNotify?.inboxKind).toBe('error');
    expect(errNotify?.repoPath).toBe('C:\\Arbeit\\beta');
  });

  test('deduplicates repeated events sharing dedupeKey', () => {
    const { deps, sounds } = makeDeps({}, true);
    const alert = classifyQueueUpdateAlert({
      board_id: 'b-1',
      job_id: 'j-9',
      event: 'done',
      status: 'done',
    });
    expect(dispatchAlert(alert, deps).soundPlayed).toBe(true);
    expect(dispatchAlert(alert, deps).soundPlayed).toBe(false);
    expect(sounds.length).toBe(1);
  });

  test('respects onlyWhenUnfocusedSounds when window is focused', () => {
    const { deps, sounds } = makeDeps({ onlyWhenUnfocusedSounds: true }, true);
    const alert = classifyChatDoneAlert({ session_id: 's-1', replies: ['Done'] });
    expect(dispatchAlert(alert, deps)).toEqual({ soundPlayed: false, osSent: false });
    expect(sounds.length).toBe(0);
  });

  test('classifies flow updates, flow waiting steps, and terminal task transitions', () => {
    const flowWait = classifyFlowUpdatedAlert({
      id: 'run-1',
      status: 'waiting_human',
      slug: 'feature-build',
      title: 'Feature Build',
      repo_path: 'C:\\Arbeit\\fabrik',
      node_id: 'gate-1',
    });
    expect(flowWait?.inboxKind).toBe('inputRequired');
    expect(flowWait?.screen).toBe('flows');
    expect(flowWait?.dedupeKey).toBe('flow:run-1:waiting_human');

    const stepWait = classifyFlowStepAlert({
      run_id: 'run-1',
      repo_path: 'C:\\Arbeit\\fabrik',
      node_id: 'gate-1',
      node_kind: 'human.cta',
      status: 'waiting_human',
      title: 'Approve build',
    });
    expect(stepWait?.dedupeKey).toBe('flow:run-1:waiting_human');
    expect(stepWait?.repoPath).toBe('C:\\Arbeit\\fabrik');

    const stepWaitFallback = classifyFlowStepAlert(
      {
        run_id: 'run-1',
        node_id: 'gate-1',
        node_kind: 'human.cta',
        status: 'waiting_human',
        title: 'Approve build',
      },
      'C:\\Arbeit\\beta',
    );
    expect(stepWaitFallback?.repoPath).toBe('C:\\Arbeit\\beta');

    const flowPassed = classifyFlowUpdatedAlert({ id: 'run-1', status: 'passed', title: 'Build' });
    expect(flowPassed?.inboxKind).toBe('taskDone');

    const prevTerm: TerminalSessionInfo = {
      id: 'term-1',
      repo_path: 'C:\\Arbeit\\fabrik',
      shell_id: 'pwsh',
      shell_label: 'PowerShell',
      title: 'pwsh',
      pid: 123,
      cols: 80,
      rows: 24,
      status: 'running',
      running_task: true,
      active_command: 'go test ./...',
      task_started_at: '',
      created_at: '',
    };
    const nextDone: TerminalSessionInfo = {
      ...prevTerm,
      running_task: false,
      active_command: '',
      exit_code: 0,
    };
    const termDone = classifyTerminalTransitionAlert(prevTerm, nextDone);
    expect(termDone?.source).toBe('terminal');
    expect(termDone?.inboxKind).toBe('taskDone');
    expect(termDone?.title).toBe('go test ./...');

    const termErr = classifyTerminalTransitionAlert(prevTerm, {
      ...nextDone,
      exit_code: 2,
    });
    expect(termErr?.inboxKind).toBe('error');
    expect(termErr?.body).toContain('code 2');

    // Non-transition updates do not fire terminal notifications.
    expect(classifyTerminalTransitionAlert(undefined, nextDone)).toBeNull();
    expect(classifyTerminalTransitionAlert(nextDone, nextDone)).toBeNull();
  });

  test('resolves prompt dedupe keys on non-pending patches and marks viewed taskDone read', () => {
    expect(
      resolveChatPatchResolveKey({
        session_id: 's-1',
        index: 4,
        event: { kind: 'question', status: 'replied', task_id: 'q-9' },
      }),
    ).toBe('question:q-9');

    const recorded: { readonly descriptor: AlertDescriptor; readonly markRead: boolean }[] = [];
    const { deps } = makeDeps({}, true);
    const alert = classifyChatDoneAlert({ session_id: 's-1', replies: ['Done'] });
    dispatchAlert(alert, {
      ...deps,
      isDescriptorViewed: () => true,
      recordInbox: (descriptor, markRead) => recorded.push({ descriptor, markRead }),
    });
    expect(recorded.length).toBe(1);
    expect(recorded[0]?.markRead).toBe(true);
  });
});
