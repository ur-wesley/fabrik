import { createEffect, createSignal, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { z } from 'zod';
import { api } from '../../lib/api';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import {
  toStackActionType,
  type QuickReachStackAction,
  type StackActionType,
} from '../../types/quick-reach';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';

export interface WorkspaceLauncherActionFormProps {
  readonly stackId: string;
  readonly repoPath: string | null;
  readonly editingAction: QuickReachStackAction | null;
  readonly onSaved: () => void;
  readonly onCancelEdit: () => void;
}

const ACTION_TYPE_OPTIONS: readonly { readonly value: StackActionType; readonly label: string }[] =
  [
    { value: 'binary', label: 'Binary / Executable' },
    { value: 'cli', label: 'CLI Command' },
    { value: 'tool', label: 'Saved Tool Preset' },
    { value: 'dir', label: 'Open Folder' },
    { value: 'file', label: 'Open File' },
    { value: 'url', label: 'Open URL' },
    { value: 'delay', label: 'Delay (ms)' },
  ];

const ConfigRecordSchema = z.record(z.string(), z.unknown());

function strField(obj: Readonly<Record<string, unknown>>, ...keys: readonly string[]): string {
  for (const k of keys) {
    const val = obj[k];
    if (typeof val === 'string' && val.trim() !== '') {
      return val;
    }
  }
  return '';
}

function parseConfigJSON(raw: string): {
  readonly target: string;
  readonly args: string;
  readonly working_directory: string;
  readonly duration_ms: number;
  readonly tool_id: string;
} {
  try {
    const parsed = ConfigRecordSchema.safeParse(JSON.parse(raw));
    if (!parsed.success) {
      return { target: '', args: '', working_directory: '', duration_ms: 500, tool_id: '' };
    }
    const obj = parsed.data;
    const argsList = Array.isArray(obj.args)
      ? obj.args.filter((x): x is string => typeof x === 'string').join(' ')
      : '';
    const rawArgs = typeof obj.raw_args === 'string' ? obj.raw_args : argsList;
    return {
      target: strField(obj, 'target', 'command', 'binary_path', 'workspace_path', 'url'),
      args: rawArgs,
      working_directory: typeof obj.working_directory === 'string' ? obj.working_directory : '',
      duration_ms: typeof obj.duration_ms === 'number' ? obj.duration_ms : 500,
      tool_id: typeof obj.tool_id === 'string' ? obj.tool_id : '',
    };
  } catch {
    return { target: '', args: '', working_directory: '', duration_ms: 500, tool_id: '' };
  }
}

function discoverStatusClass(found: boolean | null): string {
  if (found === true) {
    return 'text-body text-success';
  }
  if (found === false) {
    return 'text-body text-danger';
  }
  return 'text-meta ';
}

function actionTargetPlaceholder(t: StackActionType): string {
  if (t === 'tool') {
    return 'Target path / placeholder (${PRINT_HERE_PATH})';
  }
  if (t === 'url') {
    return 'https://localhost:3000';
  }
  return 'Binary path, command, or folder';
}

export function WorkspaceLauncherActionForm(props: WorkspaceLauncherActionFormProps): JSX.Element {
  const [local] = splitProps(props, [
    'stackId',
    'repoPath',
    'editingAction',
    'onSaved',
    'onCancelEdit',
  ]);
  const store = useQuickReachStore();

  const [actName, setActName] = createSignal('');
  const [actType, setActType] = createSignal<StackActionType>('cli');
  const [actTarget, setActTarget] = createSignal('');
  const [actArgs, setActArgs] = createSignal('');
  const [actCwd, setActCwd] = createSignal('');
  const [actToolId, setActToolId] = createSignal('');
  const [actDelayMs, setActDelayMs] = createSignal('500');
  const [actDetached, setActDetached] = createSignal(false);
  const [actTrack, setActTrack] = createSignal(true);
  const [actAuto, setActAuto] = createSignal(true);
  const [discoverMsg, setDiscoverMsg] = createSignal('');
  const [discoverFound, setDiscoverFound] = createSignal<boolean | null>(null);

  const applyDefaultsForType = (t: StackActionType): void => {
    setActType(t);
    setDiscoverMsg('');
    setDiscoverFound(null);
    if (local.editingAction === null) {
      if (t === 'cli' || t === 'tool') {
        setActDetached(false);
        setActTrack(true);
      } else if (t === 'binary') {
        setActDetached(true);
        setActTrack(true);
      }
    }
  };

  const resetFields = (): void => {
    setActName('');
    setActType('cli');
    setActTarget('');
    setActArgs('');
    setActCwd('');
    setActToolId(store.state.tools()[0]?.id ?? '');
    setActDelayMs('500');
    setActDetached(false);
    setActTrack(true);
    setActAuto(true);
    setDiscoverMsg('');
    setDiscoverFound(null);
  };

  createEffect(() => {
    const ac = local.editingAction;
    if (ac === null) {
      resetFields();
      return;
    }
    const cfg = parseConfigJSON(ac.config_json);
    setActName(ac.name);
    setActType(toStackActionType(ac.action_type));
    setActTarget(cfg.target);
    setActArgs(cfg.args);
    setActCwd(cfg.working_directory);
    setActToolId(cfg.tool_id);
    setActDelayMs(String(cfg.duration_ms));
    setActDetached(ac.detached);
    setActTrack(ac.track_process);
    setActAuto(ac.auto_launch);
    setDiscoverMsg('');
    setDiscoverFound(null);
  });

  const handleBrowse = async (kind: 'file' | 'dir'): Promise<void> => {
    const res = await api.qrPickPaths(kind, local.repoPath ?? '');
    if (res.isOk() && res.value.length > 0) {
      const p = res.value[0] ?? '';
      setActTarget(p);
      if (actName().trim() === '') {
        setActName(p.replaceAll('\\', '/').split('/').at(-1) ?? p);
      }
    }
  };

  const handleBrowseCwd = async (): Promise<void> => {
    const res = await api.qrPickPaths('dir', actCwd() || (local.repoPath ?? ''));
    if (res.isOk() && res.value.length > 0) {
      setActCwd(res.value[0] ?? '');
    }
  };

  const handleTest = async (): Promise<void> => {
    const cmd =
      actType() === 'tool'
        ? (store.state.tools().find((t) => t.id === actToolId())?.template ?? actTarget())
        : actTarget();
    const res = await store.actions.discoverExecutable(cmd, actCwd());
    setDiscoverFound(res.found);
    setDiscoverMsg(res.message);
  };

  const handleSave = async (): Promise<void> => {
    const name = actName().trim();
    if (name === '') {
      toast.error('Action name is required');
      return;
    }
    const type = actType();
    const configPayload: Record<string, unknown> = {
      target: actTarget().trim(),
      raw_args: actArgs().trim(),
      working_directory: actCwd().trim(),
      duration_ms: Number.parseInt(actDelayMs(), 10) || 500,
    };
    if (type === 'tool') {
      configPayload.tool_id = actToolId();
      configPayload.placeholder_values = {
        target: actTarget().trim(),
        args: actArgs().trim(),
      };
    }

    const saved = await store.actions.upsertStackAction({
      id: local.editingAction?.id ?? '',
      stack_id: local.stackId,
      name,
      action_type: type,
      config_json: JSON.stringify(configPayload),
      detached: actDetached(),
      track_process: actTrack(),
      auto_launch: actAuto(),
    });
    if (saved !== null) {
      resetFields();
      local.onSaved();
    }
  };

  return (
    <div class="flex flex-col gap-3 rounded-card border border-line bg-panel/40 p-3.5">
      <div class="flex items-center justify-between">
        <span class="text-label">
          {local.editingAction !== null ? 'Edit Action Step' : 'Add Action Step'}
        </span>
        <Show when={local.editingAction !== null}>
          <Button
            variant="ghost"
            size="sm"
            type="button"
            onClick={() => local.onCancelEdit()}
            class="cursor-pointer rounded-control px-1.5 py-0.5 text-body text-accent-text hover:underline"
          >
            New step instead
          </Button>
        </Show>
      </div>

      <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <div class="flex flex-col gap-1">
          <label class="text-meta" for="wl-step-name">
            Step Name
          </label>
          <Input
            id="wl-step-name"
            value={actName()}
            onInput={(e) => setActName(e.currentTarget.value)}
            placeholder="e.g. Logger Dev Server"
            aria-label="Action step name"
          />
        </div>
        <div class="flex flex-col gap-1">
          <label class="text-meta">Step Type</label>
          <SelectField
            value={actType()}
            onChange={(v) => applyDefaultsForType(toStackActionType(v))}
            aria-label="Action step type"
            options={ACTION_TYPE_OPTIONS}
          />
        </div>
      </div>

      <Show when={actType() === 'tool'}>
        <div class="flex flex-col gap-1">
          <label class="text-meta">Saved Tool Preset</label>
          <SelectField
            value={actToolId()}
            onChange={setActToolId}
            aria-label="Tool preset"
            options={store.state.tools().map((t) => ({ value: t.id, label: t.name }))}
          />
        </div>
      </Show>

      <Show
        when={actType() !== 'delay'}
        fallback={
          <div class="flex flex-col gap-1">
            <label class="text-meta" for="wl-step-delay">
              Delay (ms)
            </label>
            <Input
              id="wl-step-delay"
              type="number"
              value={actDelayMs()}
              onInput={(e) => setActDelayMs(e.currentTarget.value)}
              placeholder="e.g. 1000"
              aria-label="Delay duration in milliseconds"
            />
          </div>
        }
      >
        <div class="flex flex-col gap-1">
          <label class="text-meta" for="wl-step-target">
            {actType() === 'tool' ? 'Target Path / Argument' : 'Command or Executable'}
          </label>
          <div class="flex items-center gap-2">
            <Input
              id="wl-step-target"
              value={actTarget()}
              onInput={(e) => setActTarget(e.currentTarget.value)}
              placeholder={
                actType() === 'cli' ? 'e.g. bun run dev' : actionTargetPlaceholder(actType())
              }
              aria-label="Action target"
              class="flex-1 text-code"
            />
            <Show when={actType() === 'binary' || actType() === 'file'}>
              <Button variant="outline" size="sm" onClick={() => void handleBrowse('file')}>
                File…
              </Button>
            </Show>
            <Show when={actType() === 'dir' || actType() === 'tool'}>
              <Button variant="outline" size="sm" onClick={() => void handleBrowse('dir')}>
                Folder…
              </Button>
            </Show>
            <Show when={actType() === 'binary' || actType() === 'cli' || actType() === 'tool'}>
              <Button variant="secondary" size="sm" onClick={() => void handleTest()}>
                Test
              </Button>
            </Show>
          </div>
          <Show when={discoverMsg() !== ''}>
            <p class={discoverStatusClass(discoverFound())}>{discoverMsg()}</p>
          </Show>
        </div>
      </Show>

      <Show when={actType() === 'binary' || actType() === 'cli' || actType() === 'tool'}>
        <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <div class="flex flex-col gap-1">
            <label class="text-meta" for="wl-step-args">
              Arguments (optional)
            </label>
            <Input
              id="wl-step-args"
              value={actArgs()}
              onInput={(e) => setActArgs(e.currentTarget.value)}
              placeholder="e.g. --port 3000"
              aria-label="Action arguments"
              class="text-code"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label class="text-meta" for="wl-step-cwd">
              Working Directory (optional)
            </label>
            <div class="flex items-center gap-2">
              <Input
                id="wl-step-cwd"
                value={actCwd()}
                onInput={(e) => setActCwd(e.currentTarget.value)}
                placeholder="e.g. C:\\Arbeit\\project"
                aria-label="Action working directory"
                class="flex-1 text-code"
              />
              <Button
                variant="outline"
                size="icon"
                aria-label="Browse working directory"
                onClick={() => void handleBrowseCwd()}
                class="size-9 shrink-0"
              >
                <span class="i-mdi-folder-open-outline size-4" aria-hidden="true" />
              </Button>
            </div>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-4 pt-0.5 text-body text-fg">
          <Checkbox
            size="sm"
            checked={actDetached()}
            onChange={(checked) => setActDetached(checked)}
            label="Detached (untracked background GUI)"
          />
          <Checkbox
            size="sm"
            checked={actTrack()}
            onChange={(checked) => setActTrack(checked)}
            label="Track PID & Logs (allow Stop)"
          />
          <Checkbox
            size="sm"
            checked={actAuto()}
            onChange={(checked) => setActAuto(checked)}
            label="Auto-launch on Start Stack"
          />
        </div>
      </Show>

      <div class="flex justify-end gap-2 pt-1">
        <Show when={local.editingAction !== null}>
          <Button variant="ghost" size="sm" onClick={() => local.onCancelEdit()}>
            Cancel
          </Button>
        </Show>
        <Button variant="primary" size="sm" onClick={() => void handleSave()}>
          {local.editingAction !== null ? 'Update Step' : 'Add Step'}
        </Button>
      </div>
    </div>
  );
}
