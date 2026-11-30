/**
 * Suppresses the WebView native context menu everywhere.
 *
 * The listener runs on the document in the bubble phase and only calls
 * `preventDefault()` — never `stopPropagation()`, never capture. Ordering is
 * what keeps custom Kobalte menus working: Solid delegates `contextmenu` to a
 * single document listener registered while triggers render, and Kobalte's
 * trigger handler runs there first — it calls `preventDefault()` itself and
 * opens the menu. This suppressor is installed later (from the root's
 * `onMount`, after children render), so for handled events its extra
 * `preventDefault()` is a harmless no-op; only unhandled (native) menus are
 * affected. Tests must mirror production: render first, then install.
 *
 * Wails v3 additionally honors `:root { --default-contextmenu: hide; }`, but
 * that hook is skipped in debug builds, so this listener is what suppresses
 * the native menu in browser debug and Wails alike.
 *
 * Returns an uninstall function; callers must run it on cleanup.
 */
function suppressNativeContextMenu(event: Event): void {
  event.preventDefault();
}

export function installNativeContextMenuSuppression(): () => void {
  if (typeof document === 'undefined') {
    return () => {};
  }
  document.addEventListener('contextmenu', suppressNativeContextMenu);
  return () => {
    document.removeEventListener('contextmenu', suppressNativeContextMenu);
  };
}
