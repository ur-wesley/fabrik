import type { JSX } from 'solid-js';
import { FabrikShell } from './components/fabrik-shell';
import { AppProvider } from './context/app-context';
import { RouterLocationSync } from './lib/router-sync';

export function App(): JSX.Element {
  return (
    <AppProvider>
      <RouterLocationSync />
      <FabrikShell />
    </AppProvider>
  );
}
