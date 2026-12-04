import { For, Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import { api } from '../../lib/api';
import { writeClipboardText } from '../../lib/clipboard';
import type { FlowNode, GitHooksStatusInfo } from '../../types/flow';
import { FlowManualInputsEditor } from './flow-manual-inputs-editor';

export interface FlowTriggerConfigFieldsProps {
  readonly node: FlowNode;
  readonly workflowSlug?: string;
  readonly repoPath?: string;
  readonly webhookBaseUrl?: string;
  readonly gitHooksStatus?: GitHooksStatusInfo | null;
  readonly onUpdateConfig: (next: Record<string, unknown>) => void;
  readonly onInstallGitHooks?: () => void;
  readonly onTestFire?: (nodeId: string) => void;
}

const GIT_HOOK_EVENTS = [
  'pre-commit',
  'post-commit',
  'pre-push',
  'post-checkout',
  'post-merge',
] as const;

const WATCH_EVENTS = ['write', 'create', 'remove'] as const;
const WEBHOOK_METHODS = ['POST', 'GET', 'PUT', 'PATCH', 'DELETE'] as const;
const FABRIK_EVENTS = [
  'issue.created',
  'issue.ready',
  'issue.claimed',
  'issue.closed',
  'canvas.thought_created',
  'canvas.decision_made',
] as const;

const CRON_PRESETS: readonly { readonly label: string; readonly expr: string }[] = [
  { label: 'Every 15m', expr: '*/15 * * * *' },
  { label: 'Hourly', expr: '0 * * * *' },
  { label: 'Daily 02:00', expr: '0 2 * * *' },
  { label: 'Weekdays 09:00', expr: '0 9 * * 1-5' },
];

function strVal(cfg: Readonly<Record<string, unknown>> | undefined, key: string, fb = ''): string {
  const v = cfg?.[key];
  if (typeof v === 'string') return v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  return fb;
}

function boolVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fb = false,
): boolean {
  const v = cfg?.[key];
  return typeof v === 'boolean' ? v : fb;
}

function strSliceVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
): readonly string[] {
  const v = cfg?.[key];
  if (!Array.isArray(v)) return [];
  return v.filter((item): item is string => typeof item === 'string');
}

function parseLinesOrComma(raw: string): string[] {
  return raw
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function generateRandomSecret(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export function FlowTriggerConfigFields(props: FlowTriggerConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, [
    'node',
    'workflowSlug',
    'repoPath',
    'webhookBaseUrl',
    'gitHooksStatus',
    'onUpdateConfig',
    'onInstallGitHooks',
    'onTestFire',
  ]);
  const [cronPreview, setCronPreview] = createSignal<readonly string[]>([]);
  const [cronError, setCronError] = createSignal<string | null>(null);

  const updateKey = (key: string, value: unknown): void => {
    local.onUpdateConfig({ ...local.node.config, [key]: value });
  };

  const toggleInSlice = (key: string, item: string, checked: boolean): void => {
    const cur = strSliceVal(local.node.config, key);
    if (!checked) {
      updateKey(
        key,
        cur.filter((x) => x !== item),
      );
      return;
    }
    updateKey(key, cur.includes(item) ? [...cur] : [...cur, item]);
  };

  createEffect(() => {
    if (local.node.kind !== 'trigger.schedule') {
      setCronPreview([]);
      setCronError(null);
      return;
    }
    const expr = strVal(local.node.config, 'cron', '').trim();
    const tz = strVal(local.node.config, 'timezone', 'Local').trim() || 'Local';
    if (!expr) {
      setCronPreview([]);
      setCronError(null);
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void api.canvasPreviewCron(expr, tz, 3).then((res) => {
      if (cancelled) return;
      if (res.isOk()) {
        setCronPreview(res.value);
        setCronError(null);
      } else {
        setCronPreview([]);
        setCronError(res.error.message);
      }
    });
  });

  const webhookPath = () => {
    const raw = strVal(local.node.config, 'path', local.workflowSlug || 'hook').trim();
    const cleaned = raw.replace(/^\/+/, '').replace(/^hooks\//, '');
    return `/hooks/${cleaned || local.workflowSlug || 'hook'}`;
  };
  const fullWebhookUrl = () => {
    const base = local.webhookBaseUrl?.trim() || 'http://127.0.0.1:<port>';
    return `${base}${webhookPath()}`;
  };

  return (
    <div class="flex flex-col gap-3">
      <Show when={local.node.kind === 'trigger.manual'}>
        <FlowManualInputsEditor
          config={local.node.config}
          onUpdateInputs={(next) => updateKey('inputs', next)}
        />
      </Show>

      <Show when={local.node.kind === 'trigger.git_hook' || local.node.kind === 'trigger.git_diff'}>
        <div class="flex flex-col gap-1.5">
          <span class="text-body-strong text-fg">Git Hook Events</span>
          <div class="grid grid-cols-2 gap-1.5">
            <For each={GIT_HOOK_EVENTS}>
              {(ev) => (
                <Checkbox
                  size="sm"
                  checked={strSliceVal(local.node.config, 'events').includes(ev)}
                  onChange={(checked) => toggleInSlice('events', ev, checked)}
                  label={ev}
                />
              )}
            </For>
          </div>
        </div>
        <FormField label="Branches (comma or line-separated globs)">
          <Input
            value={strSliceVal(local.node.config, 'branches').join(', ')}
            placeholder="main, feat/*"
            onInput={(e) => updateKey('branches', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <FormField label="Ignore Branches">
          <Input
            value={strSliceVal(local.node.config, 'branches_ignore').join(', ')}
            placeholder="wip/*"
            onInput={(e) => updateKey('branches_ignore', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <FormField label="Paths Include (globs)">
          <Textarea
            rows={2}
            class="text-code"
            value={strSliceVal(local.node.config, 'paths').join('\n')}
            placeholder="cli/**/*.go"
            onInput={(e) => updateKey('paths', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <FormField label="Paths Ignore (globs)">
          <Textarea
            rows={2}
            class="text-code"
            value={strSliceVal(local.node.config, 'paths_ignore').join('\n')}
            placeholder="docs/**&#10;*.md"
            onInput={(e) => updateKey('paths_ignore', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <Switch
          size="sm"
          checked={boolVal(local.node.config, 'blocking', false)}
          onChange={(checked) => updateKey('blocking', checked)}
          label="Blocking hook (abort git commit/push on failure)"
        />
        <Show when={local.repoPath && local.onInstallGitHooks}>
          <div class="flex items-center justify-between gap-2 rounded-control border border-card-line bg-card px-2.5 py-1.5">
            <Badge variant={local.gitHooksStatus?.all_synced ? 'success' : 'warning'}>
              {local.gitHooksStatus?.all_synced ? 'Hooks synced' : 'Hooks need install'}
            </Badge>
            <Button size="sm" variant="outline" onClick={() => local.onInstallGitHooks?.()}>
              Install / Sync Hooks
            </Button>
          </div>
        </Show>
      </Show>

      <Show when={local.node.kind === 'trigger.file_watch'}>
        <FormField label="Watch Paths (globs, one per line)">
          <Textarea
            rows={3}
            class="text-code"
            value={strSliceVal(local.node.config, 'paths').join('\n')}
            placeholder="**/*.go&#10;**/*.ts"
            onInput={(e) => updateKey('paths', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <FormField label="Ignore Paths (globs, one per line)">
          <Textarea
            rows={2}
            class="text-code"
            value={strSliceVal(local.node.config, 'ignore').join('\n')}
            placeholder=".git/**&#10;node_modules/**&#10;dist/**"
            onInput={(e) => updateKey('ignore', parseLinesOrComma(e.currentTarget.value))}
          />
        </FormField>
        <div class="flex flex-col gap-1.5">
          <span class="text-body-strong text-fg">File Events</span>
          <div class="flex flex-wrap gap-3">
            <For each={WATCH_EVENTS}>
              {(ev) => (
                <Checkbox
                  size="sm"
                  checked={
                    strSliceVal(local.node.config, 'events').length === 0
                      ? ev !== 'remove'
                      : strSliceVal(local.node.config, 'events').includes(ev)
                  }
                  onChange={(checked) => toggleInSlice('events', ev, checked)}
                  label={ev}
                />
              )}
            </For>
          </div>
        </div>
        <FormField label="Debounce (ms)">
          <Input
            type="number"
            min="250"
            max="60000"
            value={strVal(local.node.config, 'debounce_ms', '1500')}
            onInput={(e) => updateKey('debounce_ms', Number(e.currentTarget.value) || 1500)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'trigger.schedule'}>
        <div class="flex flex-wrap gap-1">
          <For each={CRON_PRESETS}>
            {(preset) => (
              <Button size="sm" variant="outline" onClick={() => updateKey('cron', preset.expr)}>
                {preset.label}
              </Button>
            )}
          </For>
        </div>
        <FormField label="Cron Expression (5-field or @every 5m)" error={cronError()}>
          <Input
            class="text-code"
            value={strVal(local.node.config, 'cron', '')}
            placeholder="0 2 * * *"
            onInput={(e) => updateKey('cron', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Timezone">
          <Input
            value={strVal(local.node.config, 'timezone', 'Local')}
            placeholder="Local or UTC"
            onInput={(e) => updateKey('timezone', e.currentTarget.value)}
          />
        </FormField>
        <Checkbox
          size="sm"
          checked={boolVal(local.node.config, 'skip_if_dirty', false)}
          onChange={(checked) => updateKey('skip_if_dirty', checked)}
          label="Skip scheduled run if git working tree is dirty"
        />
        <Show when={cronPreview().length > 0}>
          <div class="flex flex-col gap-1 rounded-control border border-card-line bg-card p-2">
            <span class="text-label">Next 3 Scheduled Runs</span>
            <For each={cronPreview()}>{(ts) => <span class="text-code text-muted">{ts}</span>}</For>
          </div>
        </Show>
      </Show>

      <Show when={local.node.kind === 'trigger.webhook_event'}>
        <FormField label="Endpoint Path">
          <Input
            class="text-code"
            value={strVal(local.node.config, 'path', webhookPath())}
            placeholder="/hooks/my-flow"
            onInput={(e) => updateKey('path', e.currentTarget.value)}
          />
        </FormField>
        <div class="flex flex-col gap-1.5">
          <span class="text-body-strong text-fg">HTTP Methods</span>
          <div class="flex flex-wrap gap-3">
            <For each={WEBHOOK_METHODS}>
              {(method) => (
                <Checkbox
                  size="sm"
                  checked={
                    strSliceVal(local.node.config, 'methods').length === 0
                      ? method === 'POST'
                      : strSliceVal(local.node.config, 'methods').includes(method)
                  }
                  onChange={(checked) => toggleInSlice('methods', method, checked)}
                  label={method}
                />
              )}
            </For>
          </div>
        </div>
        <FormField label="Secret (Bearer or HMAC X-Hub-Signature-256)">
          <div class="flex items-center gap-1.5">
            <Input
              class="flex-1 text-code"
              value={strVal(local.node.config, 'secret', '')}
              placeholder="Optional secret…"
              onInput={(e) => updateKey('secret', e.currentTarget.value)}
            />
            <Button
              size="sm"
              variant="outline"
              onClick={() => updateKey('secret', generateRandomSecret())}
            >
              Generate
            </Button>
          </div>
        </FormField>
        <div class="flex flex-col gap-1.5 rounded-control border border-card-line bg-card p-2">
          <span class="text-label">Local Endpoint</span>
          <code class="break-all text-code text-fg">{fullWebhookUrl()}</code>
          <div class="flex flex-wrap gap-1.5">
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                void writeClipboardText(fullWebhookUrl()).then(() => toast.success('Copied URL'))
              }
            >
              Copy URL
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                const sec = strVal(local.node.config, 'secret', '');
                const authHdr = sec ? ` -H "Authorization: Bearer ${sec}"` : '';
                const curl = `curl -X POST "${fullWebhookUrl()}" -H "Content-Type: application/json"${authHdr} -d '{"event":"manual"}'`;
                void writeClipboardText(curl).then(() => toast.success('Copied curl command'));
              }}
            >
              Copy curl
            </Button>
          </div>
        </div>
      </Show>

      <Show
        when={
          local.node.kind === 'trigger.fabrik_event' ||
          local.node.kind === 'trigger.issue_ready' ||
          local.node.kind === 'trigger.canvas_thought'
        }
      >
        <div class="flex flex-col gap-1.5">
          <span class="text-body-strong text-fg">Fabrik Domain Events</span>
          <div class="flex flex-col gap-1">
            <For each={FABRIK_EVENTS}>
              {(ev) => (
                <Checkbox
                  size="sm"
                  checked={
                    strSliceVal(local.node.config, 'events').length === 0
                      ? (local.node.kind === 'trigger.canvas_thought' &&
                          ev === 'canvas.thought_created') ||
                        (local.node.kind !== 'trigger.canvas_thought' && ev === 'issue.ready')
                      : strSliceVal(local.node.config, 'events').includes(ev)
                  }
                  onChange={(checked) => toggleInSlice('events', ev, checked)}
                  label={ev}
                />
              )}
            </For>
          </div>
        </div>
        <FormField label="Issue Kind Filter (optional)">
          <SelectField
            aria-label="Issue kind filter"
            value={strVal(local.node.config, 'issue_kind', '')}
            options={[
              { value: '', label: 'Any issue kind' },
              { value: 'task', label: 'task' },
              { value: 'bug', label: 'bug' },
              { value: 'feature', label: 'feature' },
              { value: 'chore', label: 'chore' },
              { value: 'epic', label: 'epic' },
            ]}
            onChange={(v) => updateKey('issue_kind', v)}
          />
        </FormField>
        <FormField label="Max Priority (0 = critical .. 4 = backlog)">
          <Input
            type="number"
            min="0"
            max="4"
            value={strVal(local.node.config, 'max_priority', '4')}
            onInput={(e) => updateKey('max_priority', Number(e.currentTarget.value) || 0)}
          />
        </FormField>
      </Show>

      <Show when={local.onTestFire}>
        <Button size="sm" variant="outline" onClick={() => local.onTestFire?.(local.node.id)}>
          <span class="i-mdi-lightning-bolt-outline size-3.5" aria-hidden="true" />
          <span>Test Fire Trigger</span>
        </Button>
      </Show>
    </div>
  );
}
