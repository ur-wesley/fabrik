export const FABRIK_ISSUES_CHANGED = 'fabrik:issues-changed';

export function notifyIssuesChanged(repo: string): void {
  const path = repo.trim();
  if (path === '') {
    return;
  }
  window.dispatchEvent(new CustomEvent<string>(FABRIK_ISSUES_CHANGED, { detail: path }));
}

export function notifyIssuesChangedIfAnyClosed(
  repo: string,
  closed: readonly string[] | null | undefined,
): void {
  if ((closed ?? []).length > 0) {
    notifyIssuesChanged(repo);
  }
}
