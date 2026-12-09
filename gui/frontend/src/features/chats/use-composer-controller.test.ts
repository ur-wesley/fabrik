import { describe, expect, it } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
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
    expect(slashSubmitDecision('/canvas')).toEqual({ kind: 'send' });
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

  it('switches agent only for bare agent commands, except visualize which asks for a diagram', () => {
    expect(slashSubmitDecision('/discuss')).toEqual({
      kind: 'agent',
      id: 'discuss',
      agent: 'discuss',
      message: null,
    });
    expect(slashSubmitDecision('/visualize')).toEqual({
      kind: 'agent',
      id: 'visualize',
      agent: 'discuss',
      message: '/visualize the current idea or plan',
    });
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
  } = {},
) {
  const caret = marked.indexOf('|');
  const initial = marked.replace('|', '');
  const el = document.createElement('textarea');
  document.body.appendChild(el);
  el.value = initial;
  el.setSelectionRange(caret, caret);
  const counts = { agent: 0, sent: 0, rewind: 0, cancelled: 0 };
  let readDraft!: () => string;
  let ctrl!: ReturnType<typeof useComposerController>;
  const dispose = createRoot((d) => {
    const [draft, setDraft] = createSignal(initial);
    readDraft = draft;
    ctrl = useComposerController({
      boardId: () => 'b-1',
      repoPath: () => 'C:\repo',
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
      onCancel: () => {
        counts.cancelled += 1;
      },
      onSpinDiscuss: () => {},
      onCopyTranscript: () => {},
      onCommitRename: () => {},
      onRewind: () => {
        counts.rewind += 1;
        options.onRewind?.();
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
  init: { shiftKey?: boolean; isComposing?: boolean; ctrlKey?: boolean } = {},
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
