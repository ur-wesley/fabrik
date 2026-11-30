import { splitProps, type JSX } from 'solid-js';
import {
  Sidebar as LayoutSidebar,
  SidebarRail as LayoutSidebarRail,
  SidebarToggle as LayoutSidebarToggle,
} from '../../components/layout/sidebar';

export type ChatSidebarSide = 'left' | 'right';

export interface ChatSidebarToggleProps {
  readonly collapsed: boolean;
  readonly onToggle?: () => void;
  readonly side: ChatSidebarSide;
  readonly paneId?: string;
  readonly expandLabel: string;
  readonly collapseLabel: string;
  readonly shortcut?: string;
  readonly variant?: 'rail' | 'header';
  readonly class?: string;
}

export function ChatSidebarToggle(props: ChatSidebarToggleProps): JSX.Element {
  return <LayoutSidebarToggle {...props} />;
}

export interface ChatSidebarRailProps {
  readonly side: ChatSidebarSide;
  readonly paneId?: string;
  readonly expandLabel: string;
  readonly collapseLabel: string;
  readonly shortcut?: string;
  readonly onToggle?: () => void;
  readonly railIcon: string;
  readonly railActions?: JSX.Element;
  readonly class?: string;
}

export function ChatSidebarRail(props: ChatSidebarRailProps): JSX.Element {
  return <LayoutSidebarRail {...props} />;
}

export const SidebarRail = ChatSidebarRail;

export interface ChatSidebarProps {
  readonly side: ChatSidebarSide;
  readonly collapsed?: boolean;
  readonly onToggle?: () => void;
  readonly paneId?: string;
  readonly expandLabel: string;
  readonly collapseLabel: string;
  readonly shortcut?: string;
  readonly railIcon: string;
  readonly railActions?: JSX.Element;
  readonly tabScope?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function ChatSidebar(props: ChatSidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'side',
    'collapsed',
    'onToggle',
    'paneId',
    'expandLabel',
    'collapseLabel',
    'shortcut',
    'railIcon',
    'railActions',
    'tabScope',
    'class',
    'children',
  ]);
  const collapsed = (): boolean => local.collapsed === true;

  return (
    <LayoutSidebar
      side={local.side}
      mode="split-pane"
      open={!collapsed()}
      railWidth={40}
      tabScope={local.tabScope}
      bodyClass={local.class}
      rail={
        <ChatSidebarRail
          side={local.side}
          paneId={local.paneId}
          expandLabel={local.expandLabel}
          collapseLabel={local.collapseLabel}
          shortcut={local.shortcut}
          onToggle={local.onToggle}
          railIcon={local.railIcon}
          railActions={local.railActions}
        />
      }
    >
      {local.children}
    </LayoutSidebar>
  );
}

export const Sidebar = ChatSidebar;
