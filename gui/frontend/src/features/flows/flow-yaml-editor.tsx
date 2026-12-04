import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import {
  highlightCodeLines,
  type HighlightedToken,
} from '../../components/markdown/markdown-shiki';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Textarea } from '../../components/ui/textarea';
import { api } from '../../lib/api';
import { writeClipboardText } from '../../lib/clipboard';
import { buildWorkflowSavePayload, parseFlowDefinitionJson } from '../../stores/flow-store-helpers';
import type { FlowDefinition, FlowValidationReport } from '../../types/flow';

export interface FlowYamlEditorProps {
  readonly definition: FlowDefinition | null;
  readonly validation?: FlowValidationReport;
  readonly onApplyDefinition: (next: FlowDefinition) => void;
}

export function FlowYamlEditor(props: FlowYamlEditorProps): JSX.Element {
  const [local] = splitProps(props, ['definition', 'validation', 'onApplyDefinition']);
  const [yamlText, setYamlText] = createSignal('');
  const [parseError, setParseError] = createSignal<string | null>(null);
  const [dirtyText, setDirtyText] = createSignal(false);
  const [highlightedLines, setHighlightedLines] = createSignal<
    readonly (readonly HighlightedToken[])[] | null
  >(null);

  let preRef: HTMLPreElement | undefined;
  let gutterRef: HTMLDivElement | undefined;
  let editorRef: HTMLTextAreaElement | undefined;

  const rawLines = createMemo(() => yamlText().split('\n'));

  const tokensForLine = (index: number, rawLine: string): readonly HighlightedToken[] | null => {
    const toks = highlightedLines()?.[index];
    if (!toks) return null;
    return toks.map((t) => t.content).join('') === rawLine ? toks : null;
  };

  createEffect(() => {
    const text = yamlText();
    if (text === '') {
      setHighlightedLines(null);
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void highlightCodeLines(text, 'yaml').then((lines) => {
      if (!cancelled && lines !== null) {
        setHighlightedLines(lines);
      }
    });
  });

  createEffect(() => {
    const def = local.definition;
    if (!def || dirtyText()) return;
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    const payload = buildWorkflowSavePayload(def, def.slug, def.title);
    void api.canvasWorkflowToYAML(payload).then((res) => {
      if (cancelled) return;
      if (res.isOk()) {
        setYamlText(res.value);
        setParseError(null);
      } else {
        setParseError(res.error.message);
      }
    });
  });

  const syncScroll = (target: HTMLTextAreaElement): void => {
    if (preRef) {
      preRef.scrollTop = target.scrollTop;
      preRef.scrollLeft = target.scrollLeft;
    }
    if (gutterRef) {
      gutterRef.scrollTop = target.scrollTop;
    }
  };

  const handleEditorKeyDown = (e: KeyboardEvent & { currentTarget: HTMLTextAreaElement }): void => {
    if (e.key !== 'Tab' || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    const el = e.currentTarget;
    const start = el.selectionStart ?? 0;
    const end = el.selectionEnd ?? start;
    const next = `${el.value.slice(0, start)}  ${el.value.slice(end)}`;
    setYamlText(next);
    setDirtyText(true);
    queueMicrotask(() => {
      if (editorRef) {
        editorRef.selectionStart = start + 2;
        editorRef.selectionEnd = start + 2;
      }
    });
  };

  const handleApply = async (): Promise<void> => {
    const res = await api.canvasParseWorkflowYAML(yamlText());
    if (res.isErr()) {
      setParseError(res.error.message);
      return;
    }
    const normalized = parseFlowDefinitionJson(JSON.stringify(res.value));
    if (normalized.nodes.length === 0) {
      setParseError('YAML must contain at least one node');
      return;
    }
    setParseError(null);
    setDirtyText(false);
    local.onApplyDefinition(normalized);
    toast.success('Applied YAML changes to canvas');
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-2 bg-base p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span class="text-body-strong text-fg">Workflow YAML</span>
          <Badge variant={dirtyText() ? 'warning' : 'neutral'}>
            {dirtyText() ? 'Unapplied edits' : 'Synced with canvas'}
          </Badge>
        </div>
        <div class="flex items-center gap-1.5">
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              void writeClipboardText(yamlText()).then(() => toast.success('Copied YAML'))
            }
          >
            Copy YAML
          </Button>
          <Show when={dirtyText()}>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                setDirtyText(false);
                setParseError(null);
              }}
            >
              Revert
            </Button>
          </Show>
          <Button
            size="sm"
            variant="primary"
            disabled={!dirtyText()}
            onClick={() => void handleApply()}
          >
            Apply to Canvas
          </Button>
        </div>
      </div>

      <Show when={parseError()}>
        {(err) => (
          <div class="rounded-control border border-danger/40 bg-danger-bg px-3 py-1.5 text-body text-danger">
            {err()}
          </div>
        )}
      </Show>

      <Show when={(local.validation?.errors.length ?? 0) > 0}>
        <div class="flex flex-col gap-1 rounded-control border border-danger/40 bg-danger-bg px-3 py-2 text-body text-danger">
          <For each={local.validation?.errors ?? []}>{(item) => <span>• {item.message}</span>}</For>
        </div>
      </Show>

      <div class="relative flex min-h-0 flex-1 overflow-hidden rounded-control border border-line bg-field focus-within:border-accent">
        <div
          ref={(el) => {
            gutterRef = el;
          }}
          aria-hidden="true"
          data-testid="yaml-line-gutter"
          style={{ 'line-height': '20px' }}
          class="tnum w-11 shrink-0 overflow-hidden border-r border-line/60 bg-panel/30 py-3 pr-2.5 text-right text-code text-muted select-none"
        >
          <For each={rawLines()}>{(_, idx) => <div class="h-5">{idx() + 1}</div>}</For>
          <div class="h-6" />
        </div>

        <div class="relative min-h-0 min-w-0 flex-1 overflow-hidden">
          <pre
            ref={(el) => {
              preRef = el;
            }}
            aria-hidden="true"
            style={{ 'line-height': '20px', 'tab-size': 2 }}
            class="code-viewer-shiki pointer-events-none absolute inset-0 m-0 overflow-hidden whitespace-pre p-3 text-code text-fg"
          >
            <For each={rawLines()}>
              {(line, idx) => (
                <div class="h-5 whitespace-pre">
                  <Show when={tokensForLine(idx(), line)} fallback={line === '' ? '\u00a0' : line}>
                    {(lineTokens) => (
                      <Show when={lineTokens().length > 0} fallback={'\u00a0'}>
                        <For each={lineTokens()}>
                          {(tok) => <span style={tok.htmlStyle}>{tok.content}</span>}
                        </For>
                      </Show>
                    )}
                  </Show>
                </div>
              )}
            </For>
            <div class="h-6" />
          </pre>

          <Textarea
            ref={(el) => {
              editorRef = el;
            }}
            variant="bare"
            aria-label="Workflow YAML editor"
            spellcheck={false}
            wrap="off"
            style={{
              'line-height': '20px',
              'tab-size': 2,
              '-webkit-text-fill-color': 'transparent',
            }}
            class="relative z-10 h-full w-full resize-none overflow-auto whitespace-pre bg-transparent p-3 text-code text-transparent caret-fg selection:bg-accent/25"
            value={yamlText()}
            onInput={(e) => {
              setYamlText(e.currentTarget.value);
              setDirtyText(true);
            }}
            onScroll={(e) => syncScroll(e.currentTarget)}
            onKeyDown={handleEditorKeyDown}
          />
        </div>
      </div>
    </div>
  );
}
