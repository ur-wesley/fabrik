import { createSignal } from 'solid-js';
import type { WikiManifest, WikiStatusResult } from '../../lib/api/wiki';

// Wiki state shared by the reader (which loads it) and the header/page (which show and toggle it).
// Single active wiki instance, so module-level signals stay cleanly synchronized.

export type WikiRightTab = 'outline' | 'ask';

export interface WikiActivePage {
  readonly slug: string;
  readonly title: string;
  readonly parentTitle: string | null;
}

export interface WikiNavigateRequest {
  readonly slug: string;
  readonly anchor: string;
  readonly nonce: number;
}

export const [status, setStatus] = createSignal<WikiStatusResult | null>(null);
export const [manifest, setManifest] = createSignal<WikiManifest | null>(null);
export const [activePage, setActivePage] = createSignal<WikiActivePage | null>(null);
export const [leftSidebarOpen, setLeftSidebarOpen] = createSignal(true);
export const [rightSidebarOpen, setRightSidebarOpen] = createSignal(true);
export const [rightSidebarTab, setRightSidebarTab] = createSignal<WikiRightTab>('outline');
export const [navigateRequest, setNavigateRequestSignal] = createSignal<WikiNavigateRequest | null>(
  null,
);

export const askOpen = (): boolean => rightSidebarOpen() && rightSidebarTab() === 'ask';

export function setAskOpen(open: boolean): void {
  if (open) {
    setRightSidebarTab('ask');
    setRightSidebarOpen(true);
  } else {
    setRightSidebarTab('outline');
  }
}

export function toggleLeftSidebar(): void {
  setLeftSidebarOpen((open) => !open);
}

export function toggleRightSidebar(): void {
  setRightSidebarOpen((open) => !open);
}

let navigateNonce = 0;

export function requestNavigate(slug: string, anchor = ''): void {
  navigateNonce += 1;
  setNavigateRequestSignal({ slug, anchor, nonce: navigateNonce });
}

// The reader calls this after it has handled a request, so a remount does not replay it.
export function clearNavigateRequest(): void {
  setNavigateRequestSignal(null);
}

export function toggleAsk(): void {
  if (askOpen()) {
    setRightSidebarTab('outline');
    return;
  }
  setRightSidebarTab('ask');
  setRightSidebarOpen(true);
}

// Drops what the header and reader show for the previous repo. Called when the repo changes.
export function resetWikiUiState(): void {
  setStatus(null);
  setManifest(null);
  setActivePage(null);
  setRightSidebarTab('outline');
  setNavigateRequestSignal(null);
}

// Clears all wiki UI state between tests.
export function resetWikiUiStoreForTest(): void {
  resetWikiUiState();
  setLeftSidebarOpen(true);
  setRightSidebarOpen(true);
  navigateNonce = 0;
}
