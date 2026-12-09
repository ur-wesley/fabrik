import type { JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { ActionBar, ActionBarButton } from '../../components/ui/action-bar';
import { api } from '../../lib/api';
import type { ACPModelSelection } from '../../lib/use-acp-model-selection';
import { ModelPickerPopover } from '../chats/model-picker-popover';
import { WikiBuildPopover } from './overview-wiki-build-popover';
import { WikiSearchBox } from './overview-wiki-search';
import { WikiStatusChip } from './overview-wiki-status-chip';
import { askOpen, status, toggleAsk } from './wiki-ui-store';
import { useWikiBuild, type UseWikiBuild } from './wiki-build-store';

const NO_MODEL_MESSAGE = 'Select an enabled AI provider and model in Settings → Providers first';

// The AI build needs an enabled provider and a model; the toast explains how to fix it.
export async function startWikiAIBuild(
  build: UseWikiBuild,
  acp: ACPModelSelection,
  repo: string,
  flags: boolean | { readonly fresh?: boolean; readonly replan?: boolean },
): Promise<void> {
  if (repo.trim() === '' || build.active()) {
    return;
  }
  if (acp.allProvidersDisabled() || acp.model().trim() === '') {
    toast.error(NO_MODEL_MESSAGE);
    return;
  }
  const { fresh = false, replan = false } = typeof flags === 'boolean' ? { fresh: flags } : flags;
  await build.startAI({ provider: acp.provider(), model: acp.model().trim(), fresh, replan });
}

export async function startWikiQuickBuild(
  build: UseWikiBuild,
  repo: string,
  fresh: boolean,
): Promise<void> {
  if (repo.trim() === '' || build.active()) {
    return;
  }
  await build.startQuick({ fresh });
}

export async function exportWikiSite(repo: string): Promise<void> {
  if (repo.trim() === '') {
    return;
  }
  const res = await api.wikiExportSite(repo);
  if (res.isOk()) {
    toast.success(`Static GitBook site exported to ${res.value}`);
  } else {
    toast.error(res.error.message);
  }
}

export interface WikiModelPickerProps {
  readonly acp: ACPModelSelection;
  readonly disabled: boolean;
  readonly fullWidth?: boolean;
}

// Provider and model for AI builds; shared by the build popover and empty state.
export function WikiModelPicker(props: WikiModelPickerProps): JSX.Element {
  return (
    <ModelPickerPopover
      provider={props.acp.provider()}
      onProviderChange={props.acp.setProvider}
      providerOptions={props.acp.providerOptions()}
      providerLocked={props.acp.providerOptions().length <= 1}
      model={props.acp.model()}
      onModelChange={props.acp.setModel}
      modelOptions={props.acp.modelOptions()}
      loading={props.acp.modelsLoading()}
      disabled={props.disabled || props.acp.allProvidersDisabled()}
      placement="bottom"
      shortcut={false}
      fullWidth={props.fullWidth}
    />
  );
}

export interface WikiHeaderActionsProps {
  readonly repo: string;
  readonly acp: ACPModelSelection;
}

// The wiki cluster of the header: search, status, Ask toggle, and Build popover.
export function WikiHeaderActions(props: WikiHeaderActionsProps): JSX.Element {
  const build = useWikiBuild(() => props.repo.trim());
  const building = (): boolean => build.active();

  // An outdated wiki is updated with AI when the last build used a model, otherwise quick.
  const updateWiki = (): void => {
    const generator = status()?.generated.generator ?? '';
    const hasModel = !props.acp.allProvidersDisabled() && props.acp.model().trim() !== '';
    if (generator.startsWith('acp:') && hasModel) {
      void startWikiAIBuild(build, props.acp, props.repo, false);
      return;
    }
    void startWikiQuickBuild(build, props.repo, false);
  };

  return (
    <ActionBar
      variant="plain"
      density="md"
      align="end"
      compactBelow={400}
      aria-label="Wiki actions"
      class="w-auto max-w-full shrink gap-2"
    >
      <WikiSearchBox repo={props.repo} />
      <WikiStatusChip busy={building()} onUpdate={updateWiki} />
      <ActionBarButton
        label="Ask"
        tooltip="Ask Wiki about this codebase"
        aria-label="Ask"
        icon="i-mdi-chat-question-outline"
        variant="ghost"
        active={askOpen()}
        collapseLabel="auto"
        onClick={() => toggleAsk()}
      />
      <WikiBuildPopover repo={props.repo} acp={props.acp} build={build} />
    </ActionBar>
  );
}
