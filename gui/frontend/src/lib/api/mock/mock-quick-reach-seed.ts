import {
  DEFAULT_QUICK_REACH_PREFS,
  type LauncherRunningProcess,
  type QuickReachGroup,
  type QuickReachItem,
  type QuickReachLog,
  type QuickReachPrefs,
  type QuickReachRun,
  type QuickReachStack,
  type QuickReachStackAction,
  type QuickReachTool,
  type QuickReachVariable,
} from '../../../types/quick-reach';

export interface MockQuickReachDB {
  groups: QuickReachGroup[];
  items: QuickReachItem[];
  stacks: QuickReachStack[];
  actions: QuickReachStackAction[];
  variables: QuickReachVariable[];
  tools: QuickReachTool[];
  runs: QuickReachRun[];
  logs: QuickReachLog[];
  running: LauncherRunningProcess[];
  prefs: QuickReachPrefs;
  seq: number;
}

export function nowISO(): string {
  return new Date().toISOString();
}

export function createInitialMockDB(): MockQuickReachDB {
  const now = nowISO();
  return {
    groups: [
      {
        id: 'qrg-tools',
        name: 'Tools & Apps',
        icon: 'i-mdi-rocket-launch-outline',
        color: 'accent',
        collapsed: false,
        sort_order: 0,
        project_key: '',
        created_at: now,
        updated_at: now,
      },
      {
        id: 'qrg-folders',
        name: 'Folders & Docs',
        icon: 'i-mdi-folder-outline',
        color: 'default',
        collapsed: false,
        sort_order: 1,
        project_key: '',
        created_at: now,
        updated_at: now,
      },
    ],
    items: [
      {
        id: 'qri-repo',
        label: 'Fabrik Workspace',
        kind: 'dir',
        target: 'C:\\Arbeit\\fabrik',
        args: '',
        working_dir: '',
        open_with: 'default',
        group_id: 'qrg-folders',
        stack_id: '',
        project_key: '',
        icon: 'i-mdi-folder-open-outline',
        color: 'accent',
        pinned_to_rail: true,
        sort_order: 0,
        use_count: 3,
        last_used_at: now,
        created_at: now,
        updated_at: now,
      },
      {
        id: 'qri-design',
        label: 'DESIGN.md',
        kind: 'file',
        target: 'C:\\Arbeit\\fabrik\\DESIGN.md',
        args: '',
        working_dir: '',
        open_with: 'default',
        group_id: 'qrg-folders',
        stack_id: '',
        project_key: '',
        icon: '',
        color: 'default',
        pinned_to_rail: false,
        sort_order: 1,
        use_count: 1,
        last_used_at: now,
        created_at: now,
        updated_at: now,
      },
    ],
    stacks: [
      {
        id: 'stk-dev',
        name: 'Dev Environment',
        description: 'Open editor and local docs',
        icon: 'i-mdi-layers-outline',
        color: 'accent',
        project_key: '',
        sort_order: 0,
        created_at: now,
        updated_at: now,
      },
    ],
    actions: [
      {
        id: 'act-1',
        stack_id: 'stk-dev',
        name: 'Open VS Code',
        action_type: 'cli',
        config_json: JSON.stringify({ target: 'code', args: ['${REPO_PATH}'] }),
        dependencies_json: '[]',
        timeout_seconds: 0,
        detached: true,
        track_process: false,
        auto_launch: true,
        os_overrides_json: '{}',
        sort_order: 0,
        created_at: now,
        updated_at: now,
      },
    ],
    variables: [],
    tools: [
      {
        id: 'tool-vscode',
        name: 'VS Code',
        description: 'Open folder or file in Visual Studio Code',
        icon: 'i-mdi-microsoft-visual-studio-code',
        enabled: true,
        tool_type: 'cli',
        template: 'code',
        placeholders_json:
          '[{"name":"target","description":"Folder or file path","required":true,"type":"path","default":"${REPO_PATH}"}]',
        category: 'Editor',
        created_at: now,
        updated_at: now,
      },
      {
        id: 'tool-cursor',
        name: 'Cursor',
        description: 'Open workspace in Cursor editor',
        icon: 'i-mdi-cursor-default-click-outline',
        enabled: true,
        tool_type: 'cli',
        template: 'cursor',
        placeholders_json:
          '[{"name":"target","description":"Folder or file path","required":true,"type":"path","default":"${REPO_PATH}"}]',
        category: 'Editor',
        created_at: now,
        updated_at: now,
      },
    ],
    runs: [],
    logs: [],
    running: [],
    prefs: { ...DEFAULT_QUICK_REACH_PREFS },
    seq: 100,
  };
}
