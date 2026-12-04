import {
  createContext,
  splitProps,
  useContext,
  type Accessor,
  type JSX,
  type ParentProps,
  type Setter,
} from 'solid-js';
import type { CanvasDeepLink } from '../types/canvas';

export interface MainLayoutPropsValue {
  readonly activeBoardId: Accessor<string | null>;
  readonly activeProjectId: Accessor<string | null>;
  readonly createMemoryOpen: Accessor<boolean>;
  readonly setCreateMemoryOpen: Setter<boolean>;
  readonly currentRepo: Accessor<string | null>;
  readonly canvas: Accessor<CanvasDeepLink>;
  readonly fallbackScreen: Accessor<string>;
}

const MainLayoutPropsContext = createContext<MainLayoutPropsValue>();

export function MainLayoutPropsProvider(props: ParentProps & MainLayoutPropsValue): JSX.Element {
  const [value, rest] = splitProps(props, [
    'activeBoardId',
    'activeProjectId',
    'createMemoryOpen',
    'setCreateMemoryOpen',
    'currentRepo',
    'canvas',
    'fallbackScreen',
  ]);
  return (
    <MainLayoutPropsContext.Provider value={value}>{rest.children}</MainLayoutPropsContext.Provider>
  );
}

export function useOptionalMainLayoutProps(): MainLayoutPropsValue | undefined {
  return useContext(MainLayoutPropsContext);
}

export function useMainLayoutProps(): MainLayoutPropsValue {
  const ctx = useContext(MainLayoutPropsContext);
  if (ctx === undefined) {
    throw new Error('useMainLayoutProps must be used within MainLayoutPropsProvider');
  }
  return ctx;
}
