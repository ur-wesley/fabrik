import { messageOf } from '../../lib/error-message';
import { createEffect, createSignal, For, on, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { ShareProject } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  Capability,
  type Permissions,
  type PublicDevice,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Checkbox } from '../../components/ui/checkbox';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import { ShareService } from '../../lib/api/services.gen';
import { CAPABILITIES, PRESETS, presetOf, type PresetOrCustom } from './permission-presets';

/** Returns a copy with the capability list in editor order, View always on, and the preset recomputed. */
function finish(value: Omit<Permissions, 'preset'>): Permissions {
  const held = new Set<Capability>([Capability.CapView, ...(value.caps ?? [])]);
  const caps = CAPABILITIES.map((cap) => cap.id).filter((id) => held.has(id));
  return {
    ...value,
    caps,
    preset: presetOf(caps, value.all_projects),
  };
}

/** True for Windows-style paths, which compare case-insensitively and with either separator. */
function isWindowsPath(p: string): boolean {
  return /^[A-Za-z]:[\\/]/.test(p) || p.includes('\\');
}

/** Comparison form of a project path: forward slashes, no trailing slash, lower case on Windows paths. */
function pathKey(p: string): string {
  const slashed = p.replace(/\\/g, '/').replace(/\/+$/, '');
  return isWindowsPath(p) ? slashed.toLowerCase() : slashed;
}

/** True when the stored project list holds repoPath, compared as the server compares paths. */
export function holdsProject(projects: readonly string[], repoPath: string): boolean {
  const key = pathKey(repoPath);
  return projects.some((item) => pathKey(item) === key);
}

/** True when specific projects are chosen but none is picked: such permissions cannot be saved. */
export function needsProjectPick(value: Permissions): boolean {
  return !value.all_projects && (value.projects ?? []).length === 0;
}

function copyPermissions(value: Permissions): Permissions {
  return finish({
    all_projects: value.all_projects,
    projects: [...(value.projects ?? [])],
    caps: [...(value.caps ?? [])],
  });
}

export interface PermissionsEditorProps {
  readonly value: Permissions;
  readonly projects: readonly ShareProject[];
  readonly onChange: (next: Permissions) => void;
}

const SCOPE_OPTIONS: readonly SegmentedControlOption[] = [
  { value: 'all', label: 'All projects in shared folders' },
  { value: 'only', label: 'Only these projects' },
];

/**
 * Preset, capability and project editor. Controlled: it never stores state of its own, so the
 * device dialog and the pairing approval modal can both drive it.
 */
export function PermissionsEditor(props: PermissionsEditorProps): JSX.Element {
  const caps = (): readonly Capability[] => props.value.caps ?? [];
  const selectedProjects = (): readonly string[] => props.value.projects ?? [];
  const held = (id: Capability): boolean => id === Capability.CapView || caps().includes(id);
  const currentPreset = (): PresetOrCustom => presetOf(caps(), props.value.all_projects);

  const presetOptions = (): SegmentedControlOption[] => {
    const options: SegmentedControlOption[] = PRESETS.map((preset) => ({
      value: preset.id,
      label: preset.label,
    }));
    if (currentPreset() === 'custom') {
      options.push({ value: 'custom', label: 'Custom', disabled: true });
    }
    return options;
  };

  const choosePreset = (id: string): void => {
    const preset = PRESETS.find((item) => item.id === id);
    if (preset === undefined) {
      return;
    }
    props.onChange(
      finish({
        all_projects: true,
        projects: [...selectedProjects()],
        caps: [...preset.caps],
      }),
    );
  };

  const toggleCap = (id: Capability, enabled: boolean): void => {
    if (id === Capability.CapView) {
      return;
    }
    const next = enabled ? [...caps(), id] : caps().filter((cap) => cap !== id);
    props.onChange(
      finish({
        all_projects: props.value.all_projects,
        projects: [...selectedProjects()],
        caps: next,
      }),
    );
  };

  const chooseScope = (scope: string): void => {
    props.onChange(
      finish({
        all_projects: scope === 'all',
        projects: [...selectedProjects()],
        caps: [...caps()],
      }),
    );
  };

  // Projects are stored as the absolute repo paths the server validates, never as project ids.
  const toggleProject = (repoPath: string, enabled: boolean): void => {
    const key = pathKey(repoPath);
    const rest = selectedProjects().filter((item) => pathKey(item) !== key);
    const next = enabled ? [...rest, repoPath] : rest;
    props.onChange(finish({ all_projects: false, projects: next, caps: [...caps()] }));
  };

  return (
    <div class="flex flex-col gap-6">
      <section class="flex flex-col gap-2">
        <h3 class="text-body-strong text-fg">Access</h3>
        <SegmentedControl
          aria-label="Access preset"
          fullWidth
          options={presetOptions()}
          value={currentPreset()}
          onChange={choosePreset}
        />
      </section>

      <section class="flex flex-col gap-3">
        <For each={CAPABILITIES}>
          {(cap) => (
            <Switch
              label={cap.label}
              description={cap.hint}
              checked={held(cap.id)}
              disabled={cap.id === Capability.CapView}
              onChange={(enabled) => toggleCap(cap.id, enabled)}
            />
          )}
        </For>
      </section>

      <section class="flex flex-col gap-2">
        <h3 class="text-body-strong text-fg">Projects</h3>
        <SegmentedControl
          aria-label="Project access"
          fullWidth
          options={SCOPE_OPTIONS}
          value={props.value.all_projects ? 'all' : 'only'}
          onChange={chooseScope}
        />
        <Show
          when={props.projects.length > 0}
          fallback={<p class="text-meta text-muted">No projects inside the shared folders yet.</p>}
        >
          <div class="flex flex-col gap-2 pt-1">
            <For each={props.projects}>
              {(project) => (
                <Checkbox
                  value={project.repo_path}
                  checked={
                    props.value.all_projects || holdsProject(selectedProjects(), project.repo_path)
                  }
                  disabled={props.value.all_projects}
                  onChange={(enabled) => toggleProject(project.repo_path, enabled)}
                  label={
                    <span class="flex min-w-0 flex-col">
                      <span class="text-body text-fg">{project.title}</span>
                      <span class="truncate text-meta text-muted">{project.repo_path}</span>
                    </span>
                  }
                />
              )}
            </For>
          </div>
        </Show>
        <Show when={needsProjectPick(props.value)}>
          <p role="note" class="text-meta text-danger">
            Pick at least one project, or choose all projects to save.
          </p>
        </Show>
      </section>
    </div>
  );
}

export interface DevicePermissionsDialogProps {
  /** The device being edited. Null closes the dialog. */
  readonly device: PublicDevice | null;
  readonly onClose: () => void;
  /** Receives the device as the server stored it. */
  readonly onSaved: (device: PublicDevice) => void;
}

/** Edits one paired device's permissions: loads the shareable projects, then saves on Save. */
export function DevicePermissionsDialog(props: DevicePermissionsDialogProps): JSX.Element {
  const [draft, setDraft] = createSignal<Permissions | null>(null);
  const [projects, setProjects] = createSignal<readonly ShareProject[]>([]);
  const [saving, setSaving] = createSignal(false);

  // Keyed on the device id: the row is replaced after a save, and that must not reset the draft.
  createEffect(
    on(
      () => props.device?.id ?? null,
      (id) => {
        const device = props.device;
        if (id === null || device === null) {
          setDraft(null);
          return;
        }
        setDraft(copyPermissions(device.permissions));
        setProjects([]);
        ShareService.ListShareProjects()
          .then((list) => {
            setProjects(list ?? []);
          })
          .catch((error: unknown) => {
            toast.error(`Could not load projects: ${messageOf(error)}`);
          });
      },
    ),
  );

  // Save stays off while "Only these projects" has no project picked.
  const blocked = (): boolean => {
    const current = draft();
    return current !== null && needsProjectPick(current);
  };

  const save = (): void => {
    const device = props.device;
    const next = draft();
    if (device === null || next === null || saving() || needsProjectPick(next)) {
      return;
    }
    setSaving(true);
    ShareService.SetDevicePermissions(device.id, next)
      .then((updated) => {
        props.onSaved(updated);
        props.onClose();
      })
      .catch((error: unknown) => {
        toast.error(`Could not save permissions for ${device.name}: ${messageOf(error)}`);
      })
      .finally(() => {
        setSaving(false);
      });
  };

  return (
    <Dialog
      open={props.device !== null}
      onOpenChange={(open) => {
        if (!open && !saving()) {
          props.onClose();
        }
      }}
    >
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Permissions for {props.device?.name ?? 'device'}</DialogTitle>
          <DialogDescription>
            Choose what this device can do on this machine. Shared folders limit every device.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <Show when={draft()}>
            {(current) => (
              <PermissionsEditor
                value={current()}
                projects={projects()}
                onChange={(next) => setDraft(next)}
              />
            )}
          </Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" size="sm" disabled={saving()} onClick={() => props.onClose()}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            disabled={saving() || draft() === null || blocked()}
            onClick={save}
          >
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
