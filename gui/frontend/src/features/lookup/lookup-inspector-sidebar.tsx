import { type JSX } from 'solid-js';
import { localOnly } from '../../lib/local-only';
import { SectionLabel } from '../../components/ui/section-label';
import {
  ContextPanel,
  CypherPanel,
  DetectPanel,
  GodsPanel,
  ImpactPanel,
  NodeInspector,
  RenamePanel,
  TracePanel,
} from './lookup-panels';
import type { LookupController } from './use-lookup-controller';

/**
 * Right-hand inspector sidebar aggregating node context, gods, impact, trace, detect, rename, and cypher.
 */
export function LookupInspectorSidebar(props: { readonly ctrl: LookupController }): JSX.Element {
  const c = () => props.ctrl;

  return (
    <aside
      aria-label="Node inspector"
      class="min-h-0 divide-y divide-line-subtle border-t border-line-subtle bg-sunken px-3 lg:overflow-y-auto lg:border-l lg:border-t-0"
    >
      <SectionLabel as="h3" class="py-2">
        Node Inspector
      </SectionLabel>
      <NodeInspector
        node={c().selectedNode()}
        outgoing={c().outgoingEdges()}
        incoming={c().incomingEdges()}
        onSelect={c().selectNode}
        onOpenFile={(ref) => void c().actions.openEntity({ kind: 'file', id: ref })}
        onRevealInExplorer={localOnly((ref: string) => void c().actions.revealFileInExplorer(ref))}
        onOpenInEditor={localOnly((ref: string) => void c().actions.openFileInExternalEditor(ref))}
      />
      <GodsPanel gods={c().gods()} onSelect={c().selectNode} />
      <ContextPanel
        c360={c().c360()}
        onSelect={c().selectNode}
        onOpenFile={(ref) => void c().actions.openEntity({ kind: 'file', id: ref })}
        onRevealInExplorer={localOnly((ref: string) => void c().actions.revealFileInExplorer(ref))}
        onOpenInEditor={localOnly((ref: string) => void c().actions.openFileInExternalEditor(ref))}
      />
      <ImpactPanel impact={c().impact()} onSelect={c().selectNode} />
      <TracePanel trace={c().trace()} onSelect={c().selectNode} />
      <DetectPanel detect={c().detect()} onSelect={c().selectNode} />
      <RenamePanel rename={c().rename()} onSelect={c().selectNode} />
      <CypherPanel cypher={c().cypher()} error={c().cypherError()} onSelect={c().selectNode} />
    </aside>
  );
}
