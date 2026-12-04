import { describe, expect, it } from 'bun:test';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { type GeneratorPaths, renderServicesSource } from '../../../scripts/gen-remote-services';

const FRONTEND_ROOT = join(import.meta.dir, '..', '..', '..');
const BINDINGS_DIR = join(FRONTEND_ROOT, 'bindings', 'github.com', 'ur-wesley', 'fabrik', 'gui');
const GENERATED = join(import.meta.dir, 'services.gen.ts');

const REMOTE_SERVICES = [
  'CanvasService',
  'ChatService',
  'FilesService',
  'GitService',
  'GraphService',
  'HomeService',
  'IssueService',
  'MemoryService',
  'ProjectConfigService',
  'SchedulerService',
  'SyncService',
  'TerminalService',
  'WorkflowService',
  'WorkspaceService',
] as const;

function bindingFunctionNames(service: string): string[] {
  const source = readFileSync(join(BINDINGS_DIR, `${service.toLowerCase()}.ts`), 'utf8');
  return [...source.matchAll(/export function (\w+)\(/g)].map((m) => m[1] ?? '').toSorted();
}

// A throwaway bindings directory holding one remote service with the given binding source.
function fixturePaths(binding: string): GeneratorPaths {
  const dir = mkdtempSync(join(tmpdir(), 'gen-remote-services-'));
  writeFileSync(join(dir, 'index.ts'), 'export {\n    SchedulerService,\n};\n');
  writeFileSync(join(dir, 'schedulerservice.ts'), binding);
  return {
    bindingsDir: dir,
    indexFile: join(dir, 'index.ts'),
    outFile: join(dir, 'services.gen.ts'),
  };
}

// Message of the error the generator throws, or '' when it generated without complaint.
async function refusalMessage(paths: GeneratorPaths): Promise<string> {
  const outcome = await renderServicesSource(paths).then(
    () => '',
    (error: unknown) => (error instanceof Error ? error.message : String(error)),
  );
  return outcome;
}

describe('services.gen.ts', () => {
  it('is up to date with the bindings (run `bun run gen:remote-services`)', async () => {
    const expected = await renderServicesSource();
    expect(readFileSync(GENERATED, 'utf8')).toBe(expected);
  });

  it('the generator CLI reports no drift', () => {
    const result = spawnSync(
      process.execPath,
      [join(FRONTEND_ROOT, 'scripts', 'gen-remote-services.ts'), '--check'],
      { encoding: 'utf8' },
    );
    expect(result.stderr).toBe('');
    expect(result.status).toBe(0);
  });

  it('every remote-capable service exposes exactly its binding functions', async () => {
    const services = await import('./services.gen');
    for (const name of REMOTE_SERVICES) {
      const proxy = services[name] as unknown as Record<string, unknown>;
      expect(Object.keys(proxy).toSorted()).toEqual(bindingFunctionNames(name));
      for (const fn of Object.values(proxy)) {
        expect(typeof fn).toBe('function');
      }
    }
  });

  it('refuses to generate when a remote binding uses $$createType', async () => {
    const paths = fixturePaths(
      'export function CancelJob(jobID: string) {\n    return $Call.ByID(1, $$createType(jobID));\n}\n',
    );
    expect(await refusalMessage(paths)).toMatch(/SchedulerService.*\$\$createType/);
  });

  it('refuses to generate when a remote binding calls createFrom', async () => {
    const paths = fixturePaths(
      'export function CancelJob(jobID: string) {\n    return $Call.ByID(1, $models.Thing.createFrom(jobID));\n}\n',
    );
    expect(await refusalMessage(paths)).toMatch(/SchedulerService.*createFrom/);
  });

  it('generates from a clean fixture', async () => {
    const paths = fixturePaths(
      'export function CancelJob(jobID: string) {\n    return $Call.ByID(1, jobID);\n}\n',
    );
    const source = await renderServicesSource(paths);
    expect(source).toContain("routed('SchedulerService.CancelJob'");
  });
});
