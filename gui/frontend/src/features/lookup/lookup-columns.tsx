import type { CompactNode, EdgeTuple } from '../../types/graph';

export const edgeSrc = (e: EdgeTuple): string => e[0] ?? '';

export const edgeDst = (e: EdgeTuple): string => e[1] ?? '';

export const edgeKind = (e: EdgeTuple): string => e[2] ?? '';

export const edgeLabel = (e: EdgeTuple): string => edgeKind(e);

export const compactTitle = (n: CompactNode): string => n.id;

export function compactSubtitle(n: CompactNode): string {
  if (n.path === '') {
    return n.id;
  }
  return `${n.path}:${n.line}`;
}

export function compactSig(n: CompactNode): string {
  return n.sig ?? '';
}

export interface SmartColumn {
  readonly label: string;
  readonly nodes: readonly CompactNode[];
}

export interface NodeColumn {
  readonly label: string;
  readonly nodes: readonly CompactNode[];
}
