import { Show, type JSX } from 'solid-js';
import { AgentGlyph } from '../../components/ui/agent-glyph';
import { Badge } from '../../components/ui/badge';
import { GlassSurface } from '../../components/ui/glass-surface';
import { cn } from '../../lib/utils';
import {
  CANVAS_ACCESS_MODES,
  CANVAS_CHAT_AGENTS,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasChatAgentId,
} from '../../types/canvas';
import { chatActivityFor, chatActivityLabel } from './chat-activity';
import type { ChatActivityState } from './chat-activity';
import {
  activeTimeForSession,
  chatSessionTitle,
  formatChatTime,
  formatRelativeChatTime,
  isChatArchived,
  providerBadgeVariant,
  shortModelLabel,
  thoughtKindIcon,
  type ChatThreadItem,
} from './chats-types';

export interface ChatThreadHoverCardProps {
  readonly item: ChatThreadItem;
  readonly activity: ChatActivityState;
  readonly pinned: boolean;
  readonly nowMs: number;
  readonly flipLeft: boolean;
  readonly raiseAbove: boolean;
  readonly style?: JSX.CSSProperties;
}

function agentIdFor(raw: unknown): CanvasChatAgentId {
  return normalizeCanvasChatAgent(typeof raw === 'string' ? raw : '');
}

function agentLabelFor(raw: unknown): string {
  const id = agentIdFor(raw);
  for (const entry of CANVAS_CHAT_AGENTS) {
    if (entry.id === id) {
      return entry.label;
    }
  }
  return 'Canvas';
}

function accessLabelFor(raw: unknown): string {
  const id = normalizeCanvasAccessMode(typeof raw === 'string' ? raw : '');
  for (const entry of CANVAS_ACCESS_MODES) {
    if (entry.id === id) {
      return entry.label;
    }
  }
  return 'Full access';
}

function accessToneFor(raw: unknown): 'success' | 'info' | 'warning' | 'neutral' {
  const id = normalizeCanvasAccessMode(typeof raw === 'string' ? raw : '');
  for (const entry of CANVAS_ACCESS_MODES) {
    if (entry.id === id) {
      // Badge has no 'accent' variant; 'info' is the accent-tinted one.
      return entry.tone === 'accent' ? 'info' : entry.tone;
    }
  }
  return 'success';
}

export function ChatThreadHoverCard(props: ChatThreadHoverCardProps): JSX.Element {
  const session = (): ChatThreadItem['session'] => props.item.session;
  const activeTime = (): string => activeTimeForSession(session());
  const messageCount = (): number =>
    typeof session().message_count === 'number' ? session().message_count : 0;
  const provider = (): string => (session().provider ?? '').trim();
  const model = (): string => (session().model ?? '').trim();
  const thoughtTitle = (): string => props.item.thoughtTitle.trim();
  const sessFields = (): ReadonlyMap<string, unknown> => new Map(Object.entries(session()));
  const agentRaw = (): unknown => sessFields().get('agent');
  const accessRaw = (): unknown => sessFields().get('access_mode');
  const activityStatus = (): string => {
    const s = chatActivityFor(props.activity, session().id);
    return chatActivityLabel(s);
  };

  return (
    <GlassSurface
      data-thread-hover-card={session().id}
      aria-hidden="true"
      style={props.style}
      class="pointer-events-none fixed z-50 w-72 p-3 text-pop-fg"
    >
      <p class="break-words text-title leading-snug text-fg">{chatSessionTitle(props.item)}</p>
      <p class="mt-0.5 truncate text-meta">
        {props.item.boardTitle} · {props.item.projectTitle}
      </p>
      <div class="mt-2 flex flex-wrap items-center gap-1">
        <Show when={provider() !== ''}>
          <Badge variant={providerBadgeVariant(provider())}>{provider()}</Badge>
        </Show>
        <Show when={model() !== ''}>
          <Badge variant="neutral">{shortModelLabel(model())}</Badge>
        </Show>
        <Badge variant="neutral">
          <AgentGlyph name={agentIdFor(agentRaw())} class="size-3 text-current" />
          {agentLabelFor(agentRaw())}
        </Badge>
        <Badge variant={accessToneFor(accessRaw())}>{accessLabelFor(accessRaw())}</Badge>
        <Show when={props.pinned}>
          <Badge variant="info">Pinned</Badge>
        </Show>
        <Show when={isChatArchived(session())}>
          <Badge variant="warning">Archived</Badge>
        </Show>
      </div>
      <Show when={props.item.thoughtId !== null || thoughtTitle() !== ''}>
        <p class="mt-2 flex min-w-0 items-center gap-1.5 text-meta">
          <span
            class={cn(thoughtKindIcon(props.item.thoughtKind), 'size-3.5 shrink-0')}
            aria-hidden="true"
          />
          <span class="shrink-0 font-medium">{props.item.thoughtKind}</span>
          <Show when={thoughtTitle() !== ''}>
            <span class="min-w-0 flex-1 truncate">{thoughtTitle()}</span>
          </Show>
        </p>
      </Show>
      <p class="mt-2 flex items-center justify-between gap-2 text-code tabular-nums text-muted">
        <span>
          {messageCount()} {messageCount() === 1 ? 'message' : 'messages'}
        </span>
        <span>{formatRelativeChatTime(activeTime(), props.nowMs)}</span>
      </p>
      <dl class="mt-1.5 space-y-0.5 text-meta">
        <div class="flex items-center justify-between gap-2">
          <dt>Created</dt>
          <dd class="font-mono tabular-nums">
            <time dateTime={session().created_at}>{formatChatTime(session().created_at)}</time>
          </dd>
        </div>
        <div class="flex items-center justify-between gap-2">
          <dt>Last active</dt>
          <dd class="font-mono tabular-nums">
            <time dateTime={activeTime()}>{formatChatTime(activeTime())}</time>
          </dd>
        </div>
        <Show when={activityStatus() !== ''}>
          <div class="flex items-center justify-between gap-2">
            <dt>Status</dt>
            <dd class="font-medium text-fg">{activityStatus()}</dd>
          </div>
        </Show>
      </dl>
    </GlassSurface>
  );
}
