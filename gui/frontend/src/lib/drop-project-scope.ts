export function filterDropItemsForProject<T extends { readonly project_id?: string | null }>(
  items: readonly T[],
  projectId: string | null,
): readonly T[] {
  if (projectId === null || projectId === '') {
    return items.filter((item) => (item.project_id ?? '').trim() === '');
  }
  return items.filter((item) => (item.project_id ?? '').trim() === projectId);
}
