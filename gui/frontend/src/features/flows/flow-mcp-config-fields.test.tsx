import { okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { FlowMcpConfigFields, buildSchemaTemplate } from './flow-mcp-config-fields';

async function flushTicks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
}

describe('FlowMcpConfigFields', () => {
  let container: HTMLElement;
  const spies: { mockRestore: () => void }[] = [];

  beforeEach(() => {
    document.body.innerHTML = '';
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    for (const s of spies) {
      s.mockRestore();
    }
    spies.length = 0;
  });

  test('buildSchemaTemplate generates typed defaults from JSON Schema properties', () => {
    const template = buildSchemaTemplate({
      type: 'object',
      required: ['id'],
      properties: {
        id: { type: 'string', description: 'Issue id' },
        limit: { type: 'integer' },
        verbose: { type: 'boolean', default: true },
        tags: { type: 'array' },
        filter: { type: 'object' },
      },
    });
    expect(template).toEqual({
      id: '',
      limit: 0,
      verbose: true,
      tags: [],
      filter: {},
    });
  });

  test('loads discovered servers & tools, fills template JSON, and runs read-only tool test directly', async () => {
    spies.push(
      spyOn(api, 'canvasDiscoverMCPConnectors').mockReturnValue(
        okAsync([
          {
            name: 'fabrik',
            transport: 'stdio',
            source: 'global',
            enabled: true,
          },
        ]),
      ),
    );
    spies.push(
      spyOn(api, 'canvasListMCPTools').mockReturnValue(
        okAsync([
          {
            name: 'issue_show',
            description: 'Inspect a single issue by id',
            read_only: true,
            destructive: false,
            input_schema: {
              type: 'object',
              required: ['id'],
              properties: {
                id: { type: 'string', description: 'Target issue ID' },
                full: { type: 'boolean' },
              },
            },
          },
        ]),
      ),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockReturnValue(
      okAsync({
        is_error: false,
        content: [{ type: 'text', text: '{"id":"f-1","status":"open"}' }],
      }),
    );
    spies.push(callSpy);

    const [argsText, setArgsText] = createSignal('{}');
    let latestArgs = '{}';
    const dispose = render(
      () => (
        <FlowMcpConfigFields
          repoPath={'C:\\repo'}
          config={{ server: 'fabrik', tool: 'issue_show', args: {} }}
          argsText={argsText()}
          argsError={null}
          onUpdateKey={() => {}}
          onArgsInput={(next) => {
            latestArgs = next;
            setArgsText(next);
          }}
        />
      ),
      container,
    );

    await flushTicks();

    expect(container.textContent).toContain('Inspect a single issue by id');
    expect(container.textContent).toContain('read-only');
    expect(container.textContent).toContain('Target issue ID');
    expect(container.textContent).toContain('required');

    const fillBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Fill template'),
    );
    expect(fillBtn).toBeDefined();
    fillBtn?.click();
    expect(JSON.parse(latestArgs)).toEqual({ id: '', full: false });

    const testBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Test tool'),
    );
    expect(testBtn).toBeDefined();
    testBtn?.click();
    await flushTicks();

    expect(callSpy).toHaveBeenCalledWith('C:\\repo', 'fabrik', 'issue_show', {
      id: '',
      full: false,
    });
    expect(container.textContent).toContain('Preview Result');
    expect(container.textContent).toContain('"status":"open"');

    dispose();
  });

  test('gates mutating/destructive tools behind inline confirmation before calling API', async () => {
    spies.push(
      spyOn(api, 'canvasDiscoverMCPConnectors').mockReturnValue(
        okAsync([{ name: 'dokploy', transport: 'http', source: 'cursor', enabled: true }]),
      ),
    );
    spies.push(
      spyOn(api, 'canvasListMCPTools').mockReturnValue(
        okAsync([
          {
            name: 'application_delete',
            description: 'Delete application permanently',
            read_only: false,
            destructive: true,
            input_schema: { type: 'object', properties: { id: { type: 'string' } } },
          },
        ]),
      ),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockReturnValue(
      okAsync({
        is_error: false,
        content: [{ type: 'text', text: 'deleted' }],
      }),
    );
    spies.push(callSpy);

    const dispose = render(
      () => (
        <FlowMcpConfigFields
          repoPath={'C:\\repo'}
          config={{ server: 'dokploy', tool: 'application_delete', args: { id: 'app-1' } }}
          argsText='{"id":"app-1"}'
          argsError={null}
          onUpdateKey={() => {}}
          onArgsInput={() => {}}
        />
      ),
      container,
    );

    await flushTicks();

    expect(container.textContent).toContain('destructive');

    const testBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Test tool'),
    );
    testBtn?.click();

    expect(callSpy).not.toHaveBeenCalled();
    expect(container.textContent).toContain('Run mutating MCP tool');

    const confirmBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm'),
    );
    confirmBtn?.click();
    await flushTicks();

    expect(callSpy).toHaveBeenCalledWith('C:\\repo', 'dokploy', 'application_delete', {
      id: 'app-1',
    });
    expect(container.textContent).toContain('deleted');

    dispose();
  });
});
