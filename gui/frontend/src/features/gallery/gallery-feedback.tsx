import { For, type JSX } from 'solid-js';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { Skeleton, SkeletonList } from '../../components/ui/skeleton';
import {
  AGENT_WORK_VARIANTS,
  AgentWorkIndicator,
  type AgentWorkIndicatorSize,
} from '../../components/ui/agent-work-indicator';
import { AGENT_GLYPH_NAMES, AgentGlyph } from '../../components/ui/agent-glyph';
import { Spinner, type SpinnerSize } from '../../components/ui/spinner';
import { StatusBadge, type StatusBadgeKind } from '../../components/ui/status-badge';
import { StatusDot } from '../../components/ui/status-dot';
import type { Tone } from '../../lib/status-tone';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const BADGE_VARIANTS: readonly BadgeVariant[] = [
  'default',
  'neutral',
  'success',
  'warning',
  'danger',
  'info',
  'purple',
];

const TONES: readonly Tone[] = [
  'success',
  'warning',
  'danger',
  'info',
  'neutral',
  'purple',
  'accent',
];

const STATUS_SAMPLES: readonly {
  readonly kind: StatusBadgeKind;
  readonly values: readonly (string | number)[];
}[] = [
  { kind: 'issue', values: ['backlog', 'ready', 'in_progress', 'in_review', 'blocked', 'done'] },
  { kind: 'run', values: ['running', 'queued', 'failed', 'succeeded', 'cancelled'] },
  { kind: 'priority', values: [0, 1, 2, 3] },
  { kind: 'kind', values: ['task', 'spec', 'decision', 'constraint'] },
  { kind: 'diff', values: ['A', 'M', 'D', 'R', '?'] },
];

const SPINNER_SIZES: readonly SpinnerSize[] = ['xs', 'sm', 'md'];

const WORK_INDICATOR_SIZES: readonly AgentWorkIndicatorSize[] = ['xs', 'sm', 'md', 'lg'];

function BadgeSamples(): JSX.Element {
  return (
    <GalleryRow label="Badge variants">
      <For each={BADGE_VARIANTS}>{(variant) => <Badge variant={variant}>{variant}</Badge>}</For>
      <For each={BADGE_VARIANTS}>
        {(variant) => (
          <Badge variant={variant} dot>
            {variant} dot
          </Badge>
        )}
      </For>
    </GalleryRow>
  );
}

function StatusSamples(): JSX.Element {
  return (
    <>
      <For each={STATUS_SAMPLES}>
        {(group) => (
          <GalleryRow label={`StatusBadge kind="${group.kind}"`}>
            <For each={group.values}>
              {(value) => <StatusBadge kind={group.kind} value={value} />}
            </For>
            <StatusBadge kind={group.kind} value={group.values[0] ?? ''} dot />
          </GalleryRow>
        )}
      </For>
      <GalleryRow label="StatusDot tones">
        <For each={TONES}>
          {(tone) => (
            <GalleryCell caption={tone}>
              <StatusDot tone={tone} label={`${tone} status`} />
            </GalleryCell>
          )}
        </For>
        <GalleryCell caption="pulse">
          <StatusDot tone="success" pulse label="Running" />
        </GalleryCell>
        <GalleryCell caption="decorative">
          <StatusDot tone="neutral" />
        </GalleryCell>
      </GalleryRow>
    </>
  );
}

function LoadingSamples(): JSX.Element {
  return (
    <GalleryRow label="Spinner, AgentWorkIndicator, Skeleton and SkeletonList">
      <For each={SPINNER_SIZES}>
        {(size) => (
          <GalleryCell caption={`Spinner ${size}`}>
            <Spinner size={size} />
          </GalleryCell>
        )}
      </For>
      <For each={WORK_INDICATOR_SIZES}>
        {(size) => (
          <GalleryCell caption={`Agent working ${size}`}>
            <AgentWorkIndicator size={size} />
          </GalleryCell>
        )}
      </For>
      <For each={AGENT_WORK_VARIANTS}>
        {(variant) => (
          <GalleryCell caption={`Agent working ${variant}`}>
            <AgentWorkIndicator size="lg" variant={variant} />
          </GalleryCell>
        )}
      </For>
      <GalleryCell caption="Spinner accent">
        <Spinner size="md" class="text-accent" label="Saving" />
      </GalleryCell>
      <GalleryCell caption="Skeleton line">
        <div class="w-40">
          <Skeleton variant="line" />
        </div>
      </GalleryCell>
      <GalleryCell caption="Skeleton block">
        <div class="w-40">
          <Skeleton variant="block" class="h-16" />
        </div>
      </GalleryCell>
      <GalleryCell caption="SkeletonList row">
        <div class="w-64">
          <SkeletonList count={3} variant="row" label="Loading issues" />
        </div>
      </GalleryCell>
    </GalleryRow>
  );
}

function AgentGlyphSamples(): JSX.Element {
  return (
    <GalleryRow label="AgentGlyph">
      <For each={AGENT_GLYPH_NAMES}>
        {(name) => (
          <GalleryCell caption={name}>
            <AgentGlyph name={name} class="size-6" />
          </GalleryCell>
        )}
      </For>
    </GalleryRow>
  );
}

function EmptySamples(): JSX.Element {
  return (
    <GalleryRow label="EmptyState">
      <div class="w-80 max-w-full rounded-card border border-line-subtle">
        <EmptyState
          icon="i-mdi-inbox-outline"
          title="No issues yet"
          hint="Create one to start tracking work."
          action={
            <Button variant="primary" size="sm">
              New issue
            </Button>
          }
        />
      </div>
      <div class="w-80 max-w-full rounded-card border border-line-subtle">
        <EmptyState
          variant="compact"
          icon="i-mdi-magnify"
          title="No matches"
          hint="Try another query."
        />
      </div>
    </GalleryRow>
  );
}

export function GalleryFeedback(): JSX.Element {
  return (
    <GallerySection id="gallery-feedback" title="Badges, status and feedback">
      <BadgeSamples />
      <StatusSamples />
      <LoadingSamples />
      <AgentGlyphSamples />
      <EmptySamples />
    </GallerySection>
  );
}
