import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import type { CanvasConfigPublic, CanvasDecisionModelTest } from '../../types/canvas';
import {
  DECISION_MODEL_OPTIONS,
  GEMINI_MODEL_META,
  HOSTED_MODELS,
  JEV_MODEL_META,
  modelDraftOf,
  type DecisionModelDraft,
  type DecisionModelSavePatch,
  type HostedDecisionModelKey,
  type HostedModelMeta,
} from './decision-models-meta';
import { HighlightText, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';

export type { DecisionModelSavePatch, HostedDecisionModelKey };

export function DecisionModelsCard(props: {
  readonly config: CanvasConfigPublic;
  readonly saving: boolean;
  readonly onSave: (patch: DecisionModelSavePatch) => Promise<unknown>;
}): JSX.Element {
  const [local] = splitProps(props, ['config', 'saving', 'onSave']);
  const search = useSettingsSearch();
  const [activeKey, setActiveKey] = createSignal<HostedDecisionModelKey>('jev');
  const [modelIdDraft, setModelIdDraft] = createSignal('');
  const [endpointDraft, setEndpointDraft] = createSignal('');
  const [envDraft, setEnvDraft] = createSignal('');
  const [thresholdDraft, setThresholdDraft] = createSignal('0.65');
  const [floorDraft, setFloorDraft] = createSignal('0.70');
  const [timeoutDraft, setTimeoutDraft] = createSignal('15000');
  const [apiKeyDraft, setApiKeyDraft] = createSignal('');

  const testMachine = createAsyncDecisionPreset<HostedDecisionModelKey, CanvasDecisionModelTest>({
    id: 'decision-models:test',
    run: async (modelKey) => {
      const res = await api.canvasTestDecisionModel(modelKey);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null && snap.context.input !== null) {
        if (snap.context.data.ok) {
          toast.success(`${snap.context.input} ok (${snap.context.data.latency_ms}ms)`);
        } else {
          toast.error(`${snap.context.input}: ${snap.context.data.message ?? 'connection failed'}`);
        }
      } else if (entry.eventType === '$ERR' && snap.context.error !== null) {
        toast.error(`Decision model test failed: ${snap.context.error}`);
      }
    },
  });

  const testing = (): boolean =>
    testMachine.status() === 'loading' || testMachine.status() === 'revalidating';
  const testResult = (): CanvasDecisionModelTest | null => testMachine.context().data;

  const activeMeta = (): HostedModelMeta =>
    activeKey() === 'gemini-decision-2' ? GEMINI_MODEL_META : JEV_MODEL_META;

  const activeModel = (): DecisionModelDraft => modelDraftOf(local.config, activeMeta());

  const matchingHostedTabs = createMemo(() => {
    const q = search.query().trim();
    const out = new Set<HostedDecisionModelKey>();
    if (q === '') return out;
    for (const meta of HOSTED_MODELS) {
      if (
        matchesSearchQuery(
          q,
          meta.title,
          meta.key,
          meta.defaultModelId,
          meta.defaultEndpoint,
          meta.defaultEnv,
          'enabled API key Model ID Endpoint Env variable fallback Thresholds timeout Noul confidence',
        )
      ) {
        out.add(meta.key);
      }
    }
    return out;
  });

  createEffect(() => {
    const matches = matchingHostedTabs();
    if (matches.size > 0 && !matches.has(activeKey())) {
      const first = HOSTED_MODELS.find((m) => matches.has(m.key));
      if (first !== undefined) {
        setActiveKey(first.key);
      }
    }
  });

  createEffect(() => {
    const tab = search.selected()?.decisionTab;
    if (tab) setActiveKey(tab);
  });
  createEffect(() => {
    const model = activeModel();
    setModelIdDraft(model.model_id);
    setEndpointDraft(model.endpoint);
    setEnvDraft(model.api_key_env);
    setThresholdDraft(String(model.noul_type1_threshold));
    setFloorDraft(String(model.confidence_floor));
    setTimeoutDraft(String(model.timeout_ms));
    setApiKeyDraft('');
    testMachine.send({ type: 'RESET' });
  });

  const defaultModel = (): string => local.config.decision?.default_model ?? 'local';
  const autoFallback = (): boolean => local.config.decision?.auto_fallback_to_local ?? true;
  const autoScore = (): boolean => local.config.rubric?.auto_score_options_with_model ?? true;
  const hasQuery = (): boolean => search.query().trim() !== '';

  const saveModelFields = (): void => {
    const threshold = Number.parseFloat(thresholdDraft().trim());
    const floor = Number.parseFloat(floorDraft().trim());
    const timeout = Number.parseInt(timeoutDraft().trim(), 10);
    if (!Number.isFinite(threshold) || threshold <= 0 || threshold > 1) {
      toast.error('Type-1 threshold must be between 0 and 1.');
      return;
    }
    if (!Number.isFinite(floor) || floor <= 0 || floor > 1) {
      toast.error('Confidence floor must be between 0 and 1.');
      return;
    }
    if (!Number.isFinite(timeout) || timeout <= 0) {
      toast.error('Timeout (ms) must be a positive integer.');
      return;
    }
    void local
      .onSave({
        modelUpdate: {
          key: activeKey(),
          model_id: modelIdDraft().trim(),
          endpoint: endpointDraft().trim(),
          api_key_env: envDraft().trim(),
          noul_type1_threshold: threshold,
          confidence_floor: floor,
          timeout_ms: timeout,
        },
      })
      .then(() => {
        toast.success(`${activeMeta().title} settings saved`);
      });
  };

  const saveApiKey = (): void => {
    const raw = apiKeyDraft().trim();
    if (raw === '') return;
    const key = activeKey();
    void local.onSave({ apiKeyUpdates: { [key]: raw } }).then(() => {
      setApiKeyDraft('');
      toast.success(`${activeMeta().title} API key saved`);
    });
  };

  const clearApiKey = (): void => {
    const key = activeKey();
    void local.onSave({ clearApiKeys: { [key]: true } }).then(() => {
      setApiKeyDraft('');
      toast.success(`${activeMeta().title} stored API key cleared`);
    });
  };

  const runTest = (modelKey: HostedDecisionModelKey): void => {
    testMachine.send({ type: 'LOAD', input: modelKey });
  };

  return (
    <div class="flex flex-col gap-4" data-testid="settings-decision-models">
      <div>
        <GroupLabel>Decision Models &amp; Rubric</GroupLabel>
        <SettingCard>
          <SettingRow
            label="Default decision model"
            hint="Used for D01 Type-1/Type-2 classification and trade-off scoring"
            searchKeywords={DECISION_MODEL_OPTIONS.map((o) => o.label).join(' ')}
          >
            <SelectField
              value={defaultModel()}
              onChange={(value) => {
                void local.onSave({ default_model: value }).then(() => {
                  toast.success(`Default decision model: ${value}`);
                });
              }}
              options={DECISION_MODEL_OPTIONS}
              disabled={local.saving}
              aria-label="Default decision model"
              class="w-72"
            />
          </SettingRow>
          <SettingRow
            label="Auto-fallback to local"
            hint="Use local graph/heuristic classifier when hosted model is unkeyed or fails"
          >
            <Switch
              checked={autoFallback()}
              disabled={local.saving}
              aria-label="Toggle auto-fallback to local"
              onChange={(next) => {
                void local.onSave({ auto_fallback_to_local: next });
              }}
            />
          </SettingRow>
          <SettingRow
            label="Auto-score matrix options"
            hint="Suggest 1..5 trade-off scores for candidate branches using hosted decision model"
          >
            <Switch
              checked={autoScore()}
              disabled={local.saving}
              aria-label="Toggle auto-score matrix options"
              onChange={(next) => {
                void local.onSave({ auto_score_options_with_model: next });
              }}
            />
          </SettingRow>
        </SettingCard>
      </div>

      <div>
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <Tabs
            value={activeKey()}
            onChange={(next) => {
              const target = HOSTED_MODELS.find((entry) => entry.key === next);
              if (target !== undefined) {
                setActiveKey(target.key);
              }
            }}
          >
            <TabsList
              aria-label="Hosted decision models"
              class="max-w-full overflow-x-auto no-scrollbar"
            >
              <For each={HOSTED_MODELS}>
                {(entry) => {
                  const draft = (): DecisionModelDraft => modelDraftOf(local.config, entry);
                  const ready = (): boolean => draft().enabled && draft().api_key_set;
                  const matchesSearch = (): boolean =>
                    hasQuery() && matchingHostedTabs().has(entry.key);
                  return (
                    <TabsTrigger
                      value={entry.key}
                      aria-label={entry.title}
                      class={cn(
                        'shrink-0 gap-2 px-3',
                        matchesSearch() && 'rounded-control ring-1 ring-accent/45',
                        hasQuery() && !matchesSearch() && 'opacity-50',
                      )}
                    >
                      <span
                        class={cn(
                          'size-2 shrink-0 rounded-pill',
                          ready() ? 'bg-success' : 'bg-muted',
                        )}
                        aria-hidden="true"
                      />
                      <span class="text-body-strong">
                        <HighlightText text={entry.title} />
                      </span>
                    </TabsTrigger>
                  );
                }}
              </For>
            </TabsList>
          </Tabs>
          <div class="flex items-center gap-2">
            <Show when={testResult()}>
              {(res) => (
                <Badge variant={res().ok ? 'success' : 'danger'}>
                  {res().ok
                    ? `OK · ${res().latency_ms}ms`
                    : (res().message ?? 'Failed').slice(0, 48)}
                </Badge>
              )}
            </Show>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={testing() || local.saving}
              onClick={() => {
                runTest(activeKey());
              }}
            >
              <Show
                when={testing()}
                fallback={<span class="i-mdi-connection size-4" aria-hidden="true" />}
              >
                <Spinner size="md" />
              </Show>
              Test {activeMeta().title}
            </Button>
          </div>
        </div>

        <SettingCard>
          <SettingRow
            label={`${activeMeta().title} enabled`}
            hint="Allow classification, matrix scoring, and chat question recommendations"
          >
            <Switch
              checked={activeModel().enabled}
              disabled={local.saving}
              aria-label={`Toggle ${activeMeta().title}`}
              onChange={(next) => {
                void local.onSave({
                  modelUpdate: { key: activeKey(), enabled: next },
                });
              }}
            />
          </SettingRow>
          <SettingRow
            label="API key"
            hint={
              activeModel().api_key_set
                ? `Configured (${activeModel().api_key_preview || 'key set'})`
                : `Not set — configure here or set ${activeModel().api_key_env}`
            }
          >
            <div class="flex items-center gap-2">
              <Input
                type="password"
                value={apiKeyDraft()}
                onInput={(e) => {
                  setApiKeyDraft(e.currentTarget.value);
                }}
                placeholder={activeModel().api_key_set ? 'Replace stored key…' : 'Paste API key…'}
                aria-label={`${activeMeta().title} API key`}
                spellcheck={false}
                class="h-9 w-48 text-code"
              />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={local.saving || apiKeyDraft().trim() === ''}
                onClick={saveApiKey}
              >
                Save key
              </Button>
              <Show when={activeModel().api_key_set}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={local.saving}
                  onClick={clearApiKey}
                >
                  Clear
                </Button>
              </Show>
            </div>
          </SettingRow>
          <SettingRow label="Model ID" hint="Remote model identifier">
            <Input
              value={modelIdDraft()}
              onInput={(e) => {
                setModelIdDraft(e.currentTarget.value);
              }}
              aria-label={`${activeMeta().title} model ID`}
              spellcheck={false}
              class="h-9 w-64 text-code"
            />
          </SettingRow>
          <SettingRow label="Endpoint" hint="Decision API base URL">
            <Input
              value={endpointDraft()}
              onInput={(e) => {
                setEndpointDraft(e.currentTarget.value);
              }}
              aria-label={`${activeMeta().title} endpoint`}
              spellcheck={false}
              class="h-9 w-72 text-code"
            />
          </SettingRow>
          <SettingRow
            label="Env variable fallback"
            hint="Environment variable checked if no stored key"
            searchKeywords={activeMeta().defaultEnv}
          >
            <Input
              value={envDraft()}
              onInput={(e) => {
                setEnvDraft(e.currentTarget.value);
              }}
              aria-label={`${activeMeta().title} API key env`}
              spellcheck={false}
              class="h-9 w-48 text-code"
            />
          </SettingRow>
          <SettingRow
            label="Thresholds & timeout"
            hint="Noul Type-1 threshold (0..1), confidence floor (0..1), timeout (ms)"
          >
            <div class="flex flex-wrap items-center justify-end gap-2">
              <Input
                value={thresholdDraft()}
                onInput={(e) => {
                  setThresholdDraft(e.currentTarget.value);
                }}
                aria-label="Noul Type-1 threshold"
                class="h-9 w-20 text-right text-code tabular-nums"
              />
              <Input
                value={floorDraft()}
                onInput={(e) => {
                  setFloorDraft(e.currentTarget.value);
                }}
                aria-label="Confidence floor"
                class="h-9 w-20 text-right text-code tabular-nums"
              />
              <Input
                value={timeoutDraft()}
                onInput={(e) => {
                  setTimeoutDraft(e.currentTarget.value);
                }}
                aria-label="Decision model timeout ms"
                class="h-9 w-24 text-right text-code tabular-nums"
              />
              <Button
                type="button"
                variant="primary"
                size="sm"
                disabled={local.saving}
                onClick={saveModelFields}
              >
                Save
              </Button>
            </div>
          </SettingRow>
        </SettingCard>
      </div>
    </div>
  );
}
