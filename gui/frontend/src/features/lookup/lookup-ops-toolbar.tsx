import { type JSX } from 'solid-js';
import { IconButton } from '../../components/ui/icon-button';
import { LookupOpsPopovers } from './lookup-ops-popovers';
import { PaneHeader } from '../../components/ui/pane-header';

export interface GraphOpsToolbarProps {
  readonly busy: boolean;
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
  readonly onContext: () => void;
  readonly onImpact: (depth: number) => void;
  readonly onTrace: () => void;
  readonly onDetect: () => void;
  readonly onGods: () => void;
  readonly onRoutes: () => void;
  readonly onRename: () => void;
  readonly onCypher: () => void;
  readonly onClear: () => void;
}

/**
 * Graph ops toolbar: Context360 trigger, query popovers, and Clear button.
 */
export function GraphOpsToolbar(props: GraphOpsToolbarProps): JSX.Element {
  const anchorOff = (): boolean => !props.hasAnchor || props.busy;

  return (
    <PaneHeader class="gap-0.5 overflow-x-auto" role="toolbar" aria-label="Graph operations">
      <IconButton
        icon="i-mdi-crosshairs"
        label="Context 360 for selected node"
        disabled={anchorOff()}
        onClick={() => props.onContext()}
      />

      <LookupOpsPopovers
        busy={props.busy}
        anchorOff={anchorOff()}
        hasAnchor={props.hasAnchor}
        depth={props.depth}
        onDepth={props.onDepth}
        traceTo={props.traceTo}
        onTraceTo={props.onTraceTo}
        traceVia={props.traceVia}
        onTraceVia={props.onTraceVia}
        detectRef={props.detectRef}
        onDetectRef={props.onDetectRef}
        godsTop={props.godsTop}
        onGodsTop={props.onGodsTop}
        routeFramework={props.routeFramework}
        onRouteFramework={props.onRouteFramework}
        renameIncludeGods={props.renameIncludeGods}
        onRenameIncludeGods={props.onRenameIncludeGods}
        cypherQuery={props.cypherQuery}
        onCypherQuery={props.onCypherQuery}
        cypherLimit={props.cypherLimit}
        onCypherLimit={props.onCypherLimit}
        onImpact={props.onImpact}
        onTrace={props.onTrace}
        onDetect={props.onDetect}
        onGods={props.onGods}
        onRoutes={props.onRoutes}
        onRename={props.onRename}
        onCypher={props.onCypher}
      />

      <IconButton
        icon="i-mdi-close"
        label="Clear inspection"
        class="ml-auto"
        disabled={props.busy}
        onClick={() => props.onClear()}
      />
    </PaneHeader>
  );
}
