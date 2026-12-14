import type { Screen } from '../types/workspace';

export type HotkeyScope = 'global' | 'chats';

export type HotkeyGroup = 'Workspace' | 'Search' | 'Navigation';

export type HotkeyActionId =
  | 'workspace.projectPicker'
  | 'workspace.commandPalette'
  | 'workspace.dropDrawer'
  | 'workspace.quickReach'
  | 'workspace.openHome'
  | 'workspace.newRoot'
  | 'workspace.toggleWorkbench'
  | 'workspace.toggleTerminal'
  | 'workspace.newTerminalTab'
  | 'workspace.navBack'
  | 'workspace.navForward'
  | 'workspace.notifications'
  | 'workspace.openUsage'
  | 'workspace.toggleChatThreads'
  | 'workspace.toggleChatContext'
  | 'workspace.switchModel'
  | 'search.focus'
  | 'search.quickFocus'
  | 'nav.overview'
  | 'nav.graph'
  | 'nav.flows'
  | 'nav.chats'
  | 'nav.tasks'
  | 'nav.team'
  | 'nav.next'
  | 'nav.improve'
  | 'nav.memory'
  | 'nav.lookup'
  | 'nav.settings';

export interface HotkeyDefinition {
  readonly id: HotkeyActionId;
  readonly group: HotkeyGroup;
  readonly label: string;
  readonly defaultBinding: string;
  readonly scope: HotkeyScope;
}

export const HOTKEY_GROUPS: readonly HotkeyGroup[] = ['Workspace', 'Search', 'Navigation'];

export const HOTKEY_DEFINITION_MAP: Readonly<Record<HotkeyActionId, HotkeyDefinition>> = {
  'workspace.projectPicker': {
    id: 'workspace.projectPicker',
    group: 'Workspace',
    label: 'Toggle project picker',
    defaultBinding: 'Mod+P',
    scope: 'global',
  },
  'workspace.commandPalette': {
    id: 'workspace.commandPalette',
    group: 'Workspace',
    label: 'Toggle Command Palette',
    defaultBinding: 'Mod+K',
    scope: 'global',
  },
  'workspace.dropDrawer': {
    id: 'workspace.dropDrawer',
    group: 'Workspace',
    label: 'Toggle Drop drawer',
    defaultBinding: 'Mod+D',
    scope: 'global',
  },
  'workspace.quickReach': {
    id: 'workspace.quickReach',
    group: 'Workspace',
    label: 'Focus Quick Reach panel',
    defaultBinding: 'Mod+Shift+D',
    scope: 'global',
  },
  'workspace.openHome': {
    id: 'workspace.openHome',
    group: 'Workspace',
    label: 'New Home chat',
    defaultBinding: 'Mod+Shift+H',
    scope: 'global',
  },
  'workspace.newRoot': {
    id: 'workspace.newRoot',
    group: 'Workspace',
    label: 'New Root-Node (switches to Canvas)',
    defaultBinding: 'Mod+N',
    scope: 'global',
  },
  'workspace.toggleWorkbench': {
    id: 'workspace.toggleWorkbench',
    group: 'Workspace',
    label: 'Toggle right workbench sidebar',
    defaultBinding: 'Ctrl+Alt+B',
    scope: 'global',
  },
  'workspace.toggleTerminal': {
    id: 'workspace.toggleTerminal',
    group: 'Workspace',
    label: 'Toggle Project Terminal dock',
    defaultBinding: 'Mod+`',
    scope: 'global',
  },
  'workspace.newTerminalTab': {
    id: 'workspace.newTerminalTab',
    group: 'Workspace',
    label: 'New Terminal tab',
    defaultBinding: 'Mod+Shift+`',
    scope: 'global',
  },
  'workspace.navBack': {
    id: 'workspace.navBack',
    group: 'Workspace',
    label: 'Navigate back',
    defaultBinding: 'Alt+ArrowLeft',
    scope: 'global',
  },
  'workspace.navForward': {
    id: 'workspace.navForward',
    group: 'Workspace',
    label: 'Navigate forward',
    defaultBinding: 'Alt+ArrowRight',
    scope: 'global',
  },
  'workspace.notifications': {
    id: 'workspace.notifications',
    group: 'Workspace',
    label: 'Toggle Notification Center',
    defaultBinding: 'Mod+Shift+N',
    scope: 'global',
  },
  'workspace.openUsage': {
    id: 'workspace.openUsage',
    group: 'Workspace',
    label: 'Open usage insights',
    defaultBinding: 'Mod+Shift+U',
    scope: 'global',
  },
  'workspace.toggleChatThreads': {
    id: 'workspace.toggleChatThreads',
    group: 'Workspace',
    label: 'Toggle chats thread list',
    defaultBinding: 'Mod+B',
    scope: 'chats',
  },
  'workspace.toggleChatContext': {
    id: 'workspace.toggleChatContext',
    group: 'Workspace',
    label: 'Toggle chats context sidebar',
    defaultBinding: 'Mod+.',
    scope: 'chats',
  },
  'workspace.switchModel': {
    id: 'workspace.switchModel',
    group: 'Workspace',
    label: 'Open model picker',
    defaultBinding: 'Mod+M',
    scope: 'chats',
  },
  'search.focus': {
    id: 'search.focus',
    group: 'Search',
    label: 'Focus search and select text',
    defaultBinding: 'Mod+F',
    scope: 'global',
  },
  'search.quickFocus': {
    id: 'search.quickFocus',
    group: 'Search',
    label: 'Quick focus search (outside inputs)',
    defaultBinding: '/',
    scope: 'global',
  },
  'nav.overview': {
    id: 'nav.overview',
    group: 'Navigation',
    label: 'Go to Overview',
    defaultBinding: 'g o',
    scope: 'global',
  },
  'nav.graph': {
    id: 'nav.graph',
    group: 'Navigation',
    label: 'Go to Canvas',
    defaultBinding: 'g c',
    scope: 'global',
  },
  'nav.flows': {
    id: 'nav.flows',
    group: 'Navigation',
    label: 'Go to Flows',
    defaultBinding: 'g f',
    scope: 'global',
  },
  'nav.chats': {
    id: 'nav.chats',
    group: 'Navigation',
    label: 'Go to Chats',
    defaultBinding: 'g h',
    scope: 'global',
  },
  'nav.tasks': {
    id: 'nav.tasks',
    group: 'Navigation',
    label: 'Go to Tasks',
    defaultBinding: 'g t',
    scope: 'global',
  },
  'nav.team': {
    id: 'nav.team',
    group: 'Navigation',
    label: 'Go to Team',
    defaultBinding: 'g e',
    scope: 'global',
  },
  'nav.next': {
    id: 'nav.next',
    group: 'Navigation',
    label: 'Go to Next',
    defaultBinding: 'g n',
    scope: 'global',
  },
  'nav.improve': {
    id: 'nav.improve',
    group: 'Navigation',
    label: 'Go to Improve',
    defaultBinding: 'g i',
    scope: 'global',
  },
  'nav.memory': {
    id: 'nav.memory',
    group: 'Navigation',
    label: 'Go to Memory',
    defaultBinding: 'g m',
    scope: 'global',
  },
  'nav.lookup': {
    id: 'nav.lookup',
    group: 'Navigation',
    label: 'Go to Lookup',
    defaultBinding: 'g l',
    scope: 'global',
  },
  'nav.settings': {
    id: 'nav.settings',
    group: 'Navigation',
    label: 'Go to Settings',
    defaultBinding: 'g s',
    scope: 'global',
  },
};

export const HOTKEY_DEFINITIONS: readonly HotkeyDefinition[] = Object.values(HOTKEY_DEFINITION_MAP);

export const DEFAULT_HOTKEYS: Readonly<Record<HotkeyActionId, string>> = {
  'workspace.projectPicker': HOTKEY_DEFINITION_MAP['workspace.projectPicker'].defaultBinding,
  'workspace.commandPalette': HOTKEY_DEFINITION_MAP['workspace.commandPalette'].defaultBinding,
  'workspace.dropDrawer': HOTKEY_DEFINITION_MAP['workspace.dropDrawer'].defaultBinding,
  'workspace.quickReach': HOTKEY_DEFINITION_MAP['workspace.quickReach'].defaultBinding,
  'workspace.openHome': HOTKEY_DEFINITION_MAP['workspace.openHome'].defaultBinding,
  'workspace.newRoot': HOTKEY_DEFINITION_MAP['workspace.newRoot'].defaultBinding,
  'workspace.toggleWorkbench': HOTKEY_DEFINITION_MAP['workspace.toggleWorkbench'].defaultBinding,
  'workspace.toggleTerminal': HOTKEY_DEFINITION_MAP['workspace.toggleTerminal'].defaultBinding,
  'workspace.newTerminalTab': HOTKEY_DEFINITION_MAP['workspace.newTerminalTab'].defaultBinding,
  'workspace.navBack': HOTKEY_DEFINITION_MAP['workspace.navBack'].defaultBinding,
  'workspace.navForward': HOTKEY_DEFINITION_MAP['workspace.navForward'].defaultBinding,
  'workspace.notifications': HOTKEY_DEFINITION_MAP['workspace.notifications'].defaultBinding,
  'workspace.openUsage': HOTKEY_DEFINITION_MAP['workspace.openUsage'].defaultBinding,
  'workspace.toggleChatThreads':
    HOTKEY_DEFINITION_MAP['workspace.toggleChatThreads'].defaultBinding,
  'workspace.toggleChatContext':
    HOTKEY_DEFINITION_MAP['workspace.toggleChatContext'].defaultBinding,
  'workspace.switchModel': HOTKEY_DEFINITION_MAP['workspace.switchModel'].defaultBinding,
  'search.focus': HOTKEY_DEFINITION_MAP['search.focus'].defaultBinding,
  'search.quickFocus': HOTKEY_DEFINITION_MAP['search.quickFocus'].defaultBinding,
  'nav.overview': HOTKEY_DEFINITION_MAP['nav.overview'].defaultBinding,
  'nav.graph': HOTKEY_DEFINITION_MAP['nav.graph'].defaultBinding,
  'nav.flows': HOTKEY_DEFINITION_MAP['nav.flows'].defaultBinding,
  'nav.chats': HOTKEY_DEFINITION_MAP['nav.chats'].defaultBinding,
  'nav.tasks': HOTKEY_DEFINITION_MAP['nav.tasks'].defaultBinding,
  'nav.team': HOTKEY_DEFINITION_MAP['nav.team'].defaultBinding,
  'nav.next': HOTKEY_DEFINITION_MAP['nav.next'].defaultBinding,
  'nav.improve': HOTKEY_DEFINITION_MAP['nav.improve'].defaultBinding,
  'nav.memory': HOTKEY_DEFINITION_MAP['nav.memory'].defaultBinding,
  'nav.lookup': HOTKEY_DEFINITION_MAP['nav.lookup'].defaultBinding,
  'nav.settings': HOTKEY_DEFINITION_MAP['nav.settings'].defaultBinding,
};

export const NAV_ACTION_FOR_SCREEN: Readonly<Record<Screen, HotkeyActionId>> = {
  overview: 'nav.overview',
  graph: 'nav.graph',
  flows: 'nav.flows',
  chats: 'nav.chats',
  tasks: 'nav.tasks',
  team: 'nav.team',
  next: 'nav.next',
  improve: 'nav.improve',
  memory: 'nav.memory',
  lookup: 'nav.lookup',
  settings: 'nav.settings',
};

export const SCREEN_FOR_NAV_ACTION: Partial<Readonly<Record<HotkeyActionId, Screen>>> = {
  'nav.overview': 'overview',
  'nav.graph': 'graph',
  'nav.flows': 'flows',
  'nav.chats': 'chats',
  'nav.tasks': 'tasks',
  'nav.team': 'team',
  'nav.next': 'next',
  'nav.improve': 'improve',
  'nav.memory': 'memory',
  'nav.lookup': 'lookup',
  'nav.settings': 'settings',
};

export function isHotkeyActionId(value: string): value is HotkeyActionId {
  return Object.prototype.hasOwnProperty.call(HOTKEY_DEFINITION_MAP, value);
}

export function scopesOverlap(a: HotkeyScope, b: HotkeyScope): boolean {
  return a === 'global' || b === 'global' || a === b;
}

export type BuiltinHotkeyCategory = 'Tabs' | 'System' | 'Editing' | 'Terminal';

export interface BuiltinHotkeyEntry {
  readonly id: string;
  readonly label: string;
  readonly binding: string;
  readonly category: BuiltinHotkeyCategory;
}

export const BUILTIN_HOTKEYS: readonly BuiltinHotkeyEntry[] = [
  { id: 'system.reload', label: 'Reload app', binding: 'Mod+R', category: 'System' },
  { id: 'system.reloadF5', label: 'Reload app', binding: 'F5', category: 'System' },
  {
    id: 'tabs.newTab',
    label: 'New tab in focused panel',
    binding: 'Mod+T',
    category: 'Tabs',
  },
  {
    id: 'tabs.closeTab',
    label: 'Close active tab / collapse sidebar',
    binding: 'Mod+W',
    category: 'Tabs',
  },
  {
    id: 'tabs.reopenTab',
    label: 'Reopen closed tab / new terminal tab',
    binding: 'Mod+Shift+T',
    category: 'Tabs',
  },
  {
    id: 'tabs.closeTerminalTab',
    label: 'Close focused terminal tab or pane',
    binding: 'Ctrl+Shift+W',
    category: 'Tabs',
  },
  {
    id: 'tabs.nextTab',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+Tab',
    category: 'Tabs',
  },
  {
    id: 'tabs.prevTab',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+Shift+Tab',
    category: 'Tabs',
  },
  {
    id: 'tabs.pageDown',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+PageDown',
    category: 'Tabs',
  },
  {
    id: 'tabs.pageUp',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+PageUp',
    category: 'Tabs',
  },
  {
    id: 'tabs.shiftPageDown',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+Shift+PageDown',
    category: 'Tabs',
  },
  {
    id: 'tabs.shiftPageUp',
    label: 'Switch tabs in focused strip',
    binding: 'Mod+Shift+PageUp',
    category: 'Tabs',
  },
  { id: 'tabs.slot1', label: 'Select tab slot 1–8', binding: 'Mod+1', category: 'Tabs' },
  { id: 'tabs.slot2', label: 'Select tab slot 1–8', binding: 'Mod+2', category: 'Tabs' },
  { id: 'tabs.slot3', label: 'Select tab slot 1–8', binding: 'Mod+3', category: 'Tabs' },
  { id: 'tabs.slot4', label: 'Select tab slot 1–8', binding: 'Mod+4', category: 'Tabs' },
  { id: 'tabs.slot5', label: 'Select tab slot 1–8', binding: 'Mod+5', category: 'Tabs' },
  { id: 'tabs.slot6', label: 'Select tab slot 1–8', binding: 'Mod+6', category: 'Tabs' },
  { id: 'tabs.slot7', label: 'Select tab slot 1–8', binding: 'Mod+7', category: 'Tabs' },
  { id: 'tabs.slot8', label: 'Select tab slot 1–8', binding: 'Mod+8', category: 'Tabs' },
  {
    id: 'tabs.termSlot1',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+1',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot2',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+2',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot3',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+3',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot4',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+4',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot5',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+5',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot6',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+6',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot7',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+7',
    category: 'Tabs',
  },
  {
    id: 'tabs.termSlot8',
    label: 'Select terminal tab slot 1–8',
    binding: 'Alt+8',
    category: 'Tabs',
  },
  { id: 'edit.copy', label: 'Copy', binding: 'Mod+C', category: 'Editing' },
  { id: 'edit.paste', label: 'Paste', binding: 'Mod+V', category: 'Editing' },
  { id: 'edit.cut', label: 'Cut', binding: 'Mod+X', category: 'Editing' },
  { id: 'edit.selectAll', label: 'Select all', binding: 'Mod+A', category: 'Editing' },
  { id: 'edit.undo', label: 'Undo', binding: 'Mod+Z', category: 'Editing' },
  { id: 'edit.redoShiftZ', label: 'Redo', binding: 'Mod+Shift+Z', category: 'Editing' },
  { id: 'edit.redoY', label: 'Redo', binding: 'Mod+Y', category: 'Editing' },
  {
    id: 'edit.submit',
    label: 'Submit form / post comment',
    binding: 'Mod+Enter',
    category: 'Editing',
  },
  {
    id: 'chat.invertFollowUp',
    label: 'Invert follow-up mode (Steer / Queue)',
    binding: 'Mod+Enter',
    category: 'Editing',
  },
  {
    id: 'chat.steerOldestQueued',
    label: 'Send oldest queued message now',
    binding: 'Mod+Shift+Enter',
    category: 'Editing',
  },
  {
    id: 'chat.editLatestQueued',
    label: 'Edit latest queued message',
    binding: 'Alt+ArrowUp',
    category: 'Editing',
  },
  {
    id: 'picker.browse',
    label: 'Browse folder in project picker',
    binding: 'Mod+O',
    category: 'Terminal',
  },
  { id: 'terminal.clear', label: 'Clear terminal', binding: 'Mod+L', category: 'Terminal' },
  { id: 'terminal.zoomIn', label: 'Terminal zoom in', binding: 'Mod+=', category: 'Terminal' },
  { id: 'terminal.zoomOut', label: 'Terminal zoom out', binding: 'Mod+-', category: 'Terminal' },
  {
    id: 'terminal.zoomReset',
    label: 'Terminal reset zoom',
    binding: 'Mod+0',
    category: 'Terminal',
  },
  {
    id: 'terminal.prevPane',
    label: 'Focus previous split pane',
    binding: 'Mod+Alt+ArrowLeft',
    category: 'Terminal',
  },
  {
    id: 'terminal.nextPane',
    label: 'Focus next split pane',
    binding: 'Mod+Alt+ArrowRight',
    category: 'Terminal',
  },
];
