import { Show, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  PopoverBody,
  PopoverCloseButton,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { Spinner } from '../../components/ui/spinner';
import { StatusDot } from '../../components/ui/status-dot';
import { useAppContext } from '../../context/app-context';
import { useAppUpdatesStore, type UpdatesSummary } from '../../stores/app-updates-store';
import { useCliStatusStore } from '../../stores/cli-status-store';
import {
  AppUpdateSection,
  CliUpdateSection,
  ProvidersUpdateSection,
} from './footer-updates-sections';

export function FooterUpdatesPill(): JSX.Element {
  const [, actions] = useAppContext();
  const updatesStore = useAppUpdatesStore();
  const cliStore = useCliStatusStore();

  const summary = (): UpdatesSummary => updatesStore.summary();
  const checking = (): boolean => updatesStore.checking();

  const tipLabel = (): string => {
    const current = summary();
    if (current.cli.isCritical && current.totalCount === 1) {
      return 'CLI needs attention';
    }
    return `${current.totalCount} ${current.totalCount === 1 ? 'update' : 'updates'} available`;
  };

  const triggerLabel = (): string => {
    const current = summary();
    if (current.cli.isCritical && current.totalCount === 1) {
      return 'CLI issue';
    }
    return `${current.totalCount} ${current.totalCount === 1 ? 'update' : 'updates'}`;
  };

  return (
    <Show when={summary().totalCount > 0 || cliStore.needsAttention()}>
      <PopoverRoot placement="top-start" gutter={6} flip fitViewport overflowPadding={8}>
        <FastTip label={tipLabel()} triggerClass="min-w-0 shrink">
          <PopoverTrigger
            as={Button}
            variant="ghost"
            size="sm"
            aria-label={tipLabel()}
            data-testid="footer-updates-trigger"
            class="h-5 shrink-0 gap-1.5 px-1.5 py-0 text-dense"
          >
            <StatusDot tone={summary().severity === 'danger' ? 'danger' : 'warning'} />
            <span class="i-mdi-arrow-up-circle-outline size-3.5 shrink-0" aria-hidden="true" />
            <span class="whitespace-nowrap font-medium tabular-nums tnum">{triggerLabel()}</span>
          </PopoverTrigger>
        </FastTip>

        <PopoverContent size="lg" data-testid="footer-updates-popover">
          <PopoverHeader
            title={
              <span class="flex items-center gap-2">
                <span>Updates</span>
                <Badge variant={summary().severity === 'danger' ? 'danger' : 'warning'}>
                  {summary().totalCount}
                </Badge>
              </span>
            }
            actions={
              <FastTip label="Refresh updates" disabled={checking()}>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label="Refresh updates"
                  disabled={checking()}
                  onClick={() => void updatesStore.checkAll(true)}
                  class="size-6"
                >
                  <Show
                    when={checking()}
                    fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
                  >
                    <Spinner size="sm" />
                  </Show>
                </Button>
              </FastTip>
            }
          />
          <PopoverBody>
            <AppUpdateSection summary={summary()} />
            <CliUpdateSection summary={summary()} />
            <ProvidersUpdateSection summary={summary()} />
          </PopoverBody>
          <PopoverFooter>
            <PopoverCloseButton
              as={Button}
              type="button"
              variant="ghost"
              size="sm"
              data-testid="footer-updates-open-providers"
              onClick={() => actions.openSettings('provider')}
              class="h-6 px-2 text-body"
            >
              Providers
            </PopoverCloseButton>
            <PopoverCloseButton
              as={Button}
              type="button"
              variant="ghost"
              size="sm"
              data-testid="footer-updates-open-cli"
              onClick={() => actions.openSettings('cli')}
              class="h-6 px-2 text-body"
            >
              CLI & MCP
            </PopoverCloseButton>
            <PopoverCloseButton
              as={Button}
              type="button"
              variant="ghost"
              size="sm"
              data-testid="footer-updates-open-about"
              onClick={() => actions.openSettings('about')}
              class="h-6 px-2 text-body"
            >
              About
            </PopoverCloseButton>
          </PopoverFooter>
        </PopoverContent>
      </PopoverRoot>
    </Show>
  );
}
