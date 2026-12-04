import { api } from '../../lib/api';
import type { WikiManifest, WikiStatusResult } from '../../lib/api/wiki';
import type { WikiPageContent } from '../../lib/api/workspace';
import {
  cancelEffect,
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
  notifyEffect,
  type MachineSnapshot,
} from '../../lib/decision-machine';
import { fetchWikiPage } from './wiki-reader-loading';

export interface WikiPageLoadInput {
  readonly repo: string;
  readonly slug: string;
  readonly anchor: string;
  readonly fallbackSlug: string;
}

export interface WikiPageHandlers {
  readonly onLoaded: (input: WikiPageLoadInput, page: WikiPageContent) => void;
  readonly onError: (input: WikiPageLoadInput, error: unknown) => void;
}

type WikiPageState = 'idle' | 'loading' | 'ready';

type WikiPageContext = WikiPageLoadInput;

type WikiPageEvent =
  | ({ readonly type: 'LOAD' } & WikiPageLoadInput)
  | { readonly type: 'CANCEL'; readonly repo: string }
  | { readonly type: '$OK'; readonly page: WikiPageContent }
  | { readonly type: '$ERR'; readonly error: string };

const PAGE_READ_ID = 'wiki-page:read';

function emptyPageContext(repo = ''): WikiPageContext {
  return { repo, slug: '', anchor: '', fallbackSlug: '' };
}

/**
 * Reads one wiki page at a time. A new read (or a cancel) aborts the previous one, so a slow
 * response for a page or repo the reader already left can never be applied.
 */
export function createWikiPageMachine(handlers: WikiPageHandlers) {
  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      _snap: MachineSnapshot<WikiPageState, WikiPageContext>,
      ev: Extract<WikiPageEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: {
        repo: ev.repo,
        slug: ev.slug,
        anchor: ev.anchor,
        fallbackSlug: ev.fallbackSlug,
      },
      effects: [
        invokeTask<WikiPageContext, WikiPageEvent, WikiPageContent>({
          id: PAGE_READ_ID,
          cancelPrevious: true,
          run: (ctx) => fetchWikiPage(ctx.repo, ctx.slug),
          onOk: (page) => ({ type: '$OK', page }),
          onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
        }),
      ],
    }),
  };

  const okRule = {
    target: 'ready' as const,
    reduce: (
      _snap: MachineSnapshot<WikiPageState, WikiPageContext>,
      ev: Extract<WikiPageEvent, { readonly type: '$OK' }>,
    ) => ({
      effects: [
        notifyEffect<WikiPageContext>((ctx) => handlers.onLoaded(ctx, ev.page), 'wiki-page:loaded'),
      ],
    }),
  };

  const errorRule = {
    target: 'ready' as const,
    reduce: (
      _snap: MachineSnapshot<WikiPageState, WikiPageContext>,
      ev: Extract<WikiPageEvent, { readonly type: '$ERR' }>,
    ) => ({
      effects: [
        notifyEffect<WikiPageContext>((ctx) => handlers.onError(ctx, ev.error), 'wiki-page:error'),
      ],
    }),
  };

  return createDecisionMachine<WikiPageState, WikiPageContext, WikiPageEvent>({
    id: 'wiki-page',
    initial: 'idle',
    initialContext: () => emptyPageContext(),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: { on: { LOAD: loadRule, $OK: okRule, $ERR: errorRule } },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CANCEL: {
        target: 'idle',
        reenter: true,
        reduce: (
          _snap: MachineSnapshot<WikiPageState, WikiPageContext>,
          ev: Extract<WikiPageEvent, { readonly type: 'CANCEL' }>,
        ) => ({
          context: emptyPageContext(ev.repo),
          effects: [cancelEffect(PAGE_READ_ID)],
        }),
      },
    },
  });
}

export interface WikiManifestHandlers {
  readonly onManifest: (manifest: WikiManifest, repo: string) => void;
  readonly onStatus: (status: WikiStatusResult) => void;
  readonly onListError: () => void;
}

type WikiManifestState = 'idle' | 'loading' | 'ready';

interface WikiManifestContext {
  readonly repo: string;
  readonly slug: string;
  readonly ok: boolean;
}

type WikiManifestEvent =
  | { readonly type: 'LOAD'; readonly repo: string; readonly slug: string }
  | { readonly type: 'CANCEL'; readonly repo: string }
  | { readonly type: '$LIST_OK'; readonly manifest: WikiManifest }
  | { readonly type: '$LIST_ERR' }
  | { readonly type: '$STATUS'; readonly repo: string; readonly status: WikiStatusResult | null };

const LIST_ID = 'wiki-manifest:list';
const STATUS_ID = 'wiki-manifest:status';

function emptyManifestContext(repo = ''): WikiManifestContext {
  return { repo, slug: '', ok: false };
}

/**
 * Loads the wiki manifest, then its freshness status in the background. A repo switch or a newer
 * load replaces the previous request, and the status chip never blocks the page.
 */
export function createWikiManifestMachine(handlers: WikiManifestHandlers) {
  const statusTask = () =>
    invokeTask<WikiManifestContext, WikiManifestEvent, WikiStatusResult>({
      id: STATUS_ID,
      cancelPrevious: true,
      run: (ctx) => api.wikiStatus(ctx.repo),
      onOk: (status, ctx) => ({ type: '$STATUS', repo: ctx.repo, status }),
      onErr: (_err, ctx) => ({ type: '$STATUS', repo: ctx.repo, status: null }),
    });

  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      _snap: MachineSnapshot<WikiManifestState, WikiManifestContext>,
      ev: Extract<WikiManifestEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: { repo: ev.repo, slug: ev.slug, ok: false },
      effects: [
        invokeTask<WikiManifestContext, WikiManifestEvent, WikiManifest>({
          id: LIST_ID,
          cancelPrevious: true,
          run: (ctx) => api.wikiList(ctx.repo),
          onOk: (manifest) => ({ type: '$LIST_OK', manifest }),
          onErr: () => ({ type: '$LIST_ERR' }),
        }),
      ],
    }),
  };

  return createDecisionMachine<WikiManifestState, WikiManifestContext, WikiManifestEvent>({
    id: 'wiki-manifest',
    initial: 'idle',
    initialContext: () => emptyManifestContext(),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: {
        on: {
          LOAD: loadRule,
          $LIST_OK: {
            target: 'ready',
            reduce: (
              snap: MachineSnapshot<WikiManifestState, WikiManifestContext>,
              ev: Extract<WikiManifestEvent, { readonly type: '$LIST_OK' }>,
            ) => ({
              context: { ...snap.context, ok: true },
              effects: [
                notifyEffect<WikiManifestContext>(
                  (ctx) => handlers.onManifest(ev.manifest, ctx.repo),
                  'wiki-manifest:apply',
                ),
                statusTask(),
              ],
            }),
          },
          $LIST_ERR: {
            target: 'ready',
            reduce: () => ({
              effects: [
                notifyEffect<WikiManifestContext>(
                  () => handlers.onListError(),
                  'wiki-manifest:error',
                ),
              ],
            }),
          },
        },
      },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CANCEL: {
        target: 'idle',
        reenter: true,
        reduce: (
          _snap: MachineSnapshot<WikiManifestState, WikiManifestContext>,
          ev: Extract<WikiManifestEvent, { readonly type: 'CANCEL' }>,
        ) => ({
          context: emptyManifestContext(ev.repo),
          effects: [cancelEffect(LIST_ID), cancelEffect(STATUS_ID)],
        }),
      },
      $STATUS: {
        guard: (
          snap: MachineSnapshot<WikiManifestState, WikiManifestContext>,
          ev: Extract<WikiManifestEvent, { readonly type: '$STATUS' }>,
        ) => ev.repo === snap.context.repo,
        reduce: (
          _snap: MachineSnapshot<WikiManifestState, WikiManifestContext>,
          ev: Extract<WikiManifestEvent, { readonly type: '$STATUS' }>,
        ) => {
          const nextStatus = ev.status;
          return nextStatus === null
            ? {}
            : {
                effects: [
                  notifyEffect<WikiManifestContext>(
                    () => handlers.onStatus(nextStatus),
                    'wiki-manifest:status',
                  ),
                ],
              };
        },
      },
    },
  });
}
