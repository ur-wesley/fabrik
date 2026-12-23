import { describe, expect, it, spyOn } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { ThreadWorktreeStatus } from '../../types/canvas';
import type { ChatAttachment } from './chat-attachments';
import type { FollowUpBehavior } from '../../stores/composer-prefs';
import { BUILD_FLOW_ACTION_NAMES } from './build-flow/build-flow-actions';
import {
  SLASH_AGENT,
  SLASH_BUILD_FLOW,
  SLASH_COMMANDS,
  buildFlowSlashIdFromDraft,
  completeSlashDraft,
  slashArgument,
  slashMenuQuery,
  slashSubmitDecision,
  useComposerController,
} from './use-composer-controller';

describe('build-flow slash commands', () => {
  it('maps every build-flow slash id to a registered slash command', () => {
    const ids = new Set(SLASH_COMMANDS.map((cmd) => cmd.id));
    for (const id of Object.keys(SLASH_BUILD_FLOW)) {
      expect(ids.has(id)).toBe(true);
    }
  });

  it('maps every build-flow slash id to a known build-flow action name', () => {
    const names: readonly string[] = BUILD_FLOW_ACTION_NAMES;
    for (const name of Object.values(SLASH_BUILD_FLOW)) {
      expect(names.includes(name)).toBe(true);
    }
  });

  it('recognises only exact /<id> drafts for build-flow commands', () => {
    expect(buildFlowSlashIdFromDraft('/ship')).toBe('ship');
    expect(buildFlowSlashIdFromDraft('  /ship  ')).toBe('ship');
    expect(buildFlowSlashIdFromDraft('/ship now')).toBeNull();
    expect(buildFlowSlashIdFromDraft('/discuss topic')).toBeNull();
    expect(buildFlowSlashIdFromDraft('build')).toBeNull();
    expect(buildFlowSlashIdFromDraft('/constructor')).toBeNull();
  });

  it('keeps the slash menu open only while the command token is typed', () => {
    expect(slashMenuQuery('/')).toBe('');
    expect(slashMenuQuery('/pl')).toBe('pl');
    expect(slashMenuQuery('/PLAN')).toBe('plan');
    expect(slashMenuQuery('/plan ')).toBeNull();
    expect(slashMenuQuery('/plan dark mode')).toBeNull();
    expect(slashMenuQuery('hello')).toBeNull();
  });

  it('completes a picked command instead of running it', () => {
    expect(completeSlashDraft('plan', '/pl')).toBe('/plan ');
    expect(completeSlashDraft('plan', '/plan')).toBe('/plan ');
    expect(completeSlashDraft('build', '')).toBe('/build ');
    expect(completeSlashDraft('discuss', 'auth flow')).toBe('/discuss auth flow');
    // The completed draft closes the menu, so the next Enter submits.
    expect(slashMenuQuery(completeSlashDraft('plan', '/plan'))).toBeNull();
  });

  it('runs a bare build-flow command in the app, handing over to its agent', () => {
    expect(slashSubmitDecision('/ship')).toEqual({ kind: 'flow', id: 'ship', agent: 'build' });
    expect(slashSubmitDecision('/plan ')).toEqual({
      kind: 'agent',
      id: 'plan',
      agent: 'architect',
      message: null,
    });
    expect(slashSubmitDecision('  /verify  ')).toEqual({
      kind: 'agent',
      id: 'verify',
      agent: 'build',
      message: 'Run the project test, lint, and build gates, report results and any failures.',
    });
    expect(slashSubmitDecision('/canvas')).toEqual({ kind: 'local', id: 'canvas' });
  });

  it('hands an agent command with text to its agent and sends the text', () => {
    expect(slashSubmitDecision('/plan dark mode toggle')).toEqual({
      kind: 'agent',
      id: 'plan',
      agent: 'architect',
      message: '/plan dark mode toggle',
    });
    expect(slashSubmitDecision('/discuss caching trade-offs')).toEqual({
      kind: 'agent',
      id: 'discuss',
      agent: 'discuss',
      message: '/discuss caching trade-offs',
    });
    expect(slashSubmitDecision('/idea offline mode')).toEqual({
      kind: 'agent',
      id: 'idea',
      agent: 'discuss',
      message: '/idea offline mode',
    });
    expect(slashSubmitDecision('/build do this')).toEqual({
      kind: 'agent',
      id: 'build',
      agent: 'build',
      message: '/build do this',
    });
  });

  it('switches agent only for bare agent commands', () => {
    expect(slashSubmitDecision('/discuss')).toEqual({
      kind: 'agent',
      id: 'discuss',
      agent: 'discuss',
      message: null,
    });
    expect(slashSubmitDecision('/canvas where is it')).toEqual({ kind: 'send' });
  });

  it('runs utility commands locally and sends everything else', () => {
    expect(slashSubmitDecision('/rename New title')).toEqual({ kind: 'local', id: 'rename' });
    expect(slashSubmitDecision('/tangent the api')).toEqual({ kind: 'local', id: 'tangent' });
    expect(slashSubmitDecision('/copy')).toEqual({ kind: 'local', id: 'copy' });
    expect(slashSubmitDecision('/canvas where is it')).toEqual({ kind: 'send' });
    expect(slashSubmitDecision('/unknown thing')).toEqual({ kind: 'send' });
    expect(slashSubmitDecision('hello there')).toEqual({ kind: 'send' });
  });

  it('gives every agent command a registered slash entry', () => {
    const ids = new Set(SLASH_COMMANDS.map((cmd) => cmd.id));
    for (const id of Object.keys(SLASH_AGENT)) {
      expect(ids.has(id)).toBe(true);
    }
  });

  it('extracts the text after the command token', () => {
    expect(slashArgument('/build')).toBe('');
    expect(slashArgument('  /verify  ')).toBe('');
    expect(slashArgument('/plan something extra')).toBe('something extra');
    expect(slashArgument('  hello  ')).toBe('hello');
  });
});

/**
 * Builds a controller over a real textarea. `|` in `marked` is the caret.
 * Returns the controller plus read-only probes for the draft and side effects.
 */
function harness(
  marked: string,
  options: {
    markdown?: boolean;
    forceSlash?: boolean;
    sending?: boolean;
    onRewind?: () => void;
    followUpBehavior?: FollowUpBehavior;
    canSteer?: boolean;
    attachments?: number;
    isEditingQueued?: boolean;
    onSteerNextQueued?: () => boolean;
    onEditLatestQueued?: () => boolean;
    sessionId?: string;
  } = {},
) {
  const caret = marked.indexOf('|');
  const initial = marked.replace('|', '');
  const el = document.createElement('textarea');
  document.body.appendChild(el);
  el.value = initial;
  el.setSelectionRange(caret, caret);
  const counts = {
    agent: 0,
    sent: 0,
    sentModes: [] as ('queue' | 'steer')[],
    rewind: 0,
    cancelled: 0,
    cancelledEdits: 0,
    savedEdits: [] as boolean[],
    compactions: [] as string[],
  };
  const attachments: readonly ChatAttachment[] = Array.from(
    { length: options.attachments ?? 0 },
    (_, index) => ({
      id: `a-${index}`,
      name: `file-${index}.txt`,
      mime_type: 'text/plain',
      size: 1,
      kind: 'file' as const,
    }),
  );
  const chatCommands: { readonly id: string; readonly arg: string }[] = [];
  let readDraft!: () => string;
  let ctrl!: ReturnType<typeof useComposerController>;
  const dispose = createRoot((d) => {
    const [draft, setDraft] = createSignal(initial);
    readDraft = draft;
    ctrl = useComposerController({
      boardId: () => 'b-1',
      repoPath: () => 'C:\repo',
      sessionId: () => options.sessionId ?? null,
      projectFiles: () => [],
      draft,
      onDraftChange: setDraft,
      agent: () => 'canvas',
      onAgentChange: () => {
        counts.agent += 1;
      },
      sending: () => options.sending ?? false,
      canSend: () => true,
      onSend: () => {
        counts.sent += 1;
      },
      onSendWithMode: (mode) => {
        counts.sent += 1;
        counts.sentModes.push(mode);
      },
      followUpBehavior: () => options.followUpBehavior ?? 'queue',
      canSteer: () => options.canSteer ?? true,
      isEditingQueued: () => options.isEditingQueued ?? false,
      onSaveQueuedEdit: (steerAfter) => {
        counts.savedEdits.push(steerAfter);
      },
      onCancelQueuedEdit: () => {
        counts.cancelledEdits += 1;
      },
      onSteerNextQueued: () => options.onSteerNextQueued?.() ?? false,
      onEditLatestQueued: () => options.onEditLatestQueued?.() ?? false,
      attachments: () => attachments,
      onCancel: () => {
        counts.cancelled += 1;
      },
      onChatCommand: (id, arg) => {
        chatCommands.push({ id, arg });
      },
      onSpinDiscuss: () => {},
      onCopyTranscript: () => {},
      onCommitRename: () => {},
      onRewind: () => {
        counts.rewind += 1;
        options.onRewind?.();
      },
      onCompact: (instructions) => {
        counts.compactions.push(instructions);
      },
      onAddAttachments: () => {},
      focusInput: () => {},
      textarea: () => el,
      markdownEnabled: () => options.markdown ?? true,
    });
    if (options.forceSlash === true) {
      ctrl.setForceSlash(true);
    }
    return d;
  });
  return {
    ctrl,
    counts,
    chatCommands,
    draft: () => readDraft(),
    el,
    dispose: () => {
      dispose();
      el.remove();
    },
  };
}

function keyEvent(
  key: string,
  init: {
    shiftKey?: boolean;
    isComposing?: boolean;
    ctrlKey?: boolean;
    metaKey?: boolean;
    altKey?: boolean;
  } = {},
): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key, cancelable: true, ...init });
  if (init.isComposing === true) {
    Object.defineProperty(event, 'isComposing', { value: true });
  }
  return event;
}

describe('smart list keys', () => {
  it('continues a list item on Shift+Enter', () => {
    const h = harness('- a|');
    try {
      const event = keyEvent('Enter', { shiftKey: true });
      h.ctrl.handleComposerKeyDown(event);
      expect(event.defaultPrevented).toBe(true);
      expect(h.draft()).toBe('- a\n- ');
      expect(h.el.value).toBe('- a\n- ');
      expect(h.counts.sent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('still submits on plain Enter over a list line', () => {
    const h = harness('- a|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(h.counts.sent).toBe(1);
      expect(h.draft()).toBe('- a');
    } finally {
      h.dispose();
    }
  });

  it('leaves Shift+Tab on a non-list line to cycle the agent', () => {
    const h = harness('hello|');
    try {
      const event = keyEvent('Tab', { shiftKey: true });
      h.ctrl.handleComposerKeyDown(event);
      expect(h.counts.agent).toBe(1);
      expect(h.draft()).toBe('hello');
    } finally {
      h.dispose();
    }
  });

  it('outdents an indented list line on Shift+Tab without cycling the agent', () => {
    const h = harness('  - a|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Tab', { shiftKey: true }));
      expect(h.draft()).toBe('- a');
      expect(h.counts.agent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('indents a list line on Tab', () => {
    const h = harness('- a|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Tab'));
      expect(h.draft()).toBe('  - a');
    } finally {
      h.dispose();
    }
  });

  it('lets an open slash menu take Tab before list handling', () => {
    const h = harness('- a|', { forceSlash: true });
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Tab'));
      expect(h.draft()).toBe(completeSlashDraft(SLASH_COMMANDS[0]?.id ?? '', '- a'));
    } finally {
      h.dispose();
    }
  });

  it('does not intercept Shift+Enter when markdown is off', () => {
    const h = harness('- a|', { markdown: false });
    try {
      const event = keyEvent('Enter', { shiftKey: true });
      h.ctrl.handleComposerKeyDown(event);
      expect(event.defaultPrevented).toBe(false);
      expect(h.draft()).toBe('- a');
    } finally {
      h.dispose();
    }
  });

  it('does not intercept keys during IME composition', () => {
    const h = harness('- a|');
    try {
      const event = keyEvent('Enter', { shiftKey: true, isComposing: true });
      h.ctrl.handleComposerKeyDown(event);
      expect(event.defaultPrevented).toBe(false);
      expect(h.draft()).toBe('- a');
    } finally {
      h.dispose();
    }
  });

  it('does not intercept Shift+Enter with Ctrl held', () => {
    const h = harness('- a|');
    try {
      const event = keyEvent('Enter', { shiftKey: true, ctrlKey: true });
      h.ctrl.handleComposerKeyDown(event);
      expect(event.defaultPrevented).toBe(false);
      expect(h.draft()).toBe('- a');
    } finally {
      h.dispose();
    }
  });
});

describe('local chat commands run in the app and never send', () => {
  it('routes /accept to the approval handler without a turn', () => {
    const h = harness('/accept|');
    try {
      h.ctrl.submitDraft();
      expect(h.chatCommands).toEqual([{ id: 'accept', arg: '' }]);
      expect(h.counts.sent).toBe(0);
      expect(h.draft()).toBe('');
    } finally {
      h.dispose();
    }
  });

  it('opens Canvas without publishing for a bare /canvas', () => {
    const h = harness('/canvas|');
    try {
      h.ctrl.submitDraft();
      expect(h.chatCommands).toEqual([{ id: 'canvas', arg: '' }]);
      expect(h.counts.sent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('treats /canvas publish as an explicit publish, not a plain open', () => {
    const h = harness('/canvas publish|');
    try {
      h.ctrl.submitDraft();
      expect(h.chatCommands).toEqual([{ id: 'canvas', arg: 'publish' }]);
      expect(h.counts.sent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('passes the file argument of /link-files to the card linking handler', () => {
    const h = harness('/link-files @src/app.ts|');
    try {
      h.ctrl.submitDraft();
      expect(h.chatCommands).toEqual([{ id: 'link-files', arg: '@src/app.ts' }]);
      expect(h.counts.sent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('keeps @canvas-queue in the current mode and sends the draft', () => {
    const h = harness('@canvas-queue build the flow|');
    try {
      h.ctrl.submitDraft();
      expect(h.counts.sent).toBe(1);
      expect(h.counts.agent).toBe(0);
      expect(h.chatCommands).toEqual([]);
    } finally {
      h.dispose();
    }
  });
});

describe('answer-only slash command', () => {
  it('sends /ask as-is on the normal send path without switching agents', () => {
    for (const draft of ['/ask would a web build be possible?', '/ASK would it work?']) {
      const h = harness(`${draft}|`);
      try {
        h.ctrl.submitDraft();
        expect(h.counts.sent).toBe(1);
        expect(h.counts.agent).toBe(0);
        expect(h.chatCommands).toEqual([]);
      } finally {
        h.dispose();
      }
    }
  });

  it('keeps a bare /ask in the composer and asks for the question instead of sending', () => {
    const warn = spyOn(toast, 'warning').mockImplementation(() => '');
    try {
      for (const draft of ['/ask', '/ask ']) {
        const h = harness(`${draft}|`);
        try {
          h.ctrl.submitDraft();
          expect(h.counts.sent).toBe(0);
          expect(h.draft().trim()).toBe('/ask');
          expect(h.chatCommands).toEqual([]);
        } finally {
          h.dispose();
        }
      }
      expect(warn).toHaveBeenCalledTimes(2);
      expect(String(warn.mock.calls[0]?.[0])).toContain('/ask');
    } finally {
      warn.mockRestore();
    }
  });
});

describe('compact slash command', () => {
  it('runs /compact locally, passes focus instructions and clears the draft', () => {
    const h = harness('/compact focus auth|');
    try {
      h.ctrl.submitDraft();
      expect(h.counts.compactions).toEqual(['focus auth']);
      expect(h.counts.sent).toBe(0);
      expect(h.draft()).toBe('');
    } finally {
      h.dispose();
    }
  });

  it('passes an empty instruction string for a bare /compact', () => {
    const h = harness('/compact|');
    try {
      h.ctrl.submitDraft();
      expect(h.counts.compactions).toEqual(['']);
      expect(h.counts.sent).toBe(0);
      expect(h.draft()).toBe('');
    } finally {
      h.dispose();
    }
  });
});

describe('rewind quick triggers', () => {
  it('submits /rewind locally: clears the draft and calls onRewind', () => {
    let rewound = 0;
    const h = harness('/rewind|', { onRewind: () => (rewound += 1) });
    try {
      h.ctrl.submitDraft();
      expect(h.draft()).toBe('');
      expect(rewound).toBe(1);
      expect(h.counts.rewind).toBe(1);
      expect(h.counts.sent).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('double-Esc on an empty composer calls onRewind', () => {
    const h = harness('|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(h.counts.rewind).toBe(0);
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(h.counts.rewind).toBe(1);
      expect(h.draft()).toBe('');
    } finally {
      h.dispose();
    }
  });

  it('a single Esc does not rewind', () => {
    const h = harness('|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(h.counts.rewind).toBe(0);
    } finally {
      h.dispose();
    }
  });

  it('Esc with a non-empty draft does not rewind', () => {
    const h = harness('half-written|');
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(h.counts.rewind).toBe(0);
      expect(h.draft()).toBe('half-written');
    } finally {
      h.dispose();
    }
  });

  it('Esc while sending cancels instead of rewinding', () => {
    const h = harness('|', { sending: true });
    try {
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      h.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(h.counts.cancelled).toBeGreaterThan(0);
      expect(h.counts.rewind).toBe(0);
    } finally {
      h.dispose();
    }
  });
});

describe('queue and steer composer shortcuts', () => {
  it('dispatches Enter and Mod+Enter with the configured follow-up mode while sending', () => {
    const queued = harness('hello|', { sending: true, followUpBehavior: 'queue' });
    try {
      queued.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(queued.counts.sentModes).toEqual(['queue']);
      queued.ctrl.handleComposerKeyDown(keyEvent('Enter', { ctrlKey: true }));
      expect(queued.counts.sentModes).toEqual(['queue', 'steer']);
    } finally {
      queued.dispose();
    }

    const steered = harness('hello|', { sending: true, followUpBehavior: 'steer' });
    try {
      steered.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(steered.counts.sentModes).toEqual(['steer']);
      steered.ctrl.handleComposerKeyDown(keyEvent('Enter', { metaKey: true }));
      expect(steered.counts.sentModes).toEqual(['steer', 'queue']);
    } finally {
      steered.dispose();
    }
  });

  it('falls back to queue for slash commands, attachments, and sessions that cannot steer', () => {
    const slash = harness('/unknown stuff|', { sending: true, followUpBehavior: 'steer' });
    try {
      slash.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(slash.counts.sentModes).toEqual(['queue']);
    } finally {
      slash.dispose();
    }

    const attached = harness('hello|', {
      sending: true,
      followUpBehavior: 'steer',
      attachments: 1,
    });
    try {
      attached.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(attached.counts.sentModes).toEqual(['queue']);
    } finally {
      attached.dispose();
    }

    const noSteer = harness('hello|', {
      sending: true,
      followUpBehavior: 'steer',
      canSteer: false,
    });
    try {
      noSteer.ctrl.handleComposerKeyDown(keyEvent('Enter'));
      expect(noSteer.counts.sentModes).toEqual(['queue']);
    } finally {
      noSteer.dispose();
    }
  });

  it('calls onSteerNextQueued on Mod+Shift+Enter only when it handles the key', () => {
    let calls = 0;
    const handled = harness('hello|', {
      sending: true,
      onSteerNextQueued: () => {
        calls += 1;
        return true;
      },
    });
    try {
      const event = keyEvent('Enter', { ctrlKey: true, shiftKey: true });
      handled.ctrl.handleComposerKeyDown(event);
      expect(calls).toBe(1);
      expect(event.defaultPrevented).toBe(true);
      expect(handled.counts.sent).toBe(0);
    } finally {
      handled.dispose();
    }

    const unhandled = harness('hello|', {
      sending: true,
      onSteerNextQueued: () => false,
    });
    try {
      const event = keyEvent('Enter', { ctrlKey: true, shiftKey: true });
      unhandled.ctrl.handleComposerKeyDown(event);
      expect(event.defaultPrevented).toBe(false);
    } finally {
      unhandled.dispose();
    }
  });

  it('calls onEditLatestQueued on Alt+ArrowUp at an empty draft or caret zero', () => {
    let calls = 0;
    const empty = harness('|', {
      onEditLatestQueued: () => {
        calls += 1;
        return true;
      },
    });
    try {
      const event = keyEvent('ArrowUp', { altKey: true });
      empty.ctrl.handleComposerKeyDown(event);
      expect(calls).toBe(1);
      expect(event.defaultPrevented).toBe(true);
    } finally {
      empty.dispose();
    }

    const atStart = harness('|hello', {
      onEditLatestQueued: () => {
        calls += 1;
        return true;
      },
    });
    try {
      const event = keyEvent('ArrowUp', { altKey: true });
      atStart.ctrl.handleComposerKeyDown(event);
      expect(calls).toBe(2);
      expect(event.defaultPrevented).toBe(true);
    } finally {
      atStart.dispose();
    }

    const midText = harness('he|llo', {
      onEditLatestQueued: () => {
        calls += 1;
        return true;
      },
    });
    try {
      const event = keyEvent('ArrowUp', { altKey: true });
      midText.ctrl.handleComposerKeyDown(event);
      expect(calls).toBe(2);
      expect(event.defaultPrevented).toBe(false);
    } finally {
      midText.dispose();
    }
  });

  it('saves or cancels a queued edit on Enter, Mod+Enter, and Escape', () => {
    const h = harness('edited|', { sending: true, isEditingQueued: true });
    try {
      const enter = keyEvent('Enter');
      h.ctrl.handleComposerKeyDown(enter);
      expect(enter.defaultPrevented).toBe(true);
      expect(h.counts.savedEdits).toEqual([false]);
      expect(h.counts.sent).toBe(0);

      const modEnter = keyEvent('Enter', { ctrlKey: true });
      h.ctrl.handleComposerKeyDown(modEnter);
      expect(modEnter.defaultPrevented).toBe(true);
      expect(h.counts.savedEdits).toEqual([false, true]);
      expect(h.counts.sent).toBe(0);

      const escape = keyEvent('Escape');
      h.ctrl.handleComposerKeyDown(escape);
      expect(escape.defaultPrevented).toBe(true);
      expect(h.counts.cancelledEdits).toBe(1);
      expect(h.counts.cancelled).toBe(0);
      expect(h.counts.rewind).toBe(0);
    } finally {
      h.dispose();
    }

    const idleEsc = harness('', { isEditingQueued: true });
    try {
      idleEsc.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      idleEsc.ctrl.handleComposerKeyDown(keyEvent('Escape'));
      expect(idleEsc.counts.cancelledEdits).toBe(2);
      expect(idleEsc.counts.rewind).toBe(0);
    } finally {
      idleEsc.dispose();
    }
  });
});

function worktreeStatus(overrides: Partial<ThreadWorktreeStatus> = {}): ThreadWorktreeStatus {
  return {
    path: '',
    branch: '',
    base_branch: 'main',
    ahead_count: 0,
    behind_count: 0,
    changed_files: 0,
    dirty: false,
    ...overrides,
  };
}

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 10));
}

describe('/worktree status toasts', () => {
  it('reports shared checkout state when the thread has no isolated worktree', async () => {
    const messages: string[] = [];
    const messageSpy = spyOn(toast, 'message').mockImplementation((message) => {
      messages.push(String(message));
      return '';
    });
    const statusSpy = spyOn(api, 'getChatWorktreeStatus');
    try {
      const report = async (status: ThreadWorktreeStatus): Promise<string> => {
        statusSpy.mockImplementation(() => okAsync(status));
        const h = harness('/worktree status|', { sessionId: 'cas-1' });
        try {
          h.ctrl.submitDraft();
          await flush();
        } finally {
          h.dispose();
        }
        return messages.at(-1) ?? '';
      };

      expect(
        await report(
          worktreeStatus({
            path: '',
            branch: 'main',
            dirty: true,
            ahead_count: 2,
            behind_count: 1,
          }),
        ),
      ).toBe('main (shared checkout) · dirty · +2/-1');
      expect(await report(worktreeStatus({ path: '', branch: 'main', dirty: false }))).toBe(
        'main (shared checkout) · clean · +0/-0',
      );
      expect(await report(worktreeStatus({ path: '', branch: '' }))).toBe('No isolated worktree');
      expect(
        await report(
          worktreeStatus({
            path: '/wt/one',
            branch: 'fabrik/chat-one-a1b2',
            dirty: true,
            ahead_count: 1,
            behind_count: 3,
          }),
        ),
      ).toBe('fabrik/chat-one-a1b2 · dirty · +1/-3');
    } finally {
      messageSpy.mockRestore();
      statusSpy.mockRestore();
    }
  });
});
