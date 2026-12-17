import { afterEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  AGENT_GLYPH_NAMES,
  AgentGlyph,
  type AgentGlyphName,
  agentGlyphForHandle,
  agentGlyphName,
} from './agent-glyph';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof AgentGlyph>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

const EXPECTED_TONE_CLASS: Readonly<Record<AgentGlyphName, string>> = {
  general: 'text-accent',
  canvas: 'text-accent',
  discuss: 'text-purple',
  architect: 'text-muted',
  dispatch: 'text-success',
  build: 'text-success',
  explore: 'text-accent',
  researcher: 'text-accent',
  planner: 'text-accent',
  briefer: 'text-muted',
  builder: 'text-success',
  tester: 'text-success',
  reviewer: 'text-purple',
  'style-smells': 'text-purple',
  security: 'text-purple',
};

describe('AgentGlyph', () => {
  test('every name renders one aria-hidden svg with shapes in the svg namespace', () => {
    for (const name of AGENT_GLYPH_NAMES) {
      const root = mount(() => <AgentGlyph name={name} />);
      const svgs = root.querySelectorAll('svg');
      expect(svgs.length).toBe(1);
      const svg = svgs[0];
      expect(svg?.getAttribute('aria-hidden')).toBe('true');
      expect(svg?.getAttribute('data-agent-glyph')).toBe(name);
      expect(svg?.getAttribute('viewBox')).toBe('0 0 24 24');
      const shapes = svg?.querySelectorAll('path, rect, circle') ?? [];
      expect(shapes.length).toBeGreaterThan(0);
      expect(shapes[0]?.namespaceURI).toBe('http://www.w3.org/2000/svg');
      dispose?.();
      host?.remove();
    }
  });

  test('defaults to size-4 and the glyph tone', () => {
    for (const name of AGENT_GLYPH_NAMES) {
      const root = mount(() => <AgentGlyph name={name} />);
      const svg = root.querySelector('svg');
      expect(svg?.classList.contains('agent-glyph')).toBe(true);
      expect(svg?.classList.contains('size-4')).toBe(true);
      expect(svg?.classList.contains(EXPECTED_TONE_CLASS[name])).toBe(true);
      dispose?.();
      host?.remove();
    }
  });

  test('class override replaces the default size and tone', () => {
    const root = mount(() => <AgentGlyph name="tester" class="size-3.5 text-muted" />);
    const svg = root.querySelector('svg');
    expect(svg?.classList.contains('size-3.5')).toBe(true);
    expect(svg?.classList.contains('text-muted')).toBe(true);
    expect(svg?.classList.contains('size-4')).toBe(false);
    expect(svg?.classList.contains('text-success')).toBe(false);
  });

  test('reacts to a change of name with fresh shapes', () => {
    const [name, setName] = createSignal<AgentGlyphName>('general');
    const root = mount(() => <AgentGlyph name={name()} />);
    const before = root.querySelector('svg');
    expect(before?.getAttribute('data-agent-glyph')).toBe('general');
    setName('security');
    const after = root.querySelector('svg');
    expect(after?.getAttribute('data-agent-glyph')).toBe('security');
    expect(after?.classList.contains('text-purple')).toBe(true);
    expect(after?.querySelectorAll('path').length).toBeGreaterThan(0);
  });
});

describe('agentGlyphName', () => {
  test('resolves exact names and prefixed handles', () => {
    expect(agentGlyphName('explore')).toBe('explore');
    expect(agentGlyphName('build')).toBe('build');
    expect(agentGlyphName('subagent.build')).toBe('build');
    expect(agentGlyphName('subagent.explore')).toBe('explore');
    expect(agentGlyphName('@Fabrik-Tester')).toBe('tester');
    expect(agentGlyphName('subagent.style-smells')).toBe('style-smells');
    expect(agentGlyphName('  Reviewer  ')).toBe('reviewer');
  });

  test('resolves canvas aliases', () => {
    expect(agentGlyphName('canvas-discuss')).toBe('discuss');
    expect(agentGlyphName('canvas-architect')).toBe('architect');
    expect(agentGlyphName('canvas-dispatch')).toBe('dispatch');
  });

  test('resolves team and default-agent aliases', () => {
    expect(agentGlyphName('plan')).toBe('architect');
    expect(agentGlyphName('@Plan')).toBe('architect');
    expect(agentGlyphName('orchestrator')).toBe('dispatch');
    expect(agentGlyphName('subagent.orchestrator')).toBe('dispatch');
    expect(agentGlyphName('lead')).toBe('general');
    expect(agentGlyphName('fabrik-lead')).toBe('general');
  });

  test('returns null for unknown or empty handles', () => {
    expect(agentGlyphName('canvas-planner')).toBeNull();
    expect(agentGlyphName('subagent.bogus')).toBeNull();
    expect(agentGlyphName('')).toBeNull();
    expect(agentGlyphName(undefined)).toBeNull();
    expect(agentGlyphName(null)).toBeNull();
    expect(agentGlyphName('constructor')).toBeNull();
  });
});

describe('agentGlyphForHandle', () => {
  test('maps all five Canvas subagent handles and normalized prefixes', () => {
    const cases: Readonly<Record<string, AgentGlyphName>> = {
      'canvas-planner': 'planner',
      'canvas-context': 'explore',
      'canvas-writer': 'canvas',
      'canvas-tasks': 'dispatch',
      'canvas-queue': 'dispatch',
    };
    for (const [handle, glyph] of Object.entries(cases)) {
      expect(agentGlyphForHandle(handle)).toBe(glyph);
      expect(agentGlyphForHandle(`@${handle}`)).toBe(glyph);
      expect(agentGlyphForHandle(`subagent.${handle}`)).toBe(glyph);
      expect(agentGlyphForHandle(`fabrik-${handle}`)).toBe(glyph);
      expect(agentGlyphForHandle(`  ${handle.toUpperCase()}  `)).toBe(glyph);
    }
  });

  test('delegates regular handles and returns null for unknown or empty handles', () => {
    expect(agentGlyphForHandle('plan')).toBe('architect');
    expect(agentGlyphForHandle('@Explore')).toBe('explore');
    expect(agentGlyphForHandle('orchestrator')).toBe('dispatch');
    expect(agentGlyphForHandle('lead')).toBe('general');
    expect(agentGlyphForHandle('subagent.bogus')).toBeNull();
    expect(agentGlyphForHandle('constructor')).toBeNull();
    expect(agentGlyphForHandle('')).toBeNull();
    expect(agentGlyphForHandle(undefined)).toBeNull();
    expect(agentGlyphForHandle(null)).toBeNull();
  });
});
