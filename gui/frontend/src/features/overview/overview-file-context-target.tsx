import { splitProps, type JSX } from 'solid-js';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { OverviewFileContextMenu } from './overview-file-context-menu';
import type { OverviewController } from './use-overview-controller';

export interface OverviewFileContextTargetProps {
  readonly path: string;
  readonly isDir?: boolean;
  readonly isActiveMarkdown?: boolean;
  readonly ctrl: OverviewController;
  readonly class?: string;
  readonly children: JSX.Element;
}

export function OverviewFileContextTarget(props: OverviewFileContextTargetProps): JSX.Element {
  const [local] = splitProps(props, [
    'path',
    'isDir',
    'isActiveMarkdown',
    'ctrl',
    'class',
    'children',
  ]);

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger as="div" class={local.class}>
        {local.children}
      </ContextMenuTrigger>
      <OverviewFileContextMenu
        path={local.path}
        isDir={local.isDir}
        isActiveMarkdown={local.isActiveMarkdown}
        ctrl={local.ctrl}
      />
    </ContextMenuRoot>
  );
}
