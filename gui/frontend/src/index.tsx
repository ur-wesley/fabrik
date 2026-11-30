import { render } from 'solid-js/web';
import { FabrikGuiRoot } from './components/fabrik-gui-root';
import { initTheme } from './lib/theme';
import './index.css';

// Before render: sets data-theme so the first paint uses the saved System/Light/Dark choice.
initTheme();

const root = document.querySelector('#root');

if (root) {
  render(() => <FabrikGuiRoot />, root);
}
