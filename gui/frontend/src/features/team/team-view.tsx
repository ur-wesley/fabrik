import { Show, createSignal, type JSX } from 'solid-js';
import { PaneHeader } from '../../components/ui/pane-header';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { api } from '../../lib/api';
import { useAppContext } from '../../context/app-context';
import { routeNewChat } from '../../lib/chat-open-route';
import { isChatAvailable } from '../../lib/embed';
import { isT3ChatActive } from '../../lib/t3-chat/settings';
import { normalizeTeamTab, subscribeTeamUpdated, type TeamTabId } from './team-model';
import { AgentsTab } from './agents-tab';
import { SquadsTab } from './squads-tab';
import { SkillsTab } from './skills-tab';
import { QuickActionsTab } from './quick-actions-tab';

export function TeamView(): JSX.Element {
  const [state, actions] = useAppContext();
  const [tab, setTab] = createSignal<TeamTabId>('agents');
  const [revision, setRevision] = createSignal(0);

  subscribeTeamUpdated(() => setRevision((n) => n + 1));

  const openChatsWith = (prompt: string): void => {
    if (isT3ChatActive()) {
      routeNewChat({
        projectPath: state.currentRepo,
        navigate: () => actions.setScreen('chats'),
      });
      return;
    }
    actions.setScreen('chats');
    window.dispatchEvent(new CustomEvent('fabrik:team-chat', { detail: { prompt } }));
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base" data-testid="team-view">
      <PaneHeader divider="subtle">
        <span class="i-mdi-account-group-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <h2 class="m-0 min-w-0 flex-1 truncate text-label">Team</h2>
      </PaneHeader>
      <Tabs
        value={tab()}
        onChange={(value) => setTab(normalizeTeamTab(value))}
        class="flex min-h-0 flex-1 flex-col overflow-hidden"
      >
        <TabsList aria-label="Team sections" class="shrink-0 px-3">
          <TabsTrigger value="agents">Agents</TabsTrigger>
          <TabsTrigger value="squads">Squads</TabsTrigger>
          <TabsTrigger value="skills">Skills</TabsTrigger>
          <TabsTrigger value="quick-actions">Quick Actions</TabsTrigger>
        </TabsList>
        <TabsContent value="agents" class="min-h-0 flex-1 overflow-hidden">
          <AgentsTab revision={revision()} onChat={isChatAvailable() ? openChatsWith : undefined} />
        </TabsContent>
        <TabsContent value="squads" class="min-h-0 flex-1 overflow-hidden">
          <Show when={tab() === 'squads'}>
            <SquadsTab revision={revision()} />
          </Show>
        </TabsContent>
        <TabsContent value="skills" class="min-h-0 flex-1 overflow-hidden">
          <Show when={tab() === 'skills'}>
            <SkillsTab revision={revision()} />
          </Show>
        </TabsContent>
        <TabsContent value="quick-actions" class="min-h-0 flex-1 overflow-hidden">
          <Show when={tab() === 'quick-actions'}>
            <QuickActionsTab revision={revision()} />
          </Show>
        </TabsContent>
      </Tabs>
    </div>
  );
}

export async function teamHealth(): Promise<boolean> {
  const result = await api.listAgents(false);
  return result.isOk();
}
