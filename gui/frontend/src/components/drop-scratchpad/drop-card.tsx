import { createEffect, createSignal, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { DropItem } from '../../types/drop';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '../ui/context-menu';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { SelectField } from '../ui/select';
import { Textarea } from '../ui/textarea';

const EDIT_KINDS: readonly string[] = ['note', 'idea', 'constraint', 'context'];

const DEFAULT_KIND_META = { icon: 'i-mdi-note-text-outline', dotClass: 'bg-muted' } as const;

const KIND_META: Readonly<Record<string, { readonly icon: string; readonly dotClass: string }>> = {
  idea: { icon: 'i-mdi-lightbulb-outline', dotClass: 'bg-warning' },
  constraint: { icon: 'i-mdi-shield-alert-outline', dotClass: 'bg-danger' },
  context: { icon: 'i-mdi-information-outline', dotClass: 'bg-info' },
  note: DEFAULT_KIND_META,
};

function resolveKindMeta(kind: string): { readonly icon: string; readonly dotClass: string } {
  return KIND_META[kind] ?? DEFAULT_KIND_META;
}

export interface DropCardEditorProps {
  readonly item: DropItem;
  readonly activeProjectId?: string | null;
  readonly activeProjectLabel?: string | null;
  readonly projectLabels?: Readonly<Record<string, string>>;
  readonly onSave: (body: string, kind: string, scopedProjectId: string) => void;
  readonly onCancel: () => void;
}

export function DropCardEditor(props: DropCardEditorProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'activeProjectId',
    'activeProjectLabel',
    'projectLabels',
    'onSave',
    'onCancel',
  ]);
  const [body, setBody] = createSignal('');
  const [kind, setKind] = createSignal('note');
  const [scopedId, setScopedId] = createSignal('');

  createEffect(() => {
    setBody(local.item.body);
    setKind(local.item.kind);
    setScopedId(local.item.project_id ?? '');
  });

  const activeId = (): string => local.activeProjectId ?? '';
  const scopeLabel = (): string =>
    local.projectLabels?.[local.item.project_id] ?? local.activeProjectLabel ?? 'Scoped';

  const scopeOptions = (): { value: string; label: string }[] => {
    const opts: { value: string; label: string }[] = [{ value: '', label: 'Global (unscoped)' }];
    if (activeId() !== '') {
      opts.push({
        value: activeId(),
        label: local.activeProjectLabel ?? 'Current project',
      });
    }
    if (local.item.project_id !== '' && local.item.project_id !== activeId()) {
      opts.push({ value: local.item.project_id, label: scopeLabel() });
    }
    return opts;
  };

  const save = (): void => {
    if (body().trim() === '') {
      return;
    }
    local.onSave(body().trim(), kind(), scopedId());
  };

  return (
    <div class="flex flex-col gap-1.5">
      <Textarea
        value={body()}
        onInput={(event) => setBody(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
            event.preventDefault();
            save();
          }
          if (event.key === 'Escape') {
            event.preventDefault();
            local.onCancel();
          }
        }}
        aria-label={`Edit drop ${local.item.id}`}
        rows={2}
        class="min-h-14 resize-y px-2 py-1.5 text-body"
      />
      <div class="flex items-center gap-1.5">
        <FastTip label="Drop kind" triggerClass="min-w-0">
          <SelectField
            value={kind()}
            onChange={setKind}
            aria-label="Drop kind"
            options={EDIT_KINDS.map((entry) => ({ value: entry, label: entry }))}
            class="h-7 px-1.5 text-body"
          />
        </FastTip>
        <FastTip label="Drop project scope" triggerClass="min-w-0 flex-1">
          <SelectField
            value={scopedId()}
            onChange={setScopedId}
            aria-label="Drop project scope"
            options={scopeOptions()}
            class="h-7 w-full min-w-0 flex-1 px-1.5 text-body"
          />
        </FastTip>
      </div>
      <div class="flex items-center gap-1.5">
        <span class="flex-1" aria-hidden="true" />
        <Button
          variant="primary"
          size="sm"
          onClick={save}
          aria-label={`Save drop ${local.item.id}`}
        >
          Save
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={local.onCancel}
          aria-label={`Cancel editing drop ${local.item.id}`}
        >
          Cancel
        </Button>
      </div>
    </div>
  );
}

export interface DropCardProps {
  readonly item: DropItem;
  readonly editing: boolean;
  readonly activeProjectId?: string | null;
  readonly activeProjectLabel?: string | null;
  readonly projectLabels?: Readonly<Record<string, string>>;
  readonly onToggleScope?: (item: DropItem) => void;
  readonly onStartEdit: (item: DropItem) => void;
  readonly onSaveEdit: (
    item: DropItem,
    body: string,
    kind: string,
    scopedProjectId: string,
  ) => void;
  readonly onCancelEdit: () => void;
  readonly onSelect: (item: DropItem) => void;
  readonly onPromote: (item: DropItem) => void;
  readonly onCopy: (item: DropItem) => void;
  readonly onDelete: (item: DropItem) => void;
  readonly onDragStart: (event: DragEvent, item: DropItem) => void;
}

export function DropCard(props: DropCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'editing',
    'activeProjectId',
    'activeProjectLabel',
    'projectLabels',
    'onToggleScope',
    'onStartEdit',
    'onSaveEdit',
    'onCancelEdit',
    'onSelect',
    'onPromote',
    'onCopy',
    'onDelete',
    'onDragStart',
  ]);

  const isScoped = (): boolean => local.item.project_id.trim() !== '';
  const canToggle = (): boolean =>
    (local.activeProjectId ?? '') !== '' || local.item.project_id.trim() !== '';
  const scopeLabel = (): string =>
    local.projectLabels?.[local.item.project_id] ?? local.activeProjectLabel ?? 'Scoped';
  const kindMeta = () => resolveKindMeta(local.item.kind);

  const renderMenuBody = (kind: 'context' | 'dropdown'): JSX.Element => {
    const Item = kind === 'context' ? ContextMenuItem : DropdownMenuItem;
    const Sep = kind === 'context' ? ContextMenuSeparator : DropdownMenuSeparator;
    return (
      <>
        <Item iconClass="i-mdi-graph-outline" onSelect={() => local.onPromote(local.item)}>
          Send as Root-Node to Graph
        </Item>
        <Item iconClass="i-mdi-pencil-outline" onSelect={() => local.onStartEdit(local.item)}>
          Edit
        </Item>
        <Item iconClass="i-mdi-content-copy" onSelect={() => local.onCopy(local.item)}>
          Copy Text
        </Item>
        <Show when={canToggle()}>
          <Item
            iconClass={isScoped() ? 'i-mdi-earth' : 'i-mdi-folder-outline'}
            onSelect={() => local.onToggleScope?.(local.item)}
          >
            {isScoped()
              ? 'Make Global (unscoped)'
              : `Scope to ${local.activeProjectLabel ?? 'Project'}`}
          </Item>
        </Show>
        <Sep />
        <Item
          variant="destructive"
          iconClass="i-mdi-trash-can-outline"
          onSelect={() => local.onDelete(local.item)}
        >
          Delete
        </Item>
      </>
    );
  };

  return (
    <Show
      when={local.editing}
      fallback={
        <ContextMenuRoot>
          <ContextMenuTrigger
            as="li"
            draggable={false}
            data-drop-copy-body={local.item.body}
            onDragStart={(event: DragEvent) => local.onDragStart(event, local.item)}
            class="group rounded-card border border-card-line bg-card px-2.5 py-2 text-card-fg transition-colors hover:border-line"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-1.5 text-meta">
                <span
                  class={cn('size-1.5 shrink-0 rounded-pill', kindMeta().dotClass)}
                  aria-hidden="true"
                />
                <span class={cn(kindMeta().icon, 'size-3 shrink-0')} aria-hidden="true" />
                <span class="shrink-0 capitalize">{local.item.kind}</span>
                <span class="text-line" aria-hidden="true">
                  ·
                </span>
                <Show
                  when={isScoped()}
                  fallback={
                    <span class="inline-flex min-w-0 items-center gap-1 truncate">
                      <span class="i-mdi-earth size-3 shrink-0" aria-hidden="true" />
                      <span class="truncate">Global</span>
                    </span>
                  }
                >
                  <span class="inline-flex min-w-0 items-center gap-1 truncate text-accent-text">
                    <span class="i-mdi-folder-outline size-3 shrink-0" aria-hidden="true" />
                    <span class="truncate">{scopeLabel()}</span>
                  </span>
                </Show>
              </div>

              <DropdownMenuRoot>
                <DropdownMenuTrigger
                  as={Button}
                  variant="ghost"
                  size="icon"
                  aria-label={`Actions for drop ${local.item.id}`}
                  class="size-6 shrink-0 opacity-70 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
                >
                  <span class="i-mdi-dots-vertical size-3.5" aria-hidden="true" />
                </DropdownMenuTrigger>
                <DropdownMenuContent>{renderMenuBody('dropdown')}</DropdownMenuContent>
              </DropdownMenuRoot>
            </div>

            <RowButton
              onClick={() => local.onStartEdit(local.item)}
              aria-label={`Edit drop ${local.item.id}`}
              class="mt-1 block px-0.5 py-0.5 outline-hidden focus-visible:ring-2 focus-visible:ring-accent hover:bg-transparent"
            >
              <p class="line-clamp-5 whitespace-pre-wrap break-words text-body leading-snug text-fg">
                {local.item.body}
              </p>
            </RowButton>
          </ContextMenuTrigger>
          <ContextMenuContent>{renderMenuBody('context')}</ContextMenuContent>
        </ContextMenuRoot>
      }
    >
      <li class="rounded-card border border-card-line bg-card px-2.5 py-2 text-card-fg">
        <DropCardEditor
          item={local.item}
          activeProjectId={local.activeProjectId}
          activeProjectLabel={local.activeProjectLabel}
          projectLabels={local.projectLabels}
          onSave={(body, kind, scopedId) => local.onSaveEdit(local.item, body, kind, scopedId)}
          onCancel={local.onCancelEdit}
        />
      </li>
    </Show>
  );
}
