import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { api } from '../../lib/api';
import type { OpenCodeProject } from '../../types/workspace';

export interface OpenCodeProjectsHandle {
  readonly projects: () => readonly OpenCodeProject[];
  readonly loading: () => boolean;
  readonly error: () => string;
  readonly load: () => void;
}

/**
 * Loads the projects OpenCode knows about. The machine is created once and only runs when the
 * picker's OpenCode surface asks for data, so the disk scan never happens on a plain open.
 */
export function useOpenCodeProjects(): OpenCodeProjectsHandle {
  const machine = createAsyncDecisionPreset<{ readonly nonce: number }, readonly OpenCodeProject[]>(
    {
      id: 'project-picker:opencode',
      initialData: [],
      run: async () => {
        const res = await api.discoverOpenCodeProjects();
        if (res.isErr()) {
          throw res.error;
        }
        return res.value;
      },
    },
  );

  return {
    projects: () => machine.context().data ?? [],
    loading: () => {
      const status = machine.status();
      return status === 'idle' || status === 'loading' || status === 'revalidating';
    },
    error: () => machine.context().error ?? '',
    load: () => {
      machine.send({ type: 'LOAD', input: { nonce: 1 } });
    },
  };
}
