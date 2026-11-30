export const reloadFabrikApp = (): void => {
  globalThis.location.reload();
};

export const formatAppError = (err: unknown): string => {
  if (err instanceof Error) {
    return err.stack ?? err.message;
  }
  if (typeof err === 'string') {
    return err;
  }
  if (err !== null && typeof err === 'object') {
    try {
      return JSON.stringify(err, null, 2);
    } catch {
      return Object.prototype.toString.call(err);
    }
  }
  return String(err);
};

export const extractErrorSummary = (err: unknown): string => {
  if (err instanceof Error) {
    const msg = err.message.trim();
    return msg !== '' ? msg : err.name || 'Unexpected error';
  }
  if (typeof err === 'string') {
    const firstLine = err.split(/\r?\n/u)[0]?.trim() ?? '';
    return firstLine !== '' ? firstLine : 'Unexpected error';
  }
  if (err !== null && typeof err === 'object' && 'message' in err) {
    const rawMsg = (err as { readonly message?: unknown }).message;
    if (typeof rawMsg === 'string' && rawMsg.trim() !== '') {
      return rawMsg.trim();
    }
  }
  const fallback = String(err).trim();
  return fallback !== '' ? fallback : 'Unexpected error';
};

export const isBenignGlobalError = (message: string): boolean => {
  return message.includes('ResizeObserver loop');
};
