import { describe, expect, test } from 'bun:test';
import {
  htmlRenderRefsFromEvents,
  htmlRenderRefsFromParts,
  htmlRenderTitleForStep,
  isHtmlRenderTool,
  type HtmlRenderRef,
} from './html-render-events';

const EXPECTED: HtmlRenderRef = { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 };

const RENDER_EVENT = {
  kind: 'html_render',
  html_render: { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 },
};

/** The tool output a provider used to carry the reference in; nothing reads it any more. */
const LEGACY_TOOL_JSON =
  '{"fabrik_html_render":{"id":"hr_ffffffffffff","title":"Legacy","height":280},"message":"Shown inline above your reply."}';

describe('htmlRenderRefsFromEvents', () => {
  test('validates and dedupes by id in arrival order', () => {
    const second = {
      kind: 'html_render',
      html_render: { id: 'hr_987654321abc', title: 'Second page', height: 400 },
    };
    const refs = htmlRenderRefsFromEvents([RENDER_EVENT, second, RENDER_EVENT]);
    expect(refs).toEqual([EXPECTED, { id: 'hr_987654321abc', title: 'Second page', height: 400 }]);
  });

  test('keeps events of other kinds out', () => {
    expect(
      htmlRenderRefsFromEvents([
        { kind: 'tool_end', html_render: { id: 'hr_0123456789ab', title: 'X', height: 280 } },
        { kind: 'text' },
      ]),
    ).toEqual([]);
  });

  test('rejects malformed references', () => {
    const bad = [
      { kind: 'html_render' },
      { kind: 'html_render', html_render: null },
      { kind: 'html_render', html_render: { title: 'Missing id', height: 280 } },
      { kind: 'html_render', html_render: { id: 'rr_0123456789ab', title: 'Bad', height: 280 } },
      { kind: 'html_render', html_render: { id: 'hr_0123456789', title: 'Short', height: 280 } },
      { kind: 'html_render', html_render: { id: 'hr_0123456789ab', title: '  ', height: 280 } },
      {
        kind: 'html_render',
        html_render: { id: 'hr_0123456789ab', title: 'x'.repeat(201), height: 280 },
      },
      { kind: 'html_render', html_render: { id: 'hr_0123456789ab', title: 'Flat', height: 12 } },
      { kind: 'html_render', html_render: { id: 'hr_0123456789ab', title: 'Tall', height: 5000 } },
      { kind: 'html_render', html_render: { id: 'hr_0123456789ab', title: 'No height' } },
      {
        kind: 'html_render',
        html_render: { id: 'hr_0123456789ab', title: 'Text height', height: '280' },
      },
    ];
    expect(htmlRenderRefsFromEvents(bad)).toEqual([]);
  });

  test('rounds a fractional height', () => {
    expect(
      htmlRenderRefsFromEvents([
        {
          kind: 'html_render',
          html_render: { id: 'hr_0123456789ab', title: 'Half', height: 280.6 },
        },
      ]),
    ).toEqual([{ id: 'hr_0123456789ab', title: 'Half', height: 281 }]);
  });
});

describe('htmlRenderRefsFromParts', () => {
  test('collects the refs of html_render parts, in order and without repeats', () => {
    const parts = [
      { kind: 'html_render', htmlRender: EXPECTED },
      { kind: 'text', body: 'Here is the chart.' },
      { kind: 'html_render', htmlRender: EXPECTED },
      { kind: 'html_render', htmlRender: { id: 'hr_111111111111', title: 'Later', height: 300 } },
    ];
    expect(htmlRenderRefsFromParts(parts)).toEqual([
      EXPECTED,
      { id: 'hr_111111111111', title: 'Later', height: 300 },
    ]);
  });

  test('never reads a tool step body, even when it still carries the old marker', () => {
    const parts = [
      {
        kind: 'tool_end',
        tool: 'fabrik_chat_render_html',
        label: 'chat_render_html',
        body: LEGACY_TOOL_JSON,
      },
    ];
    expect(htmlRenderRefsFromParts(parts)).toEqual([]);
  });
});

describe('isHtmlRenderTool', () => {
  test('matches every provider prefix', () => {
    for (const tool of [
      'chat_render_html',
      'fabrik_chat_render_html',
      'mcp__fabrik__chat_render_html',
      '  Chat_Render_HTML  ',
    ]) {
      expect(isHtmlRenderTool(tool)).toBe(true);
    }
  });

  test('rejects other tools and empty names', () => {
    for (const tool of ['', 'read_file', 'chat_read_html_render', 'render_html']) {
      expect(isHtmlRenderTool(tool)).toBe(false);
    }
    expect(isHtmlRenderTool(undefined)).toBe(false);
  });
});

describe('htmlRenderTitleForStep', () => {
  test('prefers the title of the matching event', () => {
    expect(
      htmlRenderTitleForStep({
        htmlRender: EXPECTED,
        inputSummary: 'stale summary',
        label: 'chat_render_html',
      }),
    ).toBe('Issue status mix');
  });

  test('falls back to the step summary, then the label', () => {
    expect(htmlRenderTitleForStep({ inputSummary: 'Issue status mix' })).toBe('Issue status mix');
    expect(htmlRenderTitleForStep({ body: 'Issue status mix' })).toBe('Issue status mix');
    expect(htmlRenderTitleForStep({ label: 'chat_render_html' })).toBe('chat_render_html');
  });

  test('never returns raw HTML', () => {
    expect(
      htmlRenderTitleForStep({
        body: '<style>{ body { margin: 0 } }</style><p>chart</p>',
        label: 'chat_render_html',
      }),
    ).toBe('chat_render_html');
  });
});
