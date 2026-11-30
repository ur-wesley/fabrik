import { Popover } from '@kobalte/core/popover';
import { type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { GlassSheetField } from '../../components/ui/glass-sheet';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
} from '../../components/ui/popover';
import { Checkbox } from '../../components/ui/checkbox';
import { Input } from '../../components/ui/input';

export const LOOKUP_GHOST_ICON_CLASS =
  'inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control bg-transparent text-muted hover:bg-panel hover:text-accent-fg outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50';

export interface LookupOpsPopoversProps {
  readonly busy: boolean;
  readonly anchorOff: boolean;
  readonly hasAnchor: boolean;
  readonly depth: number;
  readonly onDepth: (depth: number) => void;
  readonly traceTo: string;
  readonly onTraceTo: (value: string) => void;
  readonly traceVia: string;
  readonly onTraceVia: (value: string) => void;
  readonly detectRef: string;
  readonly onDetectRef: (value: string) => void;
  readonly godsTop: number;
  readonly onGodsTop: (value: number) => void;
  readonly routeFramework: string;
  readonly onRouteFramework: (value: string) => void;
  readonly renameIncludeGods: boolean;
  readonly onRenameIncludeGods: (value: boolean) => void;
  readonly cypherQuery: string;
  readonly onCypherQuery: (value: string) => void;
  readonly cypherLimit: number;
  readonly onCypherLimit: (value: number) => void;
  readonly onImpact: (depth: number) => void;
  readonly onTrace: () => void;
  readonly onDetect: () => void;
  readonly onGods: () => void;
  readonly onRoutes: () => void;
  readonly onRename: () => void;
  readonly onCypher: () => void;
}

/**
 * Parameterized operation popovers (Impact, Trace, Detect, Gods, Routes, Rename, Cypher).
 */
export function LookupOpsPopovers(props: LookupOpsPopoversProps): JSX.Element {
  return (
    <>
      <Popover>
        <FastTip label="impact of selected node" disabled={props.anchorOff} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="impact of selected node"
            disabled={props.anchorOff}
          >
            <span class="i-mdi-family-tree size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader
            title="Impact"
            description="What depends on the selected symbol, N hops out."
          />
          <PopoverBody>
            <p class="m-0 text-code text-muted">{'graph impact <anchor> --depth'}</p>
            <GlassSheetField label="Depth">
              <div class="flex items-center gap-1">
                <FastTip label="Decrease impact depth" disabled={props.anchorOff}>
                  <Button
                    size="icon"
                    variant="ghost"
                    class="size-7"
                    disabled={props.anchorOff}
                    onClick={() => props.onDepth(props.depth - 1)}
                    aria-label="Decrease impact depth"
                  >
                    <span aria-hidden="true">-</span>
                  </Button>
                </FastTip>
                <span class="flex-1 text-center text-sm tabular-nums text-fg">{props.depth}</span>
                <FastTip label="Increase impact depth" disabled={props.anchorOff}>
                  <Button
                    size="icon"
                    variant="ghost"
                    class="size-7"
                    disabled={props.anchorOff}
                    onClick={() => props.onDepth(props.depth + 1)}
                    aria-label="Increase impact depth"
                  >
                    <span aria-hidden="true">+</span>
                  </Button>
                </FastTip>
              </div>
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.anchorOff}
              onClick={() => props.onImpact(props.depth)}
            >
              <span class="i-mdi-family-tree size-4" aria-hidden="true" />
              <span>Run impact</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="trace path to target" disabled={props.anchorOff} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="trace path to target"
            disabled={props.anchorOff}
          >
            <span class="i-mdi-routes size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader
            title="Trace"
            description="Shortest path from the selection to another symbol."
          />
          <PopoverBody>
            <p class="m-0 text-code text-muted">{'graph trace <anchor> <target> [--via]'}</p>
            <GlassSheetField label="Target symbol">
              <Input
                class="h-8 w-full text-body"
                placeholder="package.Symbol"
                aria-label="Trace target symbol"
                value={props.traceTo}
                onInput={(e) => props.onTraceTo(e.currentTarget.value)}
              />
            </GlassSheetField>
            <GlassSheetField label="Via (optional)">
              <Input
                class="h-8 w-full text-body"
                placeholder="Restrict through symbol"
                aria-label="Trace via symbol"
                value={props.traceVia}
                onInput={(e) => props.onTraceVia(e.currentTarget.value)}
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.anchorOff || props.traceTo.trim() === ''}
              onClick={() => props.onTrace()}
            >
              <span class="i-mdi-routes size-4" aria-hidden="true" />
              <span>Run trace</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="detect changes" disabled={props.busy} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="detect changes"
            disabled={props.busy}
          >
            <span class="i-mdi-source-branch size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader title="Detect changes" description="Symbols touched since a git ref." />
          <PopoverBody>
            <p class="m-0 text-code text-muted">graph detect-changes [--ref]</p>
            <GlassSheetField label="Base ref (default HEAD)">
              <Input
                class="h-8 w-full text-body"
                placeholder="HEAD"
                aria-label="Base ref for change detection"
                value={props.detectRef}
                onInput={(e) => props.onDetectRef(e.currentTarget.value)}
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.busy}
              onClick={() => props.onDetect()}
            >
              <span class="i-mdi-source-branch size-4" aria-hidden="true" />
              <span>Run detect</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="list god nodes" disabled={props.busy} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="list god nodes"
            disabled={props.busy}
          >
            <span class="i-mdi-crown size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader title="God nodes" description="Highest-traffic symbols in the index." />
          <PopoverBody>
            <p class="m-0 text-code text-muted">graph god-nodes --top</p>
            <GlassSheetField label="Top N (1–200)">
              <Input
                class="h-8 w-full text-body"
                type="number"
                min={1}
                max={200}
                aria-label="God nodes top N"
                value={props.godsTop}
                onInput={(e) => props.onGodsTop(Number(e.currentTarget.value) || 20)}
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.busy}
              onClick={() => props.onGods()}
            >
              <span class="i-mdi-crown size-4" aria-hidden="true" />
              <span>Run god-nodes</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="show route map" disabled={props.busy} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="show route map"
            disabled={props.busy}
          >
            <span class="i-mdi-map size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader title="Route map" description="HTTP routes found in the repo." />
          <PopoverBody>
            <p class="m-0 text-code text-muted">graph route-map [--framework]</p>
            <GlassSheetField label="Framework filter (empty = all)">
              <Input
                class="h-8 w-full text-body"
                placeholder="chi, gin, echo…"
                aria-label="Route-map framework filter"
                value={props.routeFramework}
                onInput={(e) => props.onRouteFramework(e.currentTarget.value)}
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.busy}
              onClick={() => props.onRoutes()}
            >
              <span class="i-mdi-map size-4" aria-hidden="true" />
              <span>Run route-map</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="rename dry-run" disabled={props.anchorOff} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="rename dry-run"
            disabled={props.anchorOff}
          >
            <span class="i-mdi-rename-box size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader
            title="Rename dry-run"
            description="Dry-run of a rename from the selected symbol."
          />
          <PopoverBody>
            <p class="m-0 text-code text-muted">{'graph rename <anchor> (dry-run)'}</p>
            <GlassSheetField label="Options">
              <Checkbox
                checked={props.renameIncludeGods}
                disabled={props.busy || !props.hasAnchor}
                onChange={(next) => props.onRenameIncludeGods(next)}
                aria-label="Include god nodes in rename"
                class="text-sm text-fg"
                label="Include god nodes"
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.anchorOff}
              onClick={() => props.onRename()}
            >
              <span class="i-mdi-rename-box size-4" aria-hidden="true" />
              <span>Run rename</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>

      <Popover>
        <FastTip label="run cypher query" disabled={props.busy} triggerClass="shrink-0">
          <Popover.Trigger
            class={LOOKUP_GHOST_ICON_CLASS}
            aria-label="run cypher query"
            disabled={props.busy}
          >
            <span class="i-mdi-database-search size-4" aria-hidden="true" />
          </Popover.Trigger>
        </FastTip>
        <PopoverContent>
          <PopoverHeader
            title="Cypher-lite"
            description="Run a cypher-lite query against the graph."
          />
          <PopoverBody>
            <p class="m-0 text-code text-muted">{'graph cypher <query> --limit'}</p>
            <GlassSheetField label="Query">
              <Input
                class="h-8 w-full text-body"
                placeholder="MATCH (n) RETURN n LIMIT …"
                aria-label="Cypher-lite query"
                value={props.cypherQuery}
                onInput={(e) => props.onCypherQuery(e.currentTarget.value)}
              />
            </GlassSheetField>
            <GlassSheetField label="Limit (1–200)">
              <Input
                class="h-8 w-full text-body"
                type="number"
                min={1}
                max={200}
                aria-label="Cypher limit"
                value={props.cypherLimit}
                onInput={(e) => props.onCypherLimit(Number(e.currentTarget.value) || 50)}
              />
            </GlassSheetField>
          </PopoverBody>
          <PopoverFooter class="flex-col items-stretch">
            <Button
              size="sm"
              variant="primary"
              class="h-8 w-full"
              disabled={props.busy || props.cypherQuery.trim() === ''}
              onClick={() => props.onCypher()}
            >
              <span class="i-mdi-database-search size-4" aria-hidden="true" />
              <span>Run cypher</span>
            </Button>
          </PopoverFooter>
        </PopoverContent>
      </Popover>
    </>
  );
}
