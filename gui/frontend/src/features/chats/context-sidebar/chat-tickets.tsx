import { untrack, createEffect, createSignal, For, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { EntityChip } from '../../../components/entity-links';
import { Button } from '../../../components/ui/button';
import { Input } from '../../../components/ui/input';
import { api } from '../../../lib/api';
import { createAsyncDecisionPreset } from '../../../lib/decision-machine';
import type { CanvasACPSession, CanvasChatMessage } from '../../../types/canvas';
import type { IssueDetail } from '../../../types/issue';
import { ChatContextSection } from './chat-context-section';
import { linkedIssueIds, withLinkedIssues } from './chat-tools-config';

interface TicketProps {
  readonly sessionId: string | null;
  readonly repo: string | null;
  readonly messages: readonly CanvasChatMessage[];
  readonly config: string;
  readonly readOnly: boolean;
  readonly onUpdated?: (session: CanvasACPSession) => void;
}
type Change = {
  kind: 'link' | 'unlink' | 'note' | 'create';
  id: string;
  text: string;
  reply?: CanvasChatMessage;
};
export function ChatTickets(props: TicketProps): JSX.Element {
  return (
    <Show
      when={props.sessionId && props.repo && JSON.stringify([props.sessionId, props.repo])}
      keyed
    >
      {(_key) => <TicketSection {...props} />}
    </Show>
  );
}

function TicketSection(props: TicketProps): JSX.Element {
  const sid = untrack(() => props.sessionId ?? '');
  const repo = untrack(() => props.repo ?? '');
  const ids = () => linkedIssueIds(props.config);
  const reply = () =>
    props.messages.findLast((m) => m.role === 'assistant' && m.body.trim() !== '');
  const [open, setOpen] = createSignal(ids().length > 0);
  const [ticket, setTicket] = createSignal('');
  const [title, setTitle] = createSignal('');
  const [note, setNote] = createSignal('');
  const lookup = createAsyncDecisionPreset<readonly string[], readonly (IssueDetail | null)[]>({
    id: 'chat-ticket-list',
    run: async (list) =>
      Promise.all(
        list.map(async (id) => {
          const res = await api.showIssue(repo, id);
          return res.isOk() ? res.value : null;
        }),
      ),
  });
  createEffect(() => {
    const list = ids();
    if (open()) lookup.send({ type: 'LOAD', input: list, force: true });
  });
  const change = createAsyncDecisionPreset<Change, string>({
    id: 'chat-ticket-change',
    run: async (input, signal) => {
      let id = input.id;
      if (input.kind === 'note') {
        const result = await api.postIssueComment(repo, id, input.text, { isNote: true });
        if (!result.isOk()) throw result.error;
        if (!signal.aborted) setNote('');
        return 'Progress note added to ' + id;
      }
      if (input.kind === 'create' && input.reply) {
        const created = await api.createIssue(repo, {
          title: input.text,
          body: input.reply.body,
          acceptance: '',
          kind: 'task',
          priority: 2,
          request_key: ['reply', sid, input.reply.id, input.text].join('/'),
        });
        if (!created.isOk()) throw created.error;
        id = created.value.id;
        if (!signal.aborted) setTicket(id);
      } else if (input.kind === 'link') {
        const result = await api.showIssue(repo, id);
        if (!result.isOk()) throw result.error;
        id = result.value.id;
      }
      if (signal.aborted) throw new Error('Thread changed');
      const current = await api.canvasGetACPSession(sid);
      if (!current.isOk()) throw current.error;
      if (signal.aborted) throw new Error('Thread changed');
      const config = current.value.tools_config_json;
      const linked = linkedIssueIds(config);
      const next = input.kind === 'unlink' ? linked.filter((key) => key !== id) : [...linked, id];
      const saved = await api.canvasChatSetSessionTools(sid, repo, withLinkedIssues(config, next));
      if (!saved.isOk())
        throw new Error('Could not update link for ' + id + '. ' + saved.error.message);
      if (!signal.aborted) {
        props.onUpdated?.(saved.value);
        setTicket('');
        if (input.kind === 'create') setTitle('');
      }
      return (input.kind === 'unlink' ? 'Unlinked ' : 'Linked ') + id;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data) toast.success(snap.context.data);
      if (entry.eventType === '$ERR') toast.error(snap.context.error ?? 'Ticket update failed');
    },
  });
  const busy = () => change.status() === 'loading' || change.status() === 'revalidating';
  const submit = (input: Change): void => {
    if (busy() || (props.readOnly && (input.kind === 'create' || input.kind === 'note'))) return;
    change.send({ type: 'LOAD', input, force: true });
  };
  return (
    <ChatContextSection
      title="Fabrik issues"
      ariaLabel="Fabrik issues"
      open={open()}
      onOpenChange={setOpen}
      summary={ids().join(', ') || 'Link or create'}
    >
      <div class="flex flex-col gap-2">
        <For each={ids()}>
          {(id) => {
            const detail = () => lookup.context().data?.find((item) => item?.id === id);
            return (
              <div class="flex flex-col gap-1">
                <div class="flex items-center justify-between gap-1">
                  <EntityChip entity={{ kind: 'issue', id }} label={id} />
                  <span class="text-meta text-muted">
                    {detail()?.status ??
                      (lookup.status() === 'loading' ? 'Loading' : 'Unavailable')}
                  </span>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={busy()}
                    onClick={() => submit({ kind: 'unlink', id, text: '' })}
                  >
                    Unlink
                  </Button>
                </div>
                <span class="text-body text-fg">{detail()?.title}</span>
                <Show when={detail()?.acceptance || detail()?.acceptance_criteria}>
                  {(value) => (
                    <p class="whitespace-pre-wrap text-meta text-muted">
                      Acceptance criteria · {value()}
                    </p>
                  )}
                </Show>
                <Show when={!props.readOnly}>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={busy() || !note().trim()}
                    onClick={() => submit({ kind: 'note', id, text: note().trim() })}
                  >
                    Add progress note to {id}
                  </Button>
                </Show>
              </div>
            );
          }}
        </For>
        <Show when={ids().length > 0 && !props.readOnly}>
          <Input
            aria-label="Progress note"
            placeholder="Progress note"
            value={note()}
            onInput={(e) => setNote(e.currentTarget.value)}
          />
        </Show>
        <div class="flex items-center gap-1">
          <Input
            aria-label="Issue ID"
            placeholder="f-…"
            value={ticket()}
            onInput={(e) => setTicket(e.currentTarget.value)}
          />
          <Button
            size="sm"
            variant="ghost"
            disabled={busy() || !ticket().trim()}
            onClick={() => submit({ kind: 'link', id: ticket().trim(), text: '' })}
          >
            Link existing issue
          </Button>
        </div>
        <Show when={!props.readOnly && reply()}>
          <Input
            aria-label="New issue title"
            placeholder="New issue title"
            value={title()}
            onInput={(e) => setTitle(e.currentTarget.value)}
          />
          <p class="line-clamp-2 text-meta text-muted">{reply()?.body}</p>
          <Button
            size="sm"
            disabled={busy() || !title().trim()}
            onClick={() => submit({ kind: 'create', id: '', text: title().trim(), reply: reply() })}
          >
            Create issue from reply
          </Button>
        </Show>
      </div>
    </ChatContextSection>
  );
}
