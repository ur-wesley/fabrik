import type { AlertDescriptor, AlertDispatchDeps } from './alert-types';

const MAX_SEEN_KEYS = 200;

export function recordDedupeKey(seen: Set<string>, key: string): boolean {
  if (key === '') {
    return true;
  }
  if (seen.has(key)) {
    return false;
  }
  if (seen.size >= MAX_SEEN_KEYS) {
    const first = seen.values().next();
    if (!first.done) {
      seen.delete(first.value);
    }
  }
  seen.add(key);
  return true;
}

export function dispatchAlert(
  descriptor: AlertDescriptor | null,
  deps: AlertDispatchDeps,
): { readonly soundPlayed: boolean; readonly osSent: boolean } {
  if (descriptor === null) {
    return { soundPlayed: false, osSent: false };
  }
  if (deps.seenKeys !== undefined && !recordDedupeKey(deps.seenKeys, descriptor.dedupeKey)) {
    return { soundPlayed: false, osSent: false };
  }

  if (deps.recordInbox !== undefined) {
    const viewed = deps.isDescriptorViewed?.(descriptor) ?? false;
    deps.recordInbox(descriptor, viewed && descriptor.inboxKind === 'taskDone');
  }

  const prefs = deps.getPrefs();
  const eventCfg = prefs.events[descriptor.alertKind];
  const focused = deps.isWindowFocused();

  const soundAllowed =
    prefs.soundsEnabled &&
    eventCfg.sound &&
    eventCfg.preset !== 'none' &&
    (!prefs.onlyWhenUnfocusedSounds || !focused);

  const osAllowed =
    prefs.osNotificationsEnabled && eventCfg.os && (!prefs.onlyWhenUnfocusedOS || !focused);

  let soundPlayed = false;
  if (soundAllowed) {
    soundPlayed = deps.playSound(eventCfg.preset, prefs.volume, {
      cooldownKey: descriptor.alertKind,
    });
  }

  if (osAllowed) {
    deps.notifyOS({
      id: descriptor.id,
      title: descriptor.title,
      subtitle: descriptor.subtitle,
      body: descriptor.body,
      thread_id: descriptor.threadId,
      screen: descriptor.screen,
      source: descriptor.source,
      repo_path: descriptor.repoPath,
      board_id: descriptor.boardId,
      session_id: descriptor.sessionId,
      job_id: descriptor.jobId,
      run_id: descriptor.runId,
      flow_slug: descriptor.flowSlug,
      terminal_session_id: descriptor.terminalSessionId,
      dedupe_key: descriptor.dedupeKey,
      silent: soundPlayed,
    });
  }

  return { soundPlayed, osSent: osAllowed };
}

export function defaultIsWindowFocused(): boolean {
  if (typeof document === 'undefined') {
    return true;
  }
  return document.visibilityState === 'visible' && document.hasFocus();
}
