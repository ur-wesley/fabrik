import { createMemo, Show, splitProps, type JSX } from 'solid-js';
import type { LatticeNode, LatticeSplitNode, LatticeTabsNode } from './lattice-types';
import { LatticeSplitView } from './lattice-split-view';
import { LatticeTabsView } from './lattice-tabs-view';

export interface LatticeNodeViewProps {
  readonly node: LatticeNode;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

export function LatticeNodeView(props: LatticeNodeViewProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'floatId', 'parentSplitId']);

  const splitNode = createMemo<LatticeSplitNode>(() =>
    local.node.kind === 'split'
      ? local.node
      : { id: local.node.id, kind: 'split', direction: 'row', sizes: [], children: [] },
  );

  const tabsNode = createMemo<LatticeTabsNode>(() =>
    local.node.kind === 'tabs'
      ? local.node
      : { id: local.node.id, kind: 'tabs', tabs: [], activeTab: null },
  );

  return (
    <Show
      when={local.node.kind === 'split'}
      fallback={
        <LatticeTabsView
          node={tabsNode()}
          floatId={local.floatId}
          parentSplitId={local.parentSplitId}
        />
      }
    >
      <LatticeSplitView
        node={splitNode()}
        floatId={local.floatId}
        parentSplitId={local.parentSplitId}
      />
    </Show>
  );
}
