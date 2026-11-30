import { describe, expect, it } from 'bun:test';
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
    expect(buildFlowSlashIdFromDraft('/build')).toBe('build');
    expect(buildFlowSlashIdFromDraft('  /status  ')).toBe('status');
    expect(buildFlowSlashIdFromDraft('/build now')).toBeNull();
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
    expect(slashSubmitDecision('/build')).toEqual({ kind: 'flow', id: 'build', agent: 'dispatch' });
    expect(slashSubmitDecision('/plan ')).toEqual({ kind: 'flow', id: 'plan', agent: 'architect' });
    expect(slashSubmitDecision('  /verify  ')).toEqual({
      kind: 'flow',
      id: 'verify',
      agent: 'dispatch',
    });
    expect(slashSubmitDecision('/canvas')).toEqual({ kind: 'flow', id: 'canvas', agent: null });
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
      agent: 'canvas',
      message: '/idea offline mode',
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
      agent: 'canvas',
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
