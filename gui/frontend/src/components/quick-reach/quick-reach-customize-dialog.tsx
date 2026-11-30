import { createEffect, createSignal, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import { QuickReachIcon } from './quick-reach-icon';
import {
  toQuickReachKind,
  toQuickReachOpenWith,
  type QuickReachGroup,
  type QuickReachItem,
  type QuickReachKind,
  type QuickReachOpenWith,
} from '../../types/quick-reach';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../ui/dialog';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';
import { QuickReachAppearanceFields } from './quick-reach-appearance-fields';
import { QuickReachBundleBody } from './quick-reach-bundle-body';
import { QuickReachGroupFields } from './quick-reach-group-fields';

export type CustomizeDialogTarget =
  | {
      readonly mode: 'item';
      readonly item?: QuickReachItem;
      readonly defaultKind?: QuickReachKind;
      readonly defaultGroupId?: string;
    }
  | { readonly mode: 'group'; readonly group?: QuickReachGroup }
  | { readonly mode: 'bundle' };

export interface QuickReachCustomizeDialogProps {
  readonly target: CustomizeDialogTarget | null;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly onClose: () => void;
}

const KIND_OPTIONS: readonly { readonly value: QuickReachKind; readonly label: string }[] = [
  { value: 'binary', label: 'Binary / Executable' },
  { value: 'command', label: 'Shell Command' },
  { value: 'dir', label: 'Directory / Folder' },
  { value: 'file', label: 'Text / Code / File' },
  { value: 'image', label: 'Image' },
  { value: 'url', label: 'URL / Web Link' },
  { value: 'stack', label: 'Workspace Stack' },
];

const OPEN_WITH_OPTIONS: readonly { readonly value: QuickReachOpenWith; readonly label: string }[] =
  [
    { value: 'default', label: 'OS Default / Launch' },
    { value: 'editor', label: 'External Code Editor' },
    { value: 'terminal', label: 'Fabrik Terminal' },
    { value: 'viewer', label: 'In-App File Viewer (repo files)' },
  ];

function targetFieldLabel(k: QuickReachKind): string {
  if (k === 'url') {
    return 'URL';
  }
  if (k === 'command') {
    return 'Command / Binary';
  }
  return 'Path / Target';
}

function targetFieldPlaceholder(k: QuickReachKind): string {
  if (k === 'url') {
    return 'https://…';
  }
  if (k === 'command') {
    return 'code, lazygit, bun run dev…';
  }
  return 'C:\\path\\to\\target';
}

export function QuickReachCustomizeDialog(props: QuickReachCustomizeDialogProps): JSX.Element {
  const [local] = splitProps(props, [
    'target',
    'activeProjectKey',
    'activeProjectLabel',
    'onClose',
  ]);
  const store = useQuickReachStore();

  const [label, setLabel] = createSignal('');
  const [kind, setKind] = createSignal<QuickReachKind>('file');
  const [targetVal, setTargetVal] = createSignal('');
  const [args, setArgs] = createSignal('');
  const [workingDir, setWorkingDir] = createSignal('');
  const [openWith, setOpenWith] = createSignal<QuickReachOpenWith>('default');
  const [groupId, setGroupId] = createSignal('');
  const [stackId, setStackId] = createSignal('');
  const [projectKey, setProjectKey] = createSignal('');
  const [icon, setIcon] = createSignal('');
  const [color, setColor] = createSignal('default');
  const [pinnedToRail, setPinnedToRail] = createSignal(false);
  const [discoverMsg, setDiscoverMsg] = createSignal('');
  const [bundleJson, setBundleJson] = createSignal('');

  createEffect(() => {
    const t = local.target;
    setDiscoverMsg('');
    if (t === null) {
      return;
    }
    if (t.mode === 'item') {
      const it = t.item;
      setLabel(it?.label ?? '');
      setKind(it?.kind ?? t.defaultKind ?? 'file');
      setTargetVal(it?.target ?? '');
      setArgs(it?.args ?? '');
      setWorkingDir(it?.working_dir ?? '');
      setOpenWith(toQuickReachOpenWith(it?.open_with));
      setGroupId(it?.group_id ?? t.defaultGroupId ?? '');
      setStackId(it?.stack_id ?? '');
      setProjectKey(it?.project_key ?? local.activeProjectKey);
      setIcon(it?.icon ?? '');
      setColor(it?.color ?? 'default');
      setPinnedToRail(it?.pinned_to_rail ?? false);
      return;
    }
    if (t.mode === 'group') {
      const g = t.group;
      setLabel(g?.name ?? '');
      setProjectKey(g?.project_key ?? '');
      setIcon(g?.icon ?? 'i-mdi-folder-outline');
      setColor(g?.color ?? 'default');
      return;
    }
    if (t.mode === 'bundle') {
      setBundleJson('');
      void store.actions.exportBundle('').then((exported) => {
        if (exported !== null) {
          setBundleJson(exported);
        }
      });
    }
  });

  const handleBrowse = async (pickerKind: 'file' | 'dir'): Promise<void> => {
    const res = await api.qrPickPaths(pickerKind, local.activeProjectKey);
    if (res.isOk() && res.value.length > 0) {
      const picked = res.value[0] ?? '';
      setTargetVal(picked);
      if (label().trim() === '') {
        const base = picked.replaceAll('\\', '/').split('/').at(-1) ?? picked;
        setLabel(base);
      }
      if (pickerKind === 'file') {
        const probe = await api.qrProbePath(picked);
        if (probe.isOk()) {
          setKind(toQuickReachKind(probe.value.kind));
        }
      } else {
        setKind('dir');
      }
    }
  };

  const handleTestDiscover = async (): Promise<void> => {
    const res = await store.actions.discoverExecutable(targetVal(), workingDir());
    setDiscoverMsg(res.message);
  };

  const handleSave = async (): Promise<void> => {
    const t = local.target;
    if (t === null) {
      return;
    }
    if (t.mode === 'item') {
      const effectiveTarget = kind() === 'stack' ? stackId() : targetVal().trim();
      const effectiveLabel =
        label().trim() ||
        (kind() === 'stack'
          ? (store.state.stacks().find((s) => s.id === stackId())?.name ?? 'Stack')
          : (effectiveTarget.replaceAll('\\', '/').split('/').at(-1) ?? effectiveTarget));
      if (effectiveLabel === '' || effectiveTarget === '') {
        toast.error('Label and target are required');
        return;
      }
      const saved = await store.actions.upsertItem({
        id: t.item?.id,
        label: effectiveLabel,
        kind: kind(),
        target: effectiveTarget,
        args: args().trim(),
        working_dir: workingDir().trim(),
        open_with: openWith(),
        group_id: groupId(),
        stack_id: kind() === 'stack' ? stackId() : '',
        project_key: projectKey(),
        icon: icon(),
        color: color(),
        pinned_to_rail: pinnedToRail(),
      });
      if (saved !== null) {
        local.onClose();
      }
      return;
    }
    if (t.mode === 'group') {
      if (label().trim() === '') {
        toast.error('Group name is required');
        return;
      }
      const saved = await store.actions.upsertGroup({
        id: t.group?.id,
        name: label().trim(),
        project_key: projectKey(),
        icon: icon() || 'i-mdi-folder-outline',
        color: color(),
      });
      if (saved !== null) {
        local.onClose();
      }
    }
  };

  const handleImportBundle = async (): Promise<void> => {
    const raw = bundleJson().trim();
    if (raw === '') {
      toast.error('Paste JSON bundle first');
      return;
    }
    const ok = await store.actions.importBundle(raw, local.activeProjectKey);
    if (ok) {
      local.onClose();
    }
  };

  const titleText = (): string => {
    const t = local.target;
    if (t?.mode === 'group') {
      return t.group !== undefined ? 'Customize Group' : 'New Quick Reach Group';
    }
    if (t?.mode === 'bundle') {
      return 'Export / Import Quick Reach';
    }
    return t?.item !== undefined ? 'Customize Shortcut' : 'Add Quick Reach Shortcut';
  };

  return (
    <Dialog open={local.target !== null} onOpenChange={(open) => !open && local.onClose()} modal>
      <DialogContent size="sm">
        <DialogHeader
          closeLabel="Close customize dialog"
          icon={
            <Show
              when={local.target?.mode !== 'bundle'}
              fallback={
                <span class="i-mdi-swap-horizontal size-4 text-accent-text" aria-hidden="true" />
              }
            >
              <QuickReachIcon
                kind={local.target?.mode === 'group' ? 'dir' : kind()}
                target={targetVal()}
                workingDir={workingDir()}
                customIcon={icon()}
                class="text-accent-text"
              />
            </Show>
          }
        >
          <DialogTitle>{titleText()}</DialogTitle>
        </DialogHeader>

        <DialogBody class="flex flex-col gap-3 p-4 text-sm">
          <Show when={local.target?.mode === 'bundle'}>
            <QuickReachBundleBody
              bundleJson={bundleJson()}
              onChange={setBundleJson}
              onImport={() => void handleImportBundle()}
            />
          </Show>

          <Show when={local.target?.mode === 'item'}>
            <div class="grid grid-cols-2 gap-2.5">
              <div class="flex flex-col gap-1">
                <label class="text-meta" for="qr-item-label">
                  Label
                </label>
                <Input
                  id="qr-item-label"
                  value={label()}
                  onInput={(e) => setLabel(e.currentTarget.value)}
                  placeholder="Display name"
                />
              </div>
              <div class="flex flex-col gap-1">
                <label class="text-meta">Kind</label>
                <SelectField
                  value={kind()}
                  onChange={(v) => setKind(toQuickReachKind(v))}
                  aria-label="Shortcut kind"
                  options={KIND_OPTIONS}
                />
              </div>
            </div>

            <Show
              when={kind() !== 'stack'}
              fallback={
                <div class="flex flex-col gap-1">
                  <label class="text-meta">Workspace Stack</label>
                  <SelectField
                    value={stackId()}
                    onChange={setStackId}
                    aria-label="Target workspace stack"
                    options={store.state.stacks().map((s) => ({ value: s.id, label: s.name }))}
                  />
                </div>
              }
            >
              <div class="flex flex-col gap-1">
                <label class="text-meta" for="qr-item-target">
                  {targetFieldLabel(kind())}
                </label>
                <div class="flex items-center gap-1.5">
                  <Input
                    id="qr-item-target"
                    value={targetVal()}
                    onInput={(e) => setTargetVal(e.currentTarget.value)}
                    placeholder={targetFieldPlaceholder(kind())}
                    class="flex-1 text-code"
                  />
                  <Show when={kind() !== 'url'}>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => void handleBrowse(kind() === 'dir' ? 'dir' : 'file')}
                    >
                      Browse…
                    </Button>
                  </Show>
                  <Show when={kind() === 'binary' || kind() === 'command'}>
                    <Button variant="secondary" size="sm" onClick={() => void handleTestDiscover()}>
                      Test
                    </Button>
                  </Show>
                </div>
                <Show when={discoverMsg() !== ''}>
                  <p class="text-meta">{discoverMsg()}</p>
                </Show>
              </div>
            </Show>

            <Show when={kind() === 'binary' || kind() === 'command'}>
              <div class="grid grid-cols-2 gap-2.5">
                <div class="flex flex-col gap-1">
                  <label class="text-meta" for="qr-item-args">
                    Arguments
                  </label>
                  <Input
                    id="qr-item-args"
                    value={args()}
                    onInput={(e) => setArgs(e.currentTarget.value)}
                    placeholder="Optional CLI flags / ${VAR}"
                    class="text-code"
                  />
                </div>
                <div class="flex flex-col gap-1">
                  <label class="text-meta" for="qr-item-cwd">
                    Working Directory
                  </label>
                  <Input
                    id="qr-item-cwd"
                    value={workingDir()}
                    onInput={(e) => setWorkingDir(e.currentTarget.value)}
                    placeholder="Default: binary dir or repo"
                    class="text-code"
                  />
                </div>
              </div>
            </Show>

            <div class="grid grid-cols-2 gap-2.5">
              <div class="flex flex-col gap-1">
                <label class="text-meta">Group</label>
                <SelectField
                  value={groupId()}
                  onChange={setGroupId}
                  aria-label="Shortcut group"
                  options={[
                    { value: '', label: 'Ungrouped' },
                    ...store.state.groups().map((g) => ({ value: g.id, label: g.name })),
                  ]}
                />
              </div>
              <div class="flex flex-col gap-1">
                <label class="text-meta">Scope</label>
                <SelectField
                  value={projectKey()}
                  onChange={setProjectKey}
                  aria-label="Shortcut scope"
                  options={[
                    { value: '', label: 'Global (everywhere)' },
                    ...(local.activeProjectKey !== ''
                      ? [
                          {
                            value: local.activeProjectKey,
                            label: `Project: ${local.activeProjectLabel}`,
                          },
                        ]
                      : []),
                  ]}
                />
              </div>
            </div>

            <div class="grid grid-cols-2 gap-2.5">
              <div class="flex flex-col gap-1">
                <label class="text-meta">Click Action</label>
                <SelectField
                  value={openWith()}
                  onChange={(v) => setOpenWith(toQuickReachOpenWith(v))}
                  aria-label="Click open action"
                  options={OPEN_WITH_OPTIONS}
                />
              </div>
              <div class="flex items-end pb-1">
                <Checkbox
                  size="sm"
                  checked={pinnedToRail()}
                  onChange={(checked) => setPinnedToRail(checked)}
                  label="Pin to collapsed sidebar rail"
                />
              </div>
            </div>
          </Show>

          <Show when={local.target?.mode === 'group'}>
            <QuickReachGroupFields
              name={label()}
              projectKey={projectKey()}
              activeProjectKey={local.activeProjectKey}
              activeProjectLabel={local.activeProjectLabel}
              onChangeName={setLabel}
              onChangeProjectKey={setProjectKey}
            />
          </Show>

          <Show when={local.target?.mode === 'item' || local.target?.mode === 'group'}>
            <QuickReachAppearanceFields
              color={color()}
              icon={icon()}
              allowAutoIcon={local.target?.mode === 'item'}
              previewKind={local.target?.mode === 'item' ? kind() : undefined}
              previewTarget={local.target?.mode === 'item' ? targetVal() : undefined}
              previewWorkingDir={local.target?.mode === 'item' ? workingDir() : undefined}
              onChangeColor={setColor}
              onChangeIcon={setIcon}
            />
          </Show>
        </DialogBody>

        <Show when={local.target?.mode !== 'bundle'}>
          <DialogFooter>
            <Button variant="ghost" size="sm" onClick={local.onClose}>
              Cancel
            </Button>
            <Button variant="primary" size="sm" onClick={() => void handleSave()}>
              Save
            </Button>
          </DialogFooter>
        </Show>
      </DialogContent>
    </Dialog>
  );
}
