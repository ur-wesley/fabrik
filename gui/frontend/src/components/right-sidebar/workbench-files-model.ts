export const FILE_LIMIT = 500;
export function matchingChangedFiles(paths: readonly string[], query: string) {
  const q = query.trim().toLowerCase();
  return paths
    .filter((path) => path.toLowerCase().includes(q))
    .toSorted((a, b) => a.localeCompare(b))
    .map((path) => {
      const idx = path.lastIndexOf('/');
      return { path, dir: idx >= 0 ? path.slice(0, idx) : '', name: path.slice(idx + 1) };
    });
}
