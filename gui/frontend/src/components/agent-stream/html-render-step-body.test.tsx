import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { StepHtmlBody } from './html-render-step-body';
import type { HtmlRenderRef } from './html-render-events';

const ref: HtmlRenderRef = { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 };

const cleanups: (() => void)[] = [];

afterEach(() => {
  while (cleanups.length > 0) {
    cleanups.pop()?.();
  }
  document.body.innerHTML = '';
});

function mount(step: Parameters<typeof StepHtmlBody>[0]['step']): HTMLElement {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <StepHtmlBody step={step} />, host);
  cleanups.push(() => {
    dispose();
    host.remove();
  });
  return host;
}

describe('StepHtmlBody', () => {
  test('shows the rendered-page note for a successful render step', () => {
    const host = mount({
      tool: 'fabrik_chat_render_html',
      label: 'Issue status mix',
      status: 'completed',
      htmlRender: ref,
    });
    expect(host.textContent).toContain('Rendered');
    expect(host.textContent).toContain('Issue status mix');
  });

  test('shows the raw machine-readable error when the render tool failed', () => {
    const errorBody = '{"error":"invalid_input","message":"html is required"}';
    const host = mount({
      tool: 'fabrik_chat_render_html',
      label: 'html_render',
      status: 'error',
      body: errorBody,
    });
    expect(host.textContent).toContain(errorBody);
    expect(host.textContent).not.toContain('Rendered');
  });

  test('shows the raw error when a failed tool has no attached render', () => {
    const errorBody = '{"error":"tool_failed"}';
    const host = mount({
      tool: 'fabrik_chat_render_html',
      label: 'html_render',
      status: 'failed',
      outputBody: errorBody,
    });
    expect(host.textContent).toContain(errorBody);
    expect(host.textContent).not.toContain('Rendered');
  });
});
