export interface HtmlFrameTheme {
  readonly appearance: 'light' | 'dark';
  readonly variables: Readonly<Record<string, string>>;
}

type Palette = Readonly<Record<string, string>>;

const MIN_GRAPHIC_CONTRAST = 3;
const GRAPHIC_STEPS = 20;
const UNSAFE_CSS_VALUE = /[;{}<>]/gu;

const FALLBACK_DARK_PALETTE: Palette = {
  '--theme-bg-app': '#18181b',
  '--theme-bg-sunken': '#1f1f23',
  '--theme-surface': '#27272a',
  '--theme-text-primary': '#f4f4f5',
  '--theme-text-secondary': '#a1a1aa',
  '--theme-border': '#3f3f46',
  '--theme-accent': '#38bdf8',
  '--theme-accent-solid': '#38bdf8',
  '--theme-accent-subtle': '#0c4a6e',
  '--theme-accent-ink': '#bae6fd',
  '--theme-on-accent': '#000000',
  '--theme-danger': '#f87171',
  '--theme-danger-bg': '#450a0a',
  '--theme-warning': '#fbbf24',
  '--theme-warning-bg': '#451a03',
  '--theme-success': '#4ade80',
  '--theme-info': '#67e8f9',
};

const FALLBACK_LIGHT_PALETTE: Palette = {
  '--theme-bg-app': '#ffffff',
  '--theme-bg-sunken': '#ececee',
  '--theme-surface': '#f4f4f5',
  '--theme-text-primary': '#18181b',
  '--theme-text-secondary': '#71717a',
  '--theme-border': '#e4e4e7',
  '--theme-accent': '#0284c7',
  '--theme-accent-solid': '#0284c7',
  '--theme-accent-subtle': '#e0f2fe',
  '--theme-accent-ink': '#075985',
  '--theme-on-accent': '#ffffff',
  '--theme-danger': '#dc2626',
  '--theme-danger-bg': '#fee2e2',
  '--theme-warning': '#d97706',
  '--theme-warning-bg': '#fef3c7',
  '--theme-success': '#16a34a',
  '--theme-info': '#0e7490',
};

const HOST_VARIABLE_MAP: readonly (readonly [string, string])[] = [
  ['--background', '--theme-bg-app'],
  ['--foreground', '--theme-text-primary'],
  ['--muted', '--theme-bg-sunken'],
  ['--muted-foreground', '--theme-text-secondary'],
  ['--card', '--theme-surface'],
  ['--card-foreground', '--theme-text-primary'],
  ['--popover', '--theme-surface'],
  ['--popover-foreground', '--theme-text-primary'],
  ['--secondary', '--theme-bg-sunken'],
  ['--secondary-foreground', '--theme-text-primary'],
  ['--border', '--theme-border'],
  ['--input', '--theme-border'],
  ['--ring', '--theme-accent'],
  ['--primary', '--theme-accent-solid'],
  ['--primary-foreground', '--theme-on-accent'],
  ['--accent-foreground', '--theme-on-accent'],
  ['--accent-surface', '--theme-accent-subtle'],
  ['--accent-surface-foreground', '--theme-accent-ink'],
  ['--destructive', '--theme-danger'],
  ['--destructive-foreground', '--theme-on-accent'],
  ['--destructive-surface', '--theme-danger-bg'],
  ['--warning', '--theme-warning'],
  ['--warning-foreground', '--theme-text-primary'],
  ['--warning-surface', '--theme-warning-bg'],
  ['--success', '--theme-success'],
  ['--success-foreground', '--theme-success'],
  ['--info', '--theme-info'],
  ['--info-foreground', '--theme-info'],
  ['--code-background', '--theme-bg-sunken'],
  ['--code-foreground', '--theme-text-primary'],
];

const CHART_COLORS: Readonly<Record<'light' | 'dark', readonly string[]>> = {
  light: ['#0d9488', '#d97706', '#9333ea', '#e11d48', '#65a30d'],
  dark: ['#2dd4bf', '#fbbf24', '#c084fc', '#fb7185', '#a3e635'],
};

const FIXED_VARIABLES: Palette = {
  '--radius': '0.5rem',
  '--font-sans': "'IBM Plex Sans', system-ui, sans-serif",
  '--font-mono': "'JetBrains Mono Variable', Consolas, monospace",
};

export const HTML_FRAME_THEME_KEYS: readonly string[] = [
  ...HOST_VARIABLE_MAP.map(([frameVariable]) => frameVariable),
  '--accent',
  '--chart-1',
  '--chart-2',
  '--chart-3',
  '--chart-4',
  '--chart-5',
  '--chart-6',
  ...Object.keys(FIXED_VARIABLES),
];

interface Rgb {
  readonly r: number;
  readonly g: number;
  readonly b: number;
}

const WHITE: Rgb = { r: 255, g: 255, b: 255 };
const BLACK: Rgb = { r: 0, g: 0, b: 0 };

export function sanitizeCssValue(raw: string): string {
  return raw.replace(UNSAFE_CSS_VALUE, '').trim();
}

function readHostVariable(hostVariable: string): string {
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function') {
    return '';
  }
  try {
    return getComputedStyle(document.documentElement).getPropertyValue(hostVariable).trim();
  } catch {
    return '';
  }
}

function clampChannel(value: number): number {
  return Math.min(255, Math.max(0, Math.round(value)));
}

function toRgb(red: number, green: number, blue: number): Rgb {
  return { r: clampChannel(red), g: clampChannel(green), b: clampChannel(blue) };
}

function parseHexColor(value: string): Rgb | null {
  const hex = value.slice(1);
  if (!/^[0-9a-f]+$/iu.test(hex)) {
    return null;
  }
  if (hex.length === 3 || hex.length === 4) {
    const [r, g, b] = [hex[0], hex[1], hex[2]];
    if (r === undefined || g === undefined || b === undefined) {
      return null;
    }
    return toRgb(
      Number.parseInt(`${r}${r}`, 16),
      Number.parseInt(`${g}${g}`, 16),
      Number.parseInt(`${b}${b}`, 16),
    );
  }
  if (hex.length !== 6 && hex.length !== 8) {
    return null;
  }
  return toRgb(
    Number.parseInt(hex.slice(0, 2), 16),
    Number.parseInt(hex.slice(2, 4), 16),
    Number.parseInt(hex.slice(4, 6), 16),
  );
}

function parseChannel(raw: string | undefined): number | null {
  if (raw === undefined) {
    return null;
  }
  const numeric = raw.endsWith('%') ? (Number.parseFloat(raw) / 100) * 255 : Number.parseFloat(raw);
  return Number.isFinite(numeric) ? numeric : null;
}

function parseRgbColor(value: string): Rgb | null {
  const match = /^rgba?\(([^)]+)\)$/iu.exec(value);
  if (match === null || match[1] === undefined) {
    return null;
  }
  const parts = match[1]
    .replace(/\//gu, ' ')
    .split(/[\s,]+/u)
    .filter((part) => part !== '');
  if (parts.length < 3) {
    return null;
  }
  const red = parseChannel(parts[0]);
  const green = parseChannel(parts[1]);
  const blue = parseChannel(parts[2]);
  if (red === null || green === null || blue === null) {
    return null;
  }
  return toRgb(red, green, blue);
}

function oklchToRgb(lightness: number, chroma: number, hue: number): Rgb {
  const radians = (hue * Math.PI) / 180;
  const a = chroma * Math.cos(radians);
  const b = chroma * Math.sin(radians);
  const lPrime = lightness + 0.3963377774 * a + 0.2158037573 * b;
  const mPrime = lightness - 0.1055613458 * a - 0.0638541728 * b;
  const sPrime = lightness - 0.0894841775 * a - 1.291485548 * b;
  const l = lPrime ** 3;
  const m = mPrime ** 3;
  const s = sPrime ** 3;
  const linear = [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
  ];
  const [red = 0, green = 0, blue = 0] = linear.map((channel) => {
    const encoded =
      channel <= 0.0031308 ? 12.92 * channel : 1.055 * Math.abs(channel) ** (1 / 2.4) - 0.055;
    return encoded * 255;
  });
  return toRgb(red, green, blue);
}

function parseOklchColor(value: string): Rgb | null {
  const match = /^oklch\(([^)]+)\)$/iu.exec(value);
  if (match === null || match[1] === undefined) {
    return null;
  }
  const parts = match[1]
    .replace(/\//gu, ' ')
    .split(/[\s,]+/u)
    .filter((part) => part !== '');
  const lightness = Number.parseFloat(parts[0] ?? '');
  const chroma = Number.parseFloat(parts[1] ?? '');
  const hue = parts[2] === undefined ? 0 : Number.parseFloat(parts[2]);
  if (!Number.isFinite(lightness) || !Number.isFinite(chroma) || !Number.isFinite(hue)) {
    return null;
  }
  const normalizedLightness = lightness > 1 ? lightness / 100 : lightness;
  return oklchToRgb(normalizedLightness, chroma, hue);
}

function parseColor(value: string): Rgb | null {
  const candidate = value.trim();
  if (candidate.startsWith('#')) {
    return parseHexColor(candidate);
  }
  if (/^rgba?\(/iu.test(candidate)) {
    return parseRgbColor(candidate);
  }
  if (/^oklch\(/iu.test(candidate)) {
    return parseOklchColor(candidate);
  }
  return null;
}

function channelLuminance(channel: number): number {
  const normalized = channel / 255;
  return normalized <= 0.03928 ? normalized / 12.92 : ((normalized + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance(color: Rgb): number {
  return (
    0.2126 * channelLuminance(color.r) +
    0.7152 * channelLuminance(color.g) +
    0.0722 * channelLuminance(color.b)
  );
}

function contrastRatio(a: Rgb, b: Rgb): number {
  const first = relativeLuminance(a);
  const second = relativeLuminance(b);
  const lighter = Math.max(first, second);
  const darker = Math.min(first, second);
  return (lighter + 0.05) / (darker + 0.05);
}

function mixTowards(from: Rgb, to: Rgb, ratio: number): Rgb {
  return toRgb(
    from.r + (to.r - from.r) * ratio,
    from.g + (to.g - from.g) * ratio,
    from.b + (to.b - from.b) * ratio,
  );
}

function formatHex(color: Rgb): string {
  return `#${[color.r, color.g, color.b]
    .map((channel) => channel.toString(16).padStart(2, '0'))
    .join('')}`;
}

/**
 * T3's graphic colour rule: an accent used for chart lines and marks must stay
 * visible, so lift it toward white or black until it clears 3:1 on the canvas.
 */
export function graphicColorOn(color: string, canvas: string): string {
  const safeColor = sanitizeCssValue(color);
  const safeCanvas = sanitizeCssValue(canvas);
  const parsedColor = parseColor(safeColor);
  const parsedCanvas = parseColor(safeCanvas);
  if (parsedColor === null || parsedCanvas === null) {
    return safeColor;
  }
  if (contrastRatio(parsedColor, parsedCanvas) >= MIN_GRAPHIC_CONTRAST) {
    return safeColor;
  }
  const target = relativeLuminance(parsedCanvas) < 0.5 ? WHITE : BLACK;
  for (let step = 1; step <= GRAPHIC_STEPS; step += 1) {
    const candidate = mixTowards(parsedColor, target, step / GRAPHIC_STEPS);
    if (contrastRatio(candidate, parsedCanvas) >= MIN_GRAPHIC_CONTRAST) {
      return formatHex(candidate);
    }
  }
  return formatHex(target);
}

export function buildHtmlFrameTheme(
  dark: boolean,
  read: (hostVariable: string) => string = readHostVariable,
): HtmlFrameTheme {
  const appearance = dark ? 'dark' : 'light';
  const fallback = dark ? FALLBACK_DARK_PALETTE : FALLBACK_LIGHT_PALETTE;
  const resolved = new Map<string, string>();
  const hostValue = (hostVariable: string): string => {
    const cached = resolved.get(hostVariable);
    if (cached !== undefined) {
      return cached;
    }
    const readValue = sanitizeCssValue(read(hostVariable));
    const value = readValue === '' ? (fallback[hostVariable] ?? '') : readValue;
    resolved.set(hostVariable, value);
    return value;
  };

  const variables: Record<string, string> = {};
  for (const [frameVariable, hostVariable] of HOST_VARIABLE_MAP) {
    variables[frameVariable] = hostValue(hostVariable);
  }
  const accent = graphicColorOn(hostValue('--theme-accent'), hostValue('--theme-bg-app'));
  variables['--accent'] = accent;
  variables['--chart-1'] = accent;
  CHART_COLORS[appearance].forEach((color, index) => {
    variables[`--chart-${index + 2}`] = color;
  });
  for (const [frameVariable, value] of Object.entries(FIXED_VARIABLES)) {
    variables[frameVariable] = value;
  }
  for (const [frameVariable, value] of Object.entries(variables)) {
    variables[frameVariable] = sanitizeCssValue(value);
  }
  return { appearance, variables };
}
