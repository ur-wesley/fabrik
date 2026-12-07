import { describe, expect, it } from 'bun:test';
import {
  renderBaseMarkdownHtmlSync,
  renderMarkdownHtml,
  renderMarkdownSegments,
  setHighlightLoaderForTest,
} from './markdown-pipeline';

describe('renderMarkdownHtml entity links', () => {
  it('linkifies Fabrik ids in prose', async () => {
    const html = await renderMarkdownHtml('Created task f-deadbeef on the board.');
    expect(html).toContain('fabrik://task/f-deadbeef');
    expect(html).toContain('data-entity-id="f-deadbeef"');
    expect(html).toContain('fabrik-entity-link');
  });

  it('skips ids inside fenced code', async () => {
    const html = await renderMarkdownHtml('```\nf-deadbeef\n```');
    expect(html).not.toContain('fabrik-entity-link');
  });

  it('linkifies file paths in prose', async () => {
    const html = await renderMarkdownHtml('See src/lib/api.ts:42 for details.');
    expect(html).toContain('data-entity-kind="file"');
    expect(html).toContain('fabrik-entity-link');
  });

  it('linkifies standalone inline code entity ids', async () => {
    const html = await renderMarkdownHtml('Card `ct-1b1e559b` and board `cb-12345678`.');
    expect(html).toContain('data-entity-id="ct-1b1e559b"');
    expect(html).toContain('data-entity-id="cb-12345678"');
    expect(html).toContain('data-origin-code="true"');
    expect(html).not.toMatch(/<code[^>]*>ct-1b1e559b<\/code>/u);
  });

  it('linkifies inline code file refs', async () => {
    const html = await renderMarkdownHtml('Open `gui/frontend/src/lib/api.ts:42`.');
    expect(html).toContain('data-entity-kind="file"');
    expect(html).toContain('data-origin-code="true"');
  });

  it('linkifies package.json completely in prose and inline code', async () => {
    const proseHtml = await renderMarkdownHtml('Version lives in package.json.');
    expect(proseHtml).toContain('data-entity-id="package.json"');
    expect(proseHtml).toContain('>package.json</a>.');
    expect(proseHtml).not.toContain('data-entity-id="package.js"');

    const codeHtml = await renderMarkdownHtml('Version lives in `package.json`');
    expect(codeHtml).toContain('data-entity-id="package.json"');
    expect(codeHtml).toContain('data-origin-code="true"');
    expect(codeHtml).toContain('>package.json</a>');
    expect(codeHtml).not.toContain('<code');
    expect(codeHtml).not.toContain('data-entity-id="package.js"');
  });

  it('does not inject partial entity links inside inline code spans', async () => {
    const html = await renderMarkdownHtml('Run `cat package.json` or `res.json()`.');
    expect(html).toContain('<code>cat package.json</code>');
    expect(html).toContain('<code>res.json()</code>');
    expect(html).not.toContain('fabrik-entity-link');
  });

  it('linkifies ids in bold and lists', async () => {
    const html = await renderMarkdownHtml('**ct-abcdef01**\n\n1. `ct-1b1e559b`');
    expect(html).toContain('data-entity-id="ct-abcdef01"');
    expect(html).toContain('data-entity-id="ct-1b1e559b"');
  });

  it('does not linkify slash prose as files', async () => {
    const html = await renderMarkdownHtml('Compare visual/LLM approaches.');
    expect(html).not.toContain('data-entity-kind="file"');
    expect(html).toContain('visual/LLM');
  });

  it('renders orchestration-style prose with chips synchronously', () => {
    const input = [
      '**canvas-context**',
      '',
      '1. **canvas-planner** board `cb-211596fd` card `ct-b9a2e1a1`',
      '- Edge `ce-0ce2603c`',
      '- `.fabrik/graph.db` and `improve-view.tsx`',
    ].join('\n');
    const html = renderBaseMarkdownHtmlSync(input);
    expect(html).toContain('<strong>');
    expect(html).not.toContain('whitespace-pre-wrap');
    expect(html).toContain('data-entity-id="cb-211596fd"');
    expect(html).toContain('data-entity-id="ct-b9a2e1a1"');
    expect(html).toContain('data-entity-id="ce-0ce2603c"');
    expect(html).toContain('data-entity-kind="agent"');
    expect(html).toContain('data-entity-id="canvas-context"');
    expect(html).toContain('data-entity-kind="file"');
    expect(html).not.toContain('fabrik-entity-kind');
  });
});

describe('renderMarkdownHtml slash command badges', () => {
  it('renders slash badges in prose and inline code when enabled', async () => {
    const html = await renderMarkdownHtml('/plan dark mode', false, { slashCommands: true });
    expect(html).toContain('fabrik-slash-badge');
    expect(html).toContain('data-slash-command="plan"');
    expect(html).toContain('/plan');

    const codeHtml = await renderMarkdownHtml('Run `/plan` next', false, { slashCommands: true });
    expect(codeHtml).toContain('fabrik-slash-badge');
    expect(codeHtml).toContain('data-slash-command="plan"');
    expect(codeHtml).toContain('data-origin-code="true"');
  });

  it('skips fenced code blocks and path-like prose', async () => {
    const fenced = await renderMarkdownHtml('```\n/plan dark mode\n```', false, {
      slashCommands: true,
    });
    expect(fenced).not.toContain('fabrik-slash-badge');

    const etcHosts = await renderMarkdownHtml('Check /etc/hosts for entries', false, {
      slashCommands: true,
    });
    expect(etcHosts).not.toContain('fabrik-slash-badge');

    const filePath = await renderMarkdownHtml('Open src/plan/foo.ts today', false, {
      slashCommands: true,
    });
    expect(filePath).not.toContain('fabrik-slash-badge');
  });

  it('leaves slash prose alone by default', async () => {
    const html = await renderMarkdownHtml('/plan dark mode');
    expect(html).not.toContain('fabrik-slash-badge');
  });
});

describe('renderMarkdownSegments resilience', () => {
  it('degrades to formatted markdown HTML when Shiki fails once and retries automatically', async () => {
    let shouldFail = true;
    let calls = 0;
    setHighlightLoaderForTest(async (next) => {
      calls += 1;
      if (shouldFail) {
        throw new Error('504 Outdated Optimize Dep');
      }
      return next();
    });
    try {
      const degraded = await renderMarkdownSegments(
        '# Title\n\nHello **Fabrik**\n\n```ts\nconst x = 1;\n```',
      );
      expect(calls).toBe(1);
      expect(degraded).toHaveLength(1);
      const html = degraded[0]?.kind === 'html' ? degraded[0].html : '';
      expect(html).toContain('<h1>Title</h1>');
      expect(html).toContain('<strong>Fabrik</strong>');
      expect(html).toContain('<pre><code');
      expect(html).not.toContain('whitespace-pre-wrap');

      // Next render retries automatically because failed promise cache was cleared.
      shouldFail = false;
      const recovered = await renderMarkdownSegments('```ts\nconst x = 1;\n```');
      expect(calls).toBe(2);
      const recoveredHtml = recovered[0]?.kind === 'html' ? recovered[0].html : '';
      expect(recoveredHtml).toContain('class="shiki');
    } finally {
      setHighlightLoaderForTest(null);
    }
  });

  it('handles unknown code fence languages without losing markdown formatting', async () => {
    const segs = await renderMarkdownSegments('# Heading\n\n```pwsh\nGet-ChildItem\n```');
    const html = segs[0]?.kind === 'html' ? segs[0].html : '';
    expect(html).toContain('<h1>Heading</h1>');
    expect(html).toContain('Get-ChildItem');
  });
});
