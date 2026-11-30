import { createEffect, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { cn } from '../../lib/utils';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import type { QuickReachStack } from '../../types/quick-reach';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';
import { FormField } from '../ui/form-field';

export interface WorkspaceLauncherVarsTabProps {
  readonly stacks: readonly QuickReachStack[];
  readonly selectedStackId: string;
}

export function WorkspaceLauncherVarsTab(props: WorkspaceLauncherVarsTabProps): JSX.Element {
  const [local] = splitProps(props, ['stacks', 'selectedStackId']);
  const store = useQuickReachStore();

  const [scopeId, setScopeId] = createSignal('');
  const [varKey, setVarKey] = createSignal('');
  const [varValue, setVarValue] = createSignal('');
  const [isSecret, setIsSecret] = createSignal(false);

  createEffect(() => {
    setScopeId(local.selectedStackId);
  });

  const handleAddVar = async (): Promise<void> => {
    if (varKey().trim() === '') {
      toast.error('Variable key is required');
      return;
    }
    const saved = await store.actions.upsertVariable({
      stack_id: scopeId(),
      key: varKey().trim(),
      value: varValue(),
      is_secret: isSecret(),
      enabled: true,
    });
    if (saved !== null) {
      setVarKey('');
      setVarValue('');
      setIsSecret(false);
    }
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-1">
      <p class="text-meta">
        Define variables referenced as <code class="font-mono">{'${KEY}'}</code> in actions or
        shortcuts. Stack-scoped variables override Global variables. Secrets are redacted in logs.
      </p>

      <div class="grid grid-cols-1 gap-2.5 rounded-card border border-line bg-panel/40 p-3 sm:grid-cols-[11rem_1fr_1fr_auto_auto]">
        <SelectField
          value={scopeId()}
          onChange={setScopeId}
          aria-label="Variable scope"
          options={[
            { value: '', label: 'Global (all)' },
            ...local.stacks.map((s) => ({ value: s.id, label: `Stack: ${s.name}` })),
          ]}
        />
        <Input
          value={varKey()}
          onInput={(e) => setVarKey(e.currentTarget.value)}
          placeholder="KEY (e.g. PRINT_HERE_PATH)"
          aria-label="Variable key"
          class="text-code"
        />
        <Input
          type={isSecret() ? 'password' : 'text'}
          value={varValue()}
          onInput={(e) => setVarValue(e.currentTarget.value)}
          placeholder="Value"
          aria-label="Variable value"
          class="text-code"
        />
        <Checkbox
          size="sm"
          checked={isSecret()}
          onChange={(checked) => setIsSecret(checked)}
          label="Secret"
          class="px-1"
        />
        <Button variant="primary" size="sm" onClick={() => void handleAddVar()}>
          Save Var
        </Button>
      </div>

      <ul class="flex flex-col gap-1.5">
        <For each={store.state.variables()}>
          {(entry) => {
            const stackName = (): string =>
              entry.stack_id === ''
                ? 'Global'
                : (local.stacks.find((s) => s.id === entry.stack_id)?.name ?? entry.stack_id);
            return (
              <li class="flex items-center gap-2 rounded-card border border-card-line bg-card px-3 py-2 text-body">
                <span class="rounded-pill border border-line bg-panel px-2 py-0.5 text-meta">
                  {stackName()}
                </span>
                <span class="font-mono font-semibold text-fg">${`{${entry.key}}`}</span>
                <span class="min-w-0 flex-1 truncate font-mono text-muted">
                  {entry.is_secret ? '••••••••' : entry.value}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    void store.actions.upsertVariable({ ...entry, enabled: !entry.enabled })
                  }
                  class="h-7 px-2 text-body"
                >
                  {entry.enabled ? 'Enabled' : 'Disabled'}
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={`Delete variable ${entry.key}`}
                  onClick={() => void store.actions.deleteVariable(entry.id)}
                  class="size-7 hover:text-danger"
                >
                  <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
                </Button>
              </li>
            );
          }}
        </For>
      </ul>
    </div>
  );
}

export function WorkspaceLauncherToolsTab(): JSX.Element {
  const store = useQuickReachStore();

  const [toolName, setToolName] = createSignal('');
  const [toolType, setToolType] = createSignal<'cli' | 'binary'>('cli');
  const [template, setTemplate] = createSignal('');
  const [extraDirs, setExtraDirs] = createSignal(store.state.prefs().extra_path_dirs.join('; '));
  const [discoverMsg, setDiscoverMsg] = createSignal('');

  const handleSaveTool = async (): Promise<void> => {
    if (toolName().trim() === '' || template().trim() === '') {
      toast.error('Tool name and command/binary are required');
      return;
    }
    const saved = await store.actions.upsertTool({
      name: toolName().trim(),
      tool_type: toolType(),
      template: template().trim(),
      category: 'Custom',
    });
    if (saved !== null) {
      setToolName('');
      setTemplate('');
      setDiscoverMsg('');
    }
  };

  const handleSaveExtraDirs = (): void => {
    const parsed = extraDirs()
      .split(/[;\n]/u)
      .map((s) => s.trim())
      .filter((s) => s.length > 0);
    store.actions.setExtraPathDirs(parsed);
    toast.success('Extra PATH directories saved to SQLite');
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-1">
      <div class="flex flex-col gap-1.5 rounded-card border border-line bg-panel/40 p-3">
        <FormField
          label="Extra Executable Search Directories (semicolon-separated)"
          for="wl-extra-paths"
          labelClass="text-body font-medium text-fg"
        >
          <div class="flex items-center gap-2">
            <Input
              id="wl-extra-paths"
              value={extraDirs()}
              onInput={(e) => setExtraDirs(e.currentTarget.value)}
              placeholder="C:\Tools; C:\Users\me\.local\bin"
              class="flex-1 text-code"
            />
            <Button variant="secondary" size="sm" onClick={handleSaveExtraDirs}>
              Save Paths
            </Button>
          </div>
        </FormField>
      </div>

      <div class="grid grid-cols-1 gap-2.5 rounded-card border border-line bg-panel/40 p-3 sm:grid-cols-[1fr_8rem_1fr_auto_auto]">
        <Input
          value={toolName()}
          onInput={(e) => setToolName(e.currentTarget.value)}
          placeholder="Tool name (e.g. Eclipse)"
          aria-label="Tool name"
        />
        <SelectField
          value={toolType()}
          onChange={(v) => setToolType(v === 'binary' ? 'binary' : 'cli')}
          aria-label="Tool type"
          options={[
            { value: 'cli', label: 'CLI' },
            { value: 'binary', label: 'Binary' },
          ]}
        />
        <Input
          value={template()}
          onInput={(e) => setTemplate(e.currentTarget.value)}
          placeholder="Command or full .exe path"
          aria-label="Tool command or path"
          class="text-code"
        />
        <Button
          variant="outline"
          size="sm"
          onClick={() =>
            void store.actions.discoverExecutable(template()).then((r) => setDiscoverMsg(r.message))
          }
        >
          Test
        </Button>
        <Button variant="primary" size="sm" onClick={() => void handleSaveTool()}>
          Add Tool
        </Button>
      </div>
      <Show when={discoverMsg() !== ''}>
        <p class="text-meta">{discoverMsg()}</p>
      </Show>

      <ul class="flex flex-col gap-1.5">
        <For each={store.state.tools()}>
          {(tool) => (
            <li class="flex items-center gap-2 rounded-card border border-card-line bg-card px-3 py-2 text-body">
              <span class={cn(tool.icon, 'size-4 shrink-0 text-muted')} aria-hidden="true" />
              <div class="min-w-0 flex-1">
                <p class="font-medium text-fg">{tool.name}</p>
                <p class="truncate text-code text-muted">{tool.template || '(custom)'}</p>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() =>
                  void store.actions
                    .discoverExecutable(tool.template)
                    .then((r) => toast.message(r.message))
                }
                class="h-7 px-2 text-body"
              >
                Verify
              </Button>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Delete tool ${tool.name}`}
                onClick={() => void store.actions.deleteTool(tool.id)}
                class="size-7 hover:text-danger"
              >
                <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
              </Button>
            </li>
          )}
        </For>
      </ul>
    </div>
  );
}
