import { createContext, useContext, type Accessor } from 'solid-js';
import type { ActionBarDensity } from './action-bar-types';

export interface ActionBarContextValue {
  readonly density: Accessor<ActionBarDensity>;
  readonly compact: Accessor<boolean>;
  readonly containerWidth: Accessor<number | null>;
  readonly inAttachedGroup: Accessor<boolean>;
}

const DEFAULT_ACTION_BAR_CONTEXT: ActionBarContextValue = {
  density: () => 'md',
  compact: () => false,
  containerWidth: () => null,
  inAttachedGroup: () => false,
};

export const ActionBarContext = createContext<ActionBarContextValue>(DEFAULT_ACTION_BAR_CONTEXT);

export function useActionBarContext(): ActionBarContextValue {
  return useContext(ActionBarContext);
}
