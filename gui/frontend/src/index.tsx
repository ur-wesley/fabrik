import { render } from 'solid-js/web';
import { hydrateGuiPersistence } from './core/gui-persistence';
import { initActiveEnv } from './lib/api/env-runtime';
import './index.css';

async function bootstrap(): Promise<void> {
  await hydrateGuiPersistence();
  // Before any backend call: resolve which environment (local or remote) the proxy routes to.
  await initActiveEnv();
  const [{ initTheme }, { initAppearance }, { FabrikGuiRoot }] = await Promise.all([
    import('./lib/theme'),
    import('./lib/appearance'),
    import('./components/fabrik-gui-root'),
  ]);

  // Before render: sets data-theme so the first paint uses the saved System/Light/Dark choice.
  initTheme();
  // Before render: applies accent/dither/transparency/motion/ligature/density data attributes.
  initAppearance();

  const root = document.querySelector('#root');
  if (root) {
    render(() => <FabrikGuiRoot />, root);
  }
}

void bootstrap();
