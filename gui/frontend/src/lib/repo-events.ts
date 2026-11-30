export const FABRIK_REPO_INITIALIZED = 'fabrik:repo-initialized';

export function notifyRepoInitialized(repo: string): void {
  const path = repo.trim();
  if (path === '') {
    return;
  }
  window.dispatchEvent(new CustomEvent<string>(FABRIK_REPO_INITIALIZED, { detail: path }));
}
