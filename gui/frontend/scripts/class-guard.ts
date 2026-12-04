#!/usr/bin/env bun
/**
 * class-guard — solidjs-ui class/token hygiene for the Wails frontend.
 *
 * Bans raw runtime-var classes (`bg-(--p-*)`, `text-(--theme-*)`, …),
 * arbitrary hex color utilities, tiny 8-10px arbitrary text sizes,
 * manual `color-mix()` over mapped vars, and non-`cn()` class composition
 * (template literals in `class`, direct `clsx`/`tailwind-merge` use).
 * It also keeps primitives uniform: raw radius, text sizes, Popover/Dialog
 * content, Kobalte imports, spinners, kbd, transition-all, legacy glass
 * surfaces, puppertino vars, native checkboxes, ARIA widget roles and raw
 * buttons are only allowed inside `src/components/ui/` (or where a rule's
 * `allowPaths` says so).
 * Use the semantic `@theme inline` tokens from `src/index.css`
 * (`bg-base`, `text-fg`, `text-muted`, `border-line`, `bg-panel`,
 * `bg-raised`, `bg-field`, `text-field-fg`, `border-field-line`,
 * `text-field-ph`, `bg-card`, `border-card-line`, `text-card-fg`, …)
 * composed with `cn()` from `src/lib/utils.ts`.
 *
 * Severity: `error` fails the run (exit 1). `warn` prints and exits 0,
 * unless `--strict` is passed, which treats warnings as errors.
 *
 * Inline allow: `guard-allow <rule-id>: <reason>` in any comment silences
 * that rule on the comment's line and on the line after it. A reason is
 * required. Works in `//`, block comments and JSX `{/* … *\/}` comments.
 *
 * Usage:
 *   bun scripts/class-guard.ts [--strict] [files-or-dirs…]
 *
 * With no args it checks the files changed in git (staged + unstaged +
 * untracked vs HEAD), so `bun run guard` only gates touched files. Pass
 * explicit paths to check anything else.
 */

import { execFileSync } from 'node:child_process';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { basename, dirname, join, relative, resolve } from 'node:path';

const HERE = import.meta.dir;
const FRONTEND_ROOT = dirname(HERE);

export type Severity = 'error' | 'warn';

export interface GuardRule {
  readonly id: string;
  readonly pattern: RegExp | readonly RegExp[];
  readonly message: string;
  /** Default `error`. `warn` prints but does not fail unless `--strict`. */
  readonly severity?: Severity;
  /** Basenames this rule never applies to. */
  readonly skipFiles?: readonly string[];
  /** Path prefixes relative to the frontend root, forward slashes (e.g. `src/components/ui/`). */
  readonly allowPaths?: readonly string[];
  /** Skip `*.test.ts(x)` files. */
  readonly skipTests?: boolean;
}

export interface Violation {
  readonly ruleId: string;
  readonly severity: Severity;
  readonly file: string;
  readonly line: number;
  readonly match: string;
  readonly message: string;
}

const UI = 'src/components/ui/';

export const RULES: readonly GuardRule[] = [
  {
    id: 'no-raw-var',
    pattern: /(\(|\[)--(p|theme|cp|primary-col)-[\w-]+/gu,
    message:
      'raw runtime-var class; use a semantic @theme token from src/index.css (bg-base, text-fg, text-muted, border-line, bg-panel, bg-field, …)',
  },
  {
    id: 'no-var-fn',
    pattern: /var\(--(p|theme|cp|primary-col)-[\w-]+\)/gu,
    message: 'raw var(--…) reference; use a semantic utility instead of var() in classes/styles',
  },
  {
    id: 'no-arbitrary-hex',
    pattern: /-\[#[0-9a-fA-F]{3,8}\]/gu,
    message: 'arbitrary hex color utility; use a semantic token or palette utility',
  },
  {
    id: 'no-tiny-text',
    pattern: /text-\[\d+px\]/gu,
    message: 'arbitrary text-[Npx] size; use text-xs, text-sm, or text-base',
  },
  {
    id: 'no-color-mix',
    pattern: /color-mix\s*\(/gu,
    message:
      'manual color-mix over mapped vars; use opacity-modified semantic utilities (e.g. bg-accent/12)',
  },
  {
    id: 'no-class-template',
    pattern: /class=\{`/gu,
    message: 'template literal in class prop; use cn() from src/lib/utils.ts',
  },
  {
    id: 'no-direct-clsx',
    pattern: /\b(?:clsx|twMerge)\s*\(/gu,
    message: 'direct clsx/twMerge call; use cn() from src/lib/utils.ts',
    skipFiles: ['utils.ts'],
  },
  {
    id: 'no-direct-clsx-import',
    pattern: /from\s+['"](clsx|tailwind-merge)['"]/gu,
    message: 'direct clsx/tailwind-merge import; use cn() from src/lib/utils.ts',
    skipFiles: ['utils.ts'],
  },
  {
    id: 'no-join-classes',
    pattern: /\.filter\(Boolean\)\.join\(/gu,
    message: "filter(Boolean).join(' ') class list; use cn() from src/lib/utils.ts",
  },
  {
    id: 'no-raw-radius',
    severity: 'error',
    skipTests: true,
    pattern: [
      // Named sizes and their directional forms: rounded-md, rounded-t-lg, rounded-full, ...
      /(?<![\w-])rounded(?:-[trblse]{1,2})?-(?:xs|sm|md|lg|xl|2xl|3xl|full)(?![\w-])/gu,
      // Bare `rounded` class token. The lookahead keeps it to class-string context.
      /(?<![\w-])rounded(?=[\s"'`}])/gu,
      // Arbitrary radius values.
      /(?<![\w-])rounded(?:-[trblse]{1,2})?-\[/gu,
    ],
    message:
      'raw radius; use a role token: rounded-control, rounded-card, rounded-floating, rounded-dialog, rounded-pill (or rounded-none)',
  },
  {
    id: 'no-raw-text-size',
    severity: 'warn',
    skipTests: true,
    allowPaths: [UI],
    pattern: /(?<![\w-])text-(?:xs|sm|base|lg|xl)(?![\w-])/gu,
    message:
      'raw text size; use a text utility: text-body, text-body-strong, text-meta, text-label, text-title, text-heading, text-code, text-dense',
  },
  {
    id: 'no-raw-popover',
    severity: 'error',
    skipTests: true,
    allowPaths: [UI],
    pattern: /\bPopover\.Content\b/gu,
    message: 'raw Popover.Content; use PopoverContent from src/components/ui/popover/',
  },
  {
    id: 'no-raw-dialog',
    severity: 'error',
    skipTests: true,
    allowPaths: [UI],
    pattern: /\bDialog\.Content\b/gu,
    message: 'raw Dialog.Content; use DialogContent from src/components/ui/dialog/',
  },
  {
    id: 'no-raw-kobalte',
    severity: 'warn',
    skipTests: true,
    allowPaths: [UI],
    pattern: /from\s+['"]@kobalte\/core/gu,
    message:
      'direct Kobalte import; use the wrapping primitive in src/components/ui/ (Tooltip, Dialog, Popover, Switch, Checkbox, menus)',
  },
  {
    id: 'no-raw-spinner',
    severity: 'error',
    skipTests: true,
    allowPaths: ['src/components/ui/spinner.tsx'],
    pattern: /(?<![\w-])animate-spin(?![\w-])/gu,
    message: 'animate-spin outside Spinner; use <Spinner> from src/components/ui/spinner.tsx',
  },
  {
    id: 'no-raw-kbd',
    severity: 'error',
    skipTests: true,
    allowPaths: ['src/components/ui/kbd', 'src/lib/hotkey'],
    pattern: [/<kbd[\s>]/gu, /['"`](?:Ctrl|Cmd)\+/gu],
    message:
      'raw <kbd> or hard-coded Ctrl+/Cmd+ label; use <Kbd combo|hotkey> from src/components/ui/kbd/ so labels follow the platform and user rebinds',
  },
  {
    id: 'no-transition-all',
    severity: 'error',
    skipTests: true,
    pattern: /(?<![\w-])transition-all(?![\w-])/gu,
    message:
      'transition-all; use transition-fast, transition-base, or name the properties (transition-[width])',
  },
  {
    id: 'no-legacy-surface',
    severity: 'error',
    skipTests: true,
    allowPaths: ['src/index.css', 'src/components/ui/glass-sheet'],
    pattern: /(?<![\w-])(?:glass-popover|glass-dialog|chrome-card|chrome-toolbar)(?![\w-])/gu,
    message:
      'legacy surface class; use surface-floating, surface-dialog, surface-toolbar, surface-banner, or surface-card',
  },
  {
    id: 'no-raw-glass-surface',
    severity: 'error',
    skipTests: true,
    allowPaths: [
      'src/index.css',
      'src/components/ui/glass-surface.tsx',
      'src/features/gallery/gallery-surfaces.tsx',
    ],
    pattern: /(?<![\w-])surface-(?:floating|dialog)(?![\w-])/gu,
    message:
      'raw glass surface class; use <GlassSurface> (or glassSurfaceClass) from src/components/ui/glass-surface.tsx',
  },
  {
    id: 'no-puppertino',
    severity: 'error',
    skipTests: true,
    pattern: /--p-[a-z]|puppertino/giu,
    message: 'Puppertino token or name; Puppertino is removed, use the semantic @theme tokens',
  },
  {
    id: 'no-input-checkbox',
    severity: 'error',
    skipTests: true,
    allowPaths: [UI],
    pattern: /type=\{?\s*["']checkbox["']/gu,
    message:
      'native checkbox input; use Checkbox (multi-select) or Switch (single on/off) from src/components/ui/',
  },
  {
    id: 'no-role-widgets',
    severity: 'warn',
    skipTests: true,
    allowPaths: [UI],
    pattern: /role=\{?\s*["'](?:tab|tablist|listbox|switch)["']/gu,
    message:
      'ARIA widget role outside src/components/ui/; use Tabs, Listbox, or Switch so keyboard and focus behaviour stays uniform',
  },
  {
    id: 'raw-button',
    severity: 'error',
    skipTests: true,
    allowPaths: [UI],
    pattern: /<button(?![\w-])/gu,
    message:
      'raw <button>; use Button, IconButton, or RowButton, or add a guard-allow raw-button comment with a reason on this line or the line above',
  },
];

const ALLOW_RE = /guard-allow\s+([\w-]+)\s*:\s*\S/gu;

/** Blank out block comments, keeping their newlines so line numbers stay true. */
function stripComments(source: string): string {
  const withoutBlocks = source.replace(/\/\*[\s\S]*?\*\//gu, (m) => m.replace(/[^\n]/gu, ''));
  return withoutBlocks
    .split('\n')
    .map((line) => line.replace(/(^|\s)\/\/.*$/u, '$1'))
    .join('\n');
}

/** rule id -> 1-based lines it is allowed on (the comment's own line and the next). */
function allowedLines(source: string): Map<string, Set<number>> {
  const allowed = new Map<string, Set<number>>();
  source.split('\n').forEach((text, index) => {
    const line = index + 1;
    for (const match of text.matchAll(ALLOW_RE)) {
      const id = match[1] ?? '';
      const lines = allowed.get(id) ?? new Set<number>();
      lines.add(line);
      lines.add(line + 1);
      allowed.set(id, lines);
    }
  });
  return allowed;
}

function lineOf(source: string, index: number): number {
  let line = 1;
  for (let i = 0; i < index; i++) {
    if (source[i] === '\n') {
      line += 1;
    }
  }
  return line;
}

/** Lint one source file. `relPath` is relative to the frontend root, e.g. `src/x/y.tsx`. */
export function lintSource(relPath: string, source: string): Violation[] {
  const rel = relPath.replace(/\\/gu, '/');
  const base = basename(rel);
  const isTest = /\.test\.tsx?$/u.test(rel);
  const stripped = stripComments(source);
  const allowed = allowedLines(source);
  const violations: Violation[] = [];
  for (const rule of RULES) {
    if (rule.skipFiles?.includes(base) === true) {
      continue;
    }
    if (rule.skipTests === true && isTest) {
      continue;
    }
    if (rule.allowPaths?.some((prefix) => rel.startsWith(prefix)) === true) {
      continue;
    }
    const patterns = rule.pattern instanceof RegExp ? [rule.pattern] : rule.pattern;
    const severity: Severity = rule.severity ?? 'error';
    for (const pattern of patterns) {
      for (const match of stripped.matchAll(pattern)) {
        const line = lineOf(stripped, match.index ?? 0);
        if (allowed.get(rule.id)?.has(line) === true) {
          continue;
        }
        violations.push({
          ruleId: rule.id,
          severity,
          file: rel,
          line,
          match: match[0],
          message: rule.message,
        });
      }
    }
  }
  return violations;
}

/** Exit code for a set of violations: errors fail; warnings fail only under `strict`. */
export function exitCodeFor(violations: readonly Violation[], strict: boolean): number {
  return violations.some((v) => v.severity === 'error' || strict) ? 1 : 0;
}

function isSourceFile(path: string): boolean {
  if (!path.endsWith('.ts') && !path.endsWith('.tsx')) {
    return false;
  }
  const rel = relative(FRONTEND_ROOT, path);
  return (
    !rel.startsWith('..') &&
    !rel.includes('node_modules') &&
    !rel.split(/[/\\]/u).includes('dist') &&
    !rel.includes('bindings')
  );
}

function expandInputs(inputs: readonly string[]): string[] {
  const out: string[] = [];
  const visit = (path: string): void => {
    const abs = resolve(FRONTEND_ROOT, path);
    let stat;
    try {
      stat = statSync(abs);
    } catch {
      return;
    }
    if (stat.isDirectory()) {
      for (const entry of readdirSync(abs)) {
        visit(join(abs, entry));
      }
      return;
    }
    if (isSourceFile(abs)) {
      out.push(abs);
    }
  };
  for (const input of inputs) {
    visit(input);
  }
  return [...new Set(out)].sort();
}

function gitOutput(args: readonly string[]): string {
  try {
    return execFileSync('git', [...args], { cwd: FRONTEND_ROOT, encoding: 'utf8' });
  } catch {
    return '';
  }
}

function changedFiles(): string[] {
  const tracked = gitOutput(['diff', '--name-only', 'HEAD']);
  const untracked = gitOutput(['ls-files', '--others', '--exclude-standard']);
  return expandInputs(
    `${tracked}\n${untracked}`
      .split('\n')
      .map((l) => l.trim())
      .filter((l) => l.length > 0),
  );
}

function printSummary(violations: readonly Violation[]): void {
  const counts = new Map<string, { error: number; warn: number }>();
  for (const v of violations) {
    const row = counts.get(v.ruleId) ?? { error: 0, warn: 0 };
    if (v.severity === 'error') {
      row.error += 1;
    } else {
      row.warn += 1;
    }
    counts.set(v.ruleId, row);
  }
  for (const [id, row] of [...counts].sort(([a], [b]) => a.localeCompare(b))) {
    console.error(`  ${id}: ${row.error} error(s), ${row.warn} warning(s)`);
  }
}

function main(argv: readonly string[]): void {
  const strict = argv.includes('--strict');
  const inputs = argv.filter((a) => !a.startsWith('--'));
  const files = inputs.length > 0 ? expandInputs(inputs) : changedFiles();
  if (files.length === 0) {
    console.log('class-guard: no files to check — clean.');
    return;
  }
  const violations: Violation[] = [];
  for (const file of files) {
    const rel = relative(FRONTEND_ROOT, file);
    violations.push(...lintSource(rel, readFileSync(file, 'utf8')));
  }
  for (const v of violations) {
    const label = v.severity === 'error' || strict ? 'error' : 'warn';
    console.error(`${v.file}:${v.line}: ${label} [${v.ruleId}] ${v.message} → ${v.match}`);
  }
  const errors = violations.filter((v) => v.severity === 'error').length;
  const warnings = violations.length - errors;
  if (violations.length > 0) {
    printSummary(violations);
  }
  if (exitCodeFor(violations, strict) !== 0) {
    const suffix = strict && warnings > 0 ? ` + ${warnings} warning(s) (--strict)` : '';
    console.error(`class-guard: ${errors} error(s)${suffix} in ${files.length} file(s).`);
    process.exitCode = 1;
    return;
  }
  if (warnings > 0) {
    console.log(`class-guard: passed with ${warnings} warning(s) (${files.length} file(s)).`);
    return;
  }
  console.log(`class-guard: clean (${files.length} file(s)).`);
}

if (import.meta.main) {
  main(process.argv.slice(2));
}
