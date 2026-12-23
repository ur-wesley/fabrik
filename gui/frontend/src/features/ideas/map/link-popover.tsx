import { Show, splitProps, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import {
  PopoverAnchor,
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
} from '../../../components/ui/popover';
import type { IdeaLink } from '../../../types/ideas';
import { relationLabel, type MapPoint } from './map-model';

export interface LinkPopoverProps {
  readonly link: IdeaLink | null;
  readonly anchor: MapPoint | null;
  readonly onKeep: (link: IdeaLink) => void;
  readonly onRemove: (link: IdeaLink) => void;
  readonly onClose: () => void;
}

function reasonText(link: IdeaLink): string {
  const reason = link.reason.trim();
  if (reason !== '') {
    return reason;
  }
  return link.state === 'suggested'
    ? 'The AI suggested this connection.'
    : 'You connected these two ideas.';
}

function popoverTitle(link: IdeaLink): string {
  const relation = relationLabel(link.relation);
  return relation === '' ? 'Connection' : relation;
}

/** Details of one connection with Keep (own link) and Remove (unlink). */
export function LinkPopover(props: LinkPopoverProps): JSX.Element {
  const [local] = splitProps(props, ['link', 'anchor', 'onKeep', 'onRemove', 'onClose']);
  const open = (): boolean => local.link !== null && local.anchor !== null;
  const anchorStyle = (): JSX.CSSProperties => {
    const point = local.anchor ?? { x: 0, y: 0 };
    return { left: `${String(point.x)}px`, top: `${String(point.y)}px` };
  };

  return (
    <PopoverRoot
      open={open()}
      onOpenChange={(next) => {
        if (!next) {
          local.onClose();
        }
      }}
      placement="bottom"
      gutter={8}
      flip
    >
      <PopoverAnchor
        class="pointer-events-none absolute size-px"
        style={anchorStyle()}
        aria-hidden="true"
      />
      <Show when={local.link}>
        {(link) => (
          <PopoverContent size="sm" data-testid="idea-link-popover">
            <PopoverHeader
              title={popoverTitle(link())}
              description={
                link().state === 'suggested' ? 'Suggested connection' : 'Your connection'
              }
              showClose
            />
            <PopoverBody>
              <p class="m-0 text-body text-fg">{reasonText(link())}</p>
            </PopoverBody>
            <PopoverFooter>
              <Show when={link().state === 'suggested'}>
                <Button variant="primary" size="sm" onClick={() => local.onKeep(link())}>
                  Keep
                </Button>
              </Show>
              <Button variant="ghost" size="sm" onClick={() => local.onRemove(link())}>
                Remove
              </Button>
            </PopoverFooter>
          </PopoverContent>
        )}
      </Show>
    </PopoverRoot>
  );
}
