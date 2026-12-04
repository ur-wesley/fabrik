export function shortModelLabel(model: string): string {
  const clean = model.trim();
  if (clean === '') {
    return 'default';
  }
  const slash = clean.lastIndexOf('/');
  return slash >= 0 && slash < clean.length - 1 ? clean.slice(slash + 1) : clean;
}

export function formatTokenCount(total: number): string {
  if (!Number.isFinite(total) || total <= 0) {
    return '0';
  }
  if (total < 1000) {
    return String(Math.round(total));
  }
  const k = total / 1000;
  if (k >= 100) {
    return `${Math.round(k)}k`;
  }
  return `${k.toFixed(1).replace(/\.0$/u, '')}k`;
}
