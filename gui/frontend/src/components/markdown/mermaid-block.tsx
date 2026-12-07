import { IconButton } from '../ui/icon-button';
import { Button } from '../ui/button';
import type { renderToString } from 'katex';
import type { Mounted, MountOptions, MathResolver } from 'pele';
import type * as PeleLazyModule from 'pele/lazy';
import { createEffect, createSignal, onCleanup, Show, splitProps } from 'solid-js';
import type { JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { isDarkTheme } from '../../lib/theme';
import { FastTip } from '../ui/action-tooltip';
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from '../ui/dialog';
import { cn } from '../../lib/utils';

export interface MermaidBlockProps {
  readonly code: string;
  readonly class?: string;
  readonly expandable?: boolean;
}

type KatexRenderToString = typeof renderToString;

let pelePromise: Promise<typeof PeleLazyModule> | null = null;
let katexPromise: Promise<void> | null = null;
let katexRenderToString: KatexRenderToString | null = null;
let mathResolver: MathResolver | undefined;

function loadPele(): Promise<typeof PeleLazyModule> {
  if (pelePromise === null) {
    pelePromise = import('pele/lazy');
  }
  return pelePromise;
}

/**
 * Lazily loads KaTeX and its stylesheet. Diagram math only appears in a slice of
 * Mermaid blocks, so KaTeX stays out of the startup bundle.
 */
function loadKatex(): Promise<void> {
  if (katexPromise === null) {
    katexPromise = Promise.all([import('katex'), import('katex/dist/katex.min.css')])
      .then(([katex]) => {
        katexRenderToString = katex.renderToString;
      })
      .catch((error: unknown) => {
        katexPromise = null;
        throw error;
      });
  }
  return katexPromise;
}

function ensureMathResolver(): MathResolver {
  if (mathResolver !== undefined) {
    return mathResolver;
  }
  const probe = document.createElement('div');
  probe.style.cssText =
    'position:absolute;left:-9999px;visibility:hidden;display:inline-block;white-space:nowrap';
  document.body.append(probe);
  mathResolver = (tex: string, size: number) => {
    const render = katexRenderToString;
    if (render === null) {
      return null;
    }
    try {
      probe.innerHTML = render(tex, { displayMode: true, output: 'mathml' });
    } catch {
      return null;
    }
    probe.style.fontSize = `${size}px`;
    const expression = probe.querySelector('math');
    if (expression === null) {
      return null;
    }
    const { width, height } = expression.getBoundingClientRect();
    return { html: expression.outerHTML, width, height };
  };
  return mathResolver;
}

export function MermaidBlock(props: MermaidBlockProps): JSX.Element {
  const [local, others] = splitProps(props, ['code', 'class', 'expandable']);
  const [rendered, setRendered] = createSignal(false);
  const [failed, setFailed] = createSignal(false);
  const [showSource, setShowSource] = createSignal(false);
  const [copied, setCopied] = createSignal(false);
  const [expanded, setExpanded] = createSignal(false);
  const dark = isDarkTheme;

  let hostEl: HTMLDivElement | undefined;
  let mounted: Mounted | undefined;

  const mountOptions = (): MountOptions => ({
    zoom: 'auto',
    math: ensureMathResolver(),
    onRender: () => {
      setRendered(true);
      setFailed(false);
    },
    onError: () => {
      setRendered(false);
      setFailed(true);
      hostEl?.replaceChildren();
    },
  });

  createEffect(() => {
    const code = local.code;
    const showDiagram = !showSource();
    // Subscribe to the theme so System/Light/Dark flips re-mount with fresh tokens.
    void dark();
    const trimmed = code.trim();
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
      mounted?.destroy();
      mounted = undefined;
    });

    if (!showDiagram || trimmed === '' || hostEl === undefined) {
      setRendered(false);
      setFailed(false);
      mounted?.destroy();
      mounted = undefined;
      hostEl?.replaceChildren();
      return;
    }

    void Promise.all([loadPele(), loadKatex().catch(() => undefined)]).then(async ([pele]) => {
      if (cancelled || hostEl === undefined) {
        return;
      }
      const options = mountOptions();
      if (mounted !== undefined) {
        mounted.update(code, options);
      } else {
        const nextMounted = await pele.mountAsync(hostEl, code, options);
        if (cancelled) {
          nextMounted.destroy();
          return;
        }
        mounted = nextMounted;
      }
      if (cancelled) {
        mounted.destroy();
        mounted = undefined;
        return;
      }
      if (mounted.result !== undefined) {
        setRendered(true);
        setFailed(false);
      } else if (mounted.error !== undefined) {
        setFailed(true);
        setRendered(false);
        hostEl.replaceChildren();
      }
    });
  });

  createEffect(() => {
    // Refresh on theme flips; pele inherits light/dark via CSS vars in index.css.
    void dark();
    if (!showSource() && rendered()) {
      mounted?.refresh();
    }
  });

  const copySource = (): void => {
    void navigator.clipboard
      .writeText(local.code)
      .then(() => {
        setCopied(true);
        toast('Diagram source copied');
        window.setTimeout(() => {
          setCopied(false);
        }, 1500);
      })
      .catch(() => {
        toast('Copy failed');
      });
  };

  return (
    <div
      class={cn('overflow-hidden rounded-card border border-line bg-raised', local.class)}
      {...others}
    >
      <div class="flex items-center gap-2 border-b border-line px-2.5 py-1.5">
        <span class="i-mdi-chart-timeline-variant size-4 shrink-0 text-muted" aria-hidden="true" />
        <span class="flex-1 text-meta font-medium text-muted">Diagram</span>
        <Show when={local.expandable !== false}>
          <FastTip label="Expand diagram">
            <IconButton
              size="sm"
              icon="i-mdi-arrow-expand"
              label="Expand diagram"
              onClick={() => setExpanded(true)}
            />
          </FastTip>
        </Show>
        <FastTip label={showSource() ? 'Show diagram' : 'Show source'}>
          <Button
            variant="ghost"
            size="sm"
            class="rounded-control px-2 py-1 text-body font-medium text-muted outline-none hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
            onClick={() => {
              setShowSource((visible) => !visible);
            }}
            type="button"
          >
            {showSource() ? 'Diagram' : 'Source'}
          </Button>
        </FastTip>
        <FastTip label="Copy source">
          <IconButton
            size="sm"
            icon={copied() ? 'i-mdi-check' : 'i-mdi-content-copy'}
            label="Copy diagram source"
            onClick={copySource}
          />
        </FastTip>
      </div>
      <Show
        fallback={
          <pre class="overflow-x-auto p-2.5 text-code leading-relaxed text-fg">{local.code}</pre>
        }
        when={!showSource()}
      >
        <div
          ref={(el) => {
            hostEl = el;
          }}
          class={cn(
            'pele mermaid-block-svg min-w-0 overflow-x-auto p-2',
            local.expandable !== false && 'min-h-72',
            !rendered() && 'hidden',
          )}
        />
        <Show when={!rendered()}>
          <div class="p-2.5">
            <Show when={failed()}>
              <p class="mb-2 text-meta">Diagram renders when the syntax completes…</p>
            </Show>
            <pre class="overflow-x-auto text-code leading-relaxed text-fg">{local.code}</pre>
          </div>
        </Show>
      </Show>
      <Show when={local.expandable !== false && expanded()}>
        <Dialog open={expanded()} onOpenChange={setExpanded}>
          <DialogContent size="xl" height="h-[min(52rem,88vh)]" class="w-[min(88rem,96vw)]">
            <DialogHeader>
              <DialogTitle>Diagram</DialogTitle>
            </DialogHeader>
            <DialogBody class="min-h-0 flex-1 overflow-auto p-4">
              <MermaidBlock code={local.code} expandable={false} />
            </DialogBody>
          </DialogContent>
        </Dialog>
      </Show>
    </div>
  );
}
