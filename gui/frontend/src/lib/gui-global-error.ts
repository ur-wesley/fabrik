import { isBenignGlobalError, reloadFabrikApp } from './app-error';

export type GlobalRuntimeErrorSource = 'window' | 'promise';

export type GlobalRuntimeErrorHandler = (err: unknown, source: GlobalRuntimeErrorSource) => void;

export const handleGuiWindowError = (onError: (err: unknown) => void, event: ErrorEvent): void => {
  const message = event.message ?? '';
  if (isBenignGlobalError(message)) {
    return;
  }
  onError(event.error ?? event.message);
};

export const handleGuiUnhandledRejection = (
  onError: (err: unknown) => void,
  event: Pick<PromiseRejectionEvent, 'reason'>,
): void => {
  onError(event.reason);
};

const onRefreshKey = (event: KeyboardEvent): void => {
  const isRefreshKey =
    event.key === 'F5' ||
    ((event.ctrlKey || event.metaKey) &&
      !event.altKey &&
      !event.shiftKey &&
      event.key.toLowerCase() === 'r');
  if (isRefreshKey) {
    event.preventDefault();
    reloadFabrikApp();
  }
};

export const registerGuiGlobalErrorHandlers = (
  onRuntimeError: GlobalRuntimeErrorHandler,
): (() => void) => {
  const onError = (event: ErrorEvent): void =>
    handleGuiWindowError((err) => onRuntimeError(err, 'window'), event);
  const onRejection = (event: PromiseRejectionEvent): void =>
    handleGuiUnhandledRejection((err) => onRuntimeError(err, 'promise'), event);
  window.addEventListener('keydown', onRefreshKey);
  window.addEventListener('error', onError);
  window.addEventListener('unhandledrejection', onRejection);
  return () => {
    window.removeEventListener('keydown', onRefreshKey);
    window.removeEventListener('error', onError);
    window.removeEventListener('unhandledrejection', onRejection);
  };
};
