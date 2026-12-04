import { For, Show, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { IconButton } from '../../components/ui/icon-button';
import { SelectField } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import type { CatalogSkill, FlowNode } from '../../types/flow';
import { FlowModelSelector } from './flow-model-selector';

export interface FlowSubagentConfigFieldsProps {
  readonly node: FlowNode;
  readonly skillsCatalog: readonly CatalogSkill[];
  readonly onUpdateNode: (
    id: string,
    patch: Partial<Pick<FlowNode, 'provider' | 'skills' | 'config'>>,
  ) => void;
}

function strVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback = '',
): string {
  const val = cfg?.[key];
  if (typeof val === 'string') return val;
  if (typeof val === 'number' || typeof val === 'boolean') return String(val);
  return fallback;
}

function boolVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback = false,
): boolean {
  const val = cfg?.[key];
  return typeof val === 'boolean' ? val : fallback;
}

export function FlowSubagentConfigFields(props: FlowSubagentConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'skillsCatalog', 'onUpdateNode']);

  const availableSkills = () => {
    const current = new Set(local.node.skills ?? []);
    return local.skillsCatalog
      .filter((s) => !current.has(s.id))
      .map((s) => ({ value: s.id, label: `${s.id} — ${s.title}` }));
  };

  return (
    <>
      <FlowModelSelector
        provider={local.node.provider}
        model={strVal(local.node.config, 'model', '')}
        onChange={(provider, model) =>
          local.onUpdateNode(local.node.id, {
            provider,
            config: { ...local.node.config, model },
          })
        }
      />

      <FormField label="Workspace Access Mode">
        <SelectField
          aria-label="Subagent workspace access mode"
          value={strVal(local.node.config, 'access_mode', 'auto')}
          options={[
            { value: 'auto', label: 'auto (by agent role)' },
            { value: 'read_only', label: 'read_only (inspect only)' },
            { value: 'full', label: 'full (edit files & run tools)' },
          ]}
          onChange={(v) =>
            local.onUpdateNode(local.node.id, {
              config: { ...local.node.config, access_mode: v },
            })
          }
        />
      </FormField>

      <FormField label="Task Prompt Override">
        {(f) => (
          <Textarea
            id={f.id}
            aria-describedby={f.describedBy}
            rows={3}
            value={strVal(local.node.config, 'prompt', '')}
            placeholder="Optional task prompt appended to agent template…"
            onInput={(e) =>
              local.onUpdateNode(local.node.id, {
                config: { ...local.node.config, prompt: e.currentTarget.value },
              })
            }
          />
        )}
      </FormField>

      <Checkbox
        size="sm"
        checked={boolVal(local.node.config, 'dry_run', false)}
        onChange={(checked) =>
          local.onUpdateNode(local.node.id, {
            config: { ...local.node.config, dry_run: checked },
          })
        }
        label="Dry run (compile prompt only, skip ACP execution)"
      />

      <div class="flex flex-col gap-1.5">
        <span class="text-meta font-medium">Skills</span>
        <div class="flex flex-wrap gap-1">
          <For each={local.node.skills ?? []}>
            {(skillId) => (
              <Badge variant="info" class="gap-1">
                <span>{skillId}</span>
                <FastTip label={`Remove ${skillId}`}>
                  <IconButton
                    label={`Remove ${skillId}`}
                    tooltip={false}
                    icon="i-mdi-close size-3"
                    size="sm"
                    variant="ghost"
                    class="ml-0.5 hover:text-danger"
                    onClick={() =>
                      local.onUpdateNode(local.node.id, {
                        skills: (local.node.skills ?? []).filter((s) => s !== skillId),
                      })
                    }
                  />
                </FastTip>
              </Badge>
            )}
          </For>
        </div>
        <Show when={availableSkills().length > 0}>
          <SelectField
            aria-label="Add skill"
            value=""
            options={availableSkills()}
            onChange={(skillId) => {
              if (!skillId) return;
              const prev = local.node.skills ?? [];
              if (!prev.includes(skillId)) {
                local.onUpdateNode(local.node.id, { skills: [...prev, skillId] });
              }
            }}
          />
        </Show>
      </div>
    </>
  );
}
