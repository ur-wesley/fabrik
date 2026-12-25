import type {
  ChatGateStatus,
  T3Project,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ChatGateService } from '../api/services.gen';
import { isPlainRecord } from '../record-utils';
import { isChatGateState, type ChatGateState } from './settings';

export type { ChatGateStatus, T3Project };

export interface ChatGateStatusView {
  readonly state: ChatGateState;
  readonly message: string;
  readonly t3Version: string;
  readonly webVersion: string;
  /** The web build folder Go uses right now. */
  readonly webDir?: string;
}

export interface T3ProjectView {
  readonly id: string;
  readonly title: string;
  readonly path: string;
}

function asRecord(value: unknown): Readonly<Record<string, unknown>> | null {
  return isPlainRecord(value) ? value : null;
}

function textField(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

export function toChatGateStatusView(
  raw: ChatGateStatus | null | undefined,
): ChatGateStatusView | null {
  const record = asRecord(raw);
  if (record === null) {
    return null;
  }
  const state = textField(record['state']).trim();
  return {
    state: isChatGateState(state) ? state : 'error',
    message: textField(record['message']).trim(),
    t3Version: textField(record['t3Version'] ?? record['t3_version']).trim(),
    webVersion: textField(record['webVersion'] ?? record['web_version']).trim(),
    webDir: textField(record['webDir']).trim(),
  };
}

export function toT3ProjectView(raw: unknown): T3ProjectView | null {
  const record = asRecord(raw);
  if (record === null) {
    return null;
  }
  const path = textField(record['path']).trim();
  if (path === '') {
    return null;
  }
  return {
    id: textField(record['id']).trim(),
    title: textField(record['title']).trim(),
    path,
  };
}

/**
 * Thin testable seam over the desktop-only ChatGateService. FrameURL values carry
 * a one-time login token: never log, render or persist the returned string.
 */
export const chatGateApi = {
  async status(): Promise<ChatGateStatusView | null> {
    try {
      return toChatGateStatusView(await ChatGateService.Status());
    } catch {
      return null;
    }
  },

  /** Saves the web build folder in settings.toml; false when it could not be saved. */
  async setWebDir(dir: string): Promise<boolean> {
    try {
      await ChatGateService.SetWebDir(dir.trim());
      return true;
    } catch {
      return false;
    }
  },

  async frameURL(): Promise<string | null> {
    try {
      const url = await ChatGateService.FrameURL();
      return typeof url === 'string' && url.trim() !== '' ? url : null;
    } catch {
      return null;
    }
  },

  async t3Projects(): Promise<readonly T3ProjectView[]> {
    try {
      const raw = await ChatGateService.T3Projects();
      if (!Array.isArray(raw)) {
        return [];
      }
      const out: T3ProjectView[] = [];
      for (const entry of raw) {
        const project = toT3ProjectView(entry);
        if (project !== null) {
          out.push(project);
        }
      }
      return out;
    } catch {
      return [];
    }
  },

  async ensureT3Project(path: string): Promise<T3ProjectView | null> {
    try {
      return toT3ProjectView(await ChatGateService.EnsureT3Project(path));
    } catch {
      return null;
    }
  },
};
