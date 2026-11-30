/**
 * Claims Mod+D for "duplicate the selected flow node" when a node is selected. The global
 * Mod+D binding (workspace drop drawer) listens on window in the bubble phase, so the flows
 * screen must register in the capture phase and stop the event there. Returns false, and leaves
 * the event alone, when no node is selected so the global binding keeps working.
 */
export function claimFlowDuplicateShortcut(
  event: Pick<
    KeyboardEvent,
    'key' | 'ctrlKey' | 'metaKey' | 'preventDefault' | 'stopImmediatePropagation'
  >,
  selectedNodeId: string | null,
): boolean {
  if (selectedNodeId === null) return false;
  if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'd') return false;
  event.preventDefault();
  event.stopImmediatePropagation();
  return true;
}
