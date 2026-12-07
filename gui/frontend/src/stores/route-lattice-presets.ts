import {
  latticeCol,
  latticeLayout,
  latticeRow,
  latticeTabs,
  type LatticeWorkspaceState,
} from '../components/lattice';
import type { Screen } from '../types/workspace';

export type RouteLatticePresetId =
  | 'single'
  | 'studio'
  | 'cockpit'
  | 'cockpit-chat'
  | 'review'
  | 'quad';

export interface RouteScreenMeta {
  readonly id: Screen;
  readonly label: string;
  readonly icon: string;
}

export const ROUTE_SCREEN_LIST: readonly RouteScreenMeta[] = [
  { id: 'chats', label: 'Chat', icon: 'i-mdi-forum-outline' },
  { id: 'graph', label: 'Canvas', icon: 'i-mdi-graph-outline' },
  { id: 'tasks', label: 'Tasks', icon: 'i-mdi-checkbox-marked-outline' },
  { id: 'team', label: 'Team', icon: 'i-mdi-account-group-outline' },
  { id: 'tracker', label: 'Tracker', icon: 'i-mdi-pulse' },
  { id: 'flows', label: 'Flows', icon: 'i-mdi-sitemap-outline' },
  { id: 'overview', label: 'Overview', icon: 'i-mdi-view-dashboard-outline' },
  { id: 'next', label: 'Next', icon: 'i-mdi-star-four-points' },
  { id: 'improve', label: 'Improve', icon: 'i-mdi-auto-fix' },
  { id: 'memory', label: 'Memory', icon: 'i-mdi-brain' },
  { id: 'lookup', label: 'Lookup', icon: 'i-mdi-compass-outline' },
  { id: 'settings', label: 'Settings', icon: 'i-mdi-cog-outline' },
];

export interface RouteLatticePreset {
  readonly id: RouteLatticePresetId;
  readonly label: string;
  readonly description: string;
  readonly build: (activeScreen: Screen) => LatticeWorkspaceState;
}

export const ROUTE_LATTICE_PRESETS: readonly RouteLatticePreset[] = [
  {
    id: 'single',
    label: 'Single Route',
    description: 'Focused single active route',
    build: (activeScreen) =>
      latticeLayout({
        focusedNodeId: 'tabs-route-primary',
        root: latticeTabs([activeScreen], { id: 'tabs-route-primary' }),
      }),
  },
  {
    id: 'studio',
    label: 'Build Studio',
    description: 'Canvas beside Chats & Tasks',
    build: () =>
      latticeLayout({
        focusedNodeId: 'tabs-studio-canvas',
        root: latticeRow(
          [
            latticeTabs(['graph'], { id: 'tabs-studio-canvas' }),
            latticeCol(
              [
                latticeTabs(['chats'], { id: 'tabs-studio-chats' }),
                latticeTabs(['tasks'], { id: 'tabs-studio-tasks' }),
              ],
              [56, 44],
              'split-studio-side',
            ),
          ],
          [58, 42],
          'split-studio-root',
        ),
      }),
  },
  {
    id: 'cockpit',
    label: 'Execution Cockpit',
    description: 'Tracker beside Tasks & Chats',
    build: () =>
      latticeLayout({
        focusedNodeId: 'tabs-cockpit-tracker',
        root: latticeRow(
          [
            latticeTabs(['tracker'], { id: 'tabs-cockpit-tracker' }),
            latticeCol(
              [
                latticeTabs(['tasks'], { id: 'tabs-cockpit-tasks' }),
                latticeTabs(['chats'], { id: 'tabs-cockpit-chats' }),
              ],
              [52, 48],
              'split-cockpit-side',
            ),
          ],
          [56, 44],
          'split-cockpit-root',
        ),
      }),
  },
  {
    id: 'cockpit-chat',
    label: 'Chat Cockpit',
    description: 'Chat primary beside Canvas & Tracker',
    build: () =>
      latticeLayout({
        focusedNodeId: 'tabs-cockpit-chat-primary',
        root: latticeRow(
          [
            latticeTabs(['chats'], { id: 'tabs-cockpit-chat-primary' }),
            latticeCol(
              [
                latticeTabs(['graph'], { id: 'tabs-cockpit-chat-canvas' }),
                latticeTabs(['tracker'], { id: 'tabs-cockpit-chat-tracker' }),
              ],
              [55, 45],
              'split-cockpit-chat-side',
            ),
          ],
          [64, 36],
          'split-cockpit-chat-root',
        ),
      }),
  },
  {
    id: 'review',
    label: 'Flows & Memory',
    description: 'Overview beside Flows & Memory',
    build: () =>
      latticeLayout({
        focusedNodeId: 'tabs-review-overview',
        root: latticeRow(
          [
            latticeTabs(['overview'], { id: 'tabs-review-overview' }),
            latticeCol(
              [
                latticeTabs(['flows'], { id: 'tabs-review-flows' }),
                latticeTabs(['memory'], { id: 'tabs-review-memory' }),
              ],
              [55, 45],
              'split-review-side',
            ),
          ],
          [50, 50],
          'split-review-root',
        ),
      }),
  },
  {
    id: 'quad',
    label: 'Fractal 4-Up',
    description: 'Canvas, Chats, Tasks & Tracker',
    build: () =>
      latticeLayout({
        focusedNodeId: 'tabs-quad-graph',
        root: latticeCol(
          [
            latticeRow(
              [
                latticeTabs(['graph'], { id: 'tabs-quad-graph' }),
                latticeTabs(['chats'], { id: 'tabs-quad-chats' }),
              ],
              [54, 46],
              'split-quad-top',
            ),
            latticeRow(
              [
                latticeTabs(['tasks'], { id: 'tabs-quad-tasks' }),
                latticeTabs(['tracker'], { id: 'tabs-quad-tracker' }),
              ],
              [50, 50],
              'split-quad-bottom',
            ),
          ],
          [56, 44],
          'split-quad-root',
        ),
      }),
  },
];

export function buildRoutePreset(
  presetId: RouteLatticePresetId,
  activeScreen: Screen,
): LatticeWorkspaceState {
  const found =
    ROUTE_LATTICE_PRESETS.find((item) => item.id === presetId) ?? ROUTE_LATTICE_PRESETS[0];
  return found !== undefined ? found.build(activeScreen) : latticeLayout({ root: latticeTabs([]) });
}
