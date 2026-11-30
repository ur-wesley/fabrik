export { registerEscapeHandler } from './overlay-escape';
export { Sidebar } from './sidebar';
export type { SidebarMode, SidebarProps, SidebarRenderContext } from './sidebar';
export { SidebarRail } from './sidebar-rail';
export type { SidebarRailProps } from './sidebar-rail';
export { SidebarToggle } from './sidebar-toggle';
export type { SidebarSide, SidebarToggleProps } from './sidebar-toggle';
export {
  createSidebarPresence,
  maxTransitionDurationMs,
  prefersReducedMotion,
} from './use-sidebar-presence';
export type {
  SidebarPresenceOptions,
  SidebarPresencePhase,
  SidebarPresenceResult,
} from './use-sidebar-presence';
