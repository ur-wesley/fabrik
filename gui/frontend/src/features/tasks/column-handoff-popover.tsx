import { createSignal, Show, type JSX } from 'solid-js';
import type { ColumnHandoffRule } from '../../lib/api';
import { HANDLER_TYPES, handoffLabel } from '../../lib/api';
import { cn } from '../../lib/utils';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { SelectField } from '../../components/ui/select';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import type { TaskLane } from './task-model';

const LANE_STATUS: Record<TaskLane, string> = {
  backlog: 'backlog',
  ready: 'open',
  progress: 'active',
  review: 'in_review',
  testing: 'needs_testing',
  blocked: 'blocked',
  done: 'done',
};

/** Kanban lane key to the workflow handoff status it configures. */
export function laneHandoffStatus(lane: TaskLane): string {
  return LANE_STATUS[lane];
}

const HANDLER_LABELS: Record<string, string> = {
  none: 'None',
  agent: 'Agent',
  squad: 'Squad',
  project_lead: 'Project Lead',
  human: 'Human',
};

const HANDLER_OPTIONS = HANDLER_TYPES.map((value) => ({
  value,
  label: HANDLER_LABELS[value] ?? value,
}));

const STATUS_OPTIONS = [
  { value: '', label: 'Keep status' },
  { value: 'open', label: 'Open' },
  { value: 'active', label: 'Active' },
  { value: 'in_review', label: 'In Review' },
  { value: 'needs_testing', label: 'Needs Testing' },
  { value: 'blocked', label: 'Blocked' },
  { value: 'done', label: 'Done' },
];

export interface ColumnHandoffTriggerProps {
  readonly lane: TaskLane;
  readonly rule: ColumnHandoffRule | null;
  readonly saving?: boolean;
  readonly onSave: (rule: ColumnHandoffRule | null) => void;
  readonly onTriggerHandoff?: (status: string) => void;
}

/**
 * Compact column-header handoff badge with a Kobalte popover editor.
 * Shows the configured handler or a subtle "Hand to…" affordance on hover.
 */
export function ColumnHandoffTrigger(props: ColumnHandoffTriggerProps): JSX.Element {
  const status = (): string => laneHandoffStatus(props.lane);
  const [open, setOpen] = createSignal(false);
  const [handlerType, setHandlerType] = createSignal('none');
  const [handlerID, setHandlerID] = createSignal('');
  const [prompt, setPrompt] = createSignal('');
  const [onDone, setOnDone] = createSignal('');
  const [onReject, setOnReject] = createSignal('');

  const seed = (): void => {
    const rule = props.rule;
    setHandlerType(rule?.handler_type ?? 'none');
    setHandlerID(rule?.handler_id ?? '');
    setPrompt(rule?.prompt ?? '');
    setOnDone(rule?.on_done_status ?? '');
    setOnReject(rule?.on_reject_status ?? '');
  };

  const configured = (): boolean =>
    props.rule !== null && (props.rule.handler_type ?? 'none') !== 'none';

  const save = (): void => {
    const type = handlerType().trim();
    if (type === '' || type === 'none') {
      props.onSave(null);
      setOpen(false);
      return;
    }
    props.onSave({
      status: status(),
      handler_type: type,
      handler_id: handlerID().trim() !== '' ? handlerID().trim() : undefined,
      prompt: prompt().trim() !== '' ? prompt().trim() : undefined,
      on_done_status: onDone().trim() !== '' ? onDone().trim() : undefined,
      on_reject_status: onReject().trim() !== '' ? onReject().trim() : undefined,
    });
    setOpen(false);
  };

  return (
    <PopoverRoot
      open={open()}
      onOpenChange={(next) => {
        if (next) seed();
        setOpen(next);
      }}
    >
      <PopoverTrigger
        aria-label={`Column handoff for ${status()}: ${handoffLabel(props.rule)}`}
        title={`Column handoff: ${handoffLabel(props.rule)}`}
        class={cn(
          'inline-flex h-5 max-w-28 cursor-pointer items-center gap-1 truncate rounded-pill border px-1.5 text-dense transition-fast',
          configured()
            ? 'border-accent/30 bg-accent/10 text-accent-text'
            : 'border-transparent text-muted opacity-0 hover:border-line hover:text-fg hover:opacity-100 focus-visible:opacity-100 group-hover:opacity-60',
        )}
      >
        <span class="i-mdi-handshake-outline size-3 shrink-0" aria-hidden="true" />
        <span class="truncate">{handoffLabel(props.rule)}</span>
      </PopoverTrigger>
      <PopoverContent size="md" aria-label={`Edit ${status()} column handoff`}>
        <PopoverHeader
          title={`Hand off · ${status()}`}
          description="Runs when a card enters this column"
        />
        <PopoverBody>
          <div class="flex flex-col gap-2">
            <FormField label="Handler">
              <SelectField
                aria-label="Handoff handler type"
                value={handlerType()}
                onChange={setHandlerType}
                options={HANDLER_OPTIONS}
                class="h-8 w-full text-body"
              />
            </FormField>
            <Show when={handlerType() === 'agent' || handlerType() === 'squad'}>
              <FormField label={handlerType() === 'agent' ? 'Agent ID' : 'Squad ID'}>
                <Input
                  aria-label="Handoff handler id"
                  value={handlerID()}
                  placeholder={handlerType() === 'agent' ? 'builder' : 'delivery-squad'}
                  onInput={(event) => setHandlerID(event.currentTarget.value)}
                  class="h-8 w-full text-code"
                />
              </FormField>
            </Show>
            <FormField label="Prompt" helper="Step instructions for the handoff run">
              <Textarea
                aria-label="Handoff prompt"
                value={prompt()}
                placeholder="What should the handler do with this card?"
                onInput={(event) => setPrompt(event.currentTarget.value)}
                class="min-h-16 text-body"
              />
            </FormField>
            <div class="grid grid-cols-2 gap-2">
              <FormField label="On done">
                <SelectField
                  aria-label="On done status"
                  value={onDone()}
                  onChange={setOnDone}
                  options={STATUS_OPTIONS}
                  class="h-8 w-full text-body"
                />
              </FormField>
              <FormField label="On reject">
                <SelectField
                  aria-label="On reject status"
                  value={onReject()}
                  onChange={setOnReject}
                  options={STATUS_OPTIONS}
                  class="h-8 w-full text-body"
                />
              </FormField>
            </div>
          </div>
        </PopoverBody>
        <PopoverFooter>
          <Show when={props.onTriggerHandoff !== undefined && configured()}>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={props.saving}
              onClick={() => {
                props.onTriggerHandoff?.(status());
                setOpen(false);
              }}
            >
              Run now
            </Button>
          </Show>
          <span class="flex-1" aria-hidden="true" />
          <Show when={configured()}>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={props.saving}
              onClick={() => {
                props.onSave(null);
                setOpen(false);
              }}
            >
              Clear
            </Button>
          </Show>
          <Button type="button" variant="primary" size="sm" disabled={props.saving} onClick={save}>
            {props.saving === true ? 'Saving…' : 'Save'}
          </Button>
        </PopoverFooter>
      </PopoverContent>
    </PopoverRoot>
  );
}
