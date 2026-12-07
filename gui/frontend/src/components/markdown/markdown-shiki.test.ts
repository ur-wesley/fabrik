import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { highlightCodeLines, resolveShikiLanguage } from './markdown-shiki';
import { resolveFiletypeFromFileName } from './shiki-filetype';

describe('resolveShikiLanguage tree-sitter aliases', () => {
  test('maps tree-sitter display names to Shiki ids', () => {
    const cases: ReadonlyArray<readonly [string, string]> = [
      ['Objective-C++', 'cpp'],
      ['Protocol Buffer', 'proto'],
      ['Batchfile', 'bat'],
      ['Visual Basic .NET', 'vb'],
      ['Common Lisp', 'lisp'],
      ['Emacs Lisp', 'emacs-lisp'],
      ['Java Properties', 'properties'],
      ['reStructuredText', 'rst'],
      ['Git Commit', 'git-commit'],
      ['Git Rebase', 'git-rebase'],
      ['WebAssembly', 'wasm'],
      ['Wolfram Language', 'wolfram'],
      ['Cuda', 'cpp'],
    ];
    for (const [input, want] of cases) {
      expect(resolveShikiLanguage(input)).toBe(want);
    }
  });
});

const FILENAME_CASES: ReadonlyArray<readonly [string, string]> = [
  ['Dockerfile', 'dockerfile'],
  ['Makefile', 'makefile'],
  ['CMakeLists.txt', 'cmake'],
  ['Jenkinsfile', 'groovy'],
  ['.bashrc', 'bash'],
  ['.zshrc', 'zsh'],
  ['.env', 'dotenv'],
  ['.env.local', 'dotenv'],
  ['go.mod', 'go'],
  ['go.sum', 'go'],
  ['Cargo.toml', 'toml'],
  ['package.json', 'json'],
  ['tsconfig.json', 'json'],
  ['pyproject.toml', 'toml'],
  ['Gemfile', 'ruby'],
  ['Rakefile', 'ruby'],
  ['.editorconfig', 'ini'],
  ['nginx.conf', 'nginx'],
];

const EXTENSION_CASES: ReadonlyArray<readonly [string, string]> = [
  ['a.ts', 'typescript'],
  ['a.mts', 'mts'],
  ['a.cts', 'cts'],
  ['a.tsx', 'tsx'],
  ['a.js', 'javascript'],
  ['a.mjs', 'javascript'],
  ['a.cjs', 'javascript'],
  ['a.jsx', 'jsx'],
  ['a.go', 'go'],
  ['a.rs', 'rust'],
  ['a.py', 'python'],
  ['a.rb', 'ruby'],
  ['a.java', 'java'],
  ['a.kt', 'kotlin'],
  ['a.kts', 'kts'],
  ['a.swift', 'swift'],
  ['a.c', 'c'],
  ['a.h', 'c'],
  ['a.cpp', 'cpp'],
  ['a.cc', 'cpp'],
  ['a.cxx', 'cpp'],
  ['a.hpp', 'cpp'],
  ['a.cs', 'csharp'],
  ['a.fs', 'fsharp'],
  ['a.php', 'php'],
  ['a.sh', 'bash'],
  ['a.bash', 'bash'],
  ['a.zsh', 'zsh'],
  ['a.fish', 'fish'],
  ['a.ps1', 'powershell'],
  ['a.bat', 'bat'],
  ['a.cmd', 'cmd'],
  ['a.json', 'json'],
  ['a.jsonc', 'jsonc'],
  ['a.json5', 'json5'],
  ['a.yml', 'yaml'],
  ['a.yaml', 'yaml'],
  ['a.toml', 'toml'],
  ['a.ini', 'ini'],
  ['a.cfg', 'ini'],
  ['a.conf', 'ini'],
  ['a.xml', 'xml'],
  ['a.svg', 'xml'],
  ['a.html', 'html'],
  ['a.htm', 'html'],
  ['a.css', 'css'],
  ['a.scss', 'scss'],
  ['a.sass', 'sass'],
  ['a.less', 'less'],
  ['a.sql', 'sql'],
  ['a.graphql', 'graphql'],
  ['a.gql', 'graphql'],
  ['a.proto', 'proto'],
  ['a.md', 'markdown'],
  ['a.mdx', 'mdx'],
  ['a.markdown', 'markdown'],
  ['a.diff', 'diff'],
  ['a.patch', 'diff'],
  ['a.dockerfile', 'dockerfile'],
  ['a.makefile', 'makefile'],
  ['a.lua', 'lua'],
  ['a.zig', 'zig'],
  ['a.nim', 'nim'],
  ['a.ex', 'elixir'],
  ['a.exs', 'elixir'],
  ['a.erl', 'erlang'],
  ['a.clj', 'clojure'],
  ['a.hs', 'haskell'],
  ['a.ml', 'ocaml'],
  ['a.ocaml', 'ocaml'],
  ['a.r', 'r'],
  ['a.scala', 'scala'],
  ['a.dart', 'dart'],
  ['a.vue', 'vue'],
  ['a.svelte', 'svelte'],
  ['a.astro', 'astro'],
  ['a.prisma', 'prisma'],
  ['a.tf', 'hcl'],
  ['a.hcl', 'hcl'],
  ['a.nix', 'nix'],
  ['a.cmake', 'cmake'],
  ['a.tex', 'latex'],
  ['a.latex', 'latex'],
  ['a.csv', 'csv'],
  ['a.tsv', 'tsv'],
  ['a.vim', 'vim'],
  ['a.groovy', 'groovy'],
  ['a.gradle', 'groovy'],
  ['a.pl', 'perl'],
  ['a.pm', 'perl'],
  ['a.awk', 'awk'],
  ['a.sed', 'bash'],
  ['a.asm', 'asm'],
  ['a.s', 'asm'],
  ['a.wasm', 'wasm'],
  ['a.wat', 'wasm'],
  ['a.wgsl', 'wgsl'],
  ['a.glsl', 'glsl'],
  ['a.hlsl', 'hlsl'],
  ['a.sol', 'solidity'],
  ['a.move', 'move'],
  ['a.gleam', 'gleam'],
  ['a.v', 'v'],
  ['a.sv', 'system-verilog'],
  ['a.vhd', 'vhdl'],
  ['a.vhdl', 'vhdl'],
  ['a.elm', 'elm'],
  ['a.purs', 'purescript'],
  ['a.rkt', 'racket'],
  ['a.scm', 'scheme'],
  ['a.lisp', 'lisp'],
  ['a.el', 'elisp'],
];

describe('resolveFiletypeFromFileName', () => {
  test('maps known filenames regardless of case', () => {
    for (const [name, want] of FILENAME_CASES) {
      expect(`${name} -> ${resolveFiletypeFromFileName(name)}`).toBe(`${name} -> ${want}`);
      expect(`${name} -> ${resolveFiletypeFromFileName(name.toUpperCase())}`).toBe(
        `${name} -> ${want}`,
      );
    }
  });

  test('maps known extensions', () => {
    for (const [name, want] of EXTENSION_CASES) {
      expect(`${name} -> ${resolveFiletypeFromFileName(name)}`).toBe(`${name} -> ${want}`);
    }
  });

  test('reads the basename of posix and windows paths', () => {
    expect(resolveFiletypeFromFileName('src/lib/api.ts')).toBe('typescript');
    expect(resolveFiletypeFromFileName('C:\\repo\\cmd\\main.go')).toBe('go');
    expect(resolveFiletypeFromFileName('./Dockerfile')).toBe('dockerfile');
    expect(resolveFiletypeFromFileName('  src/index.css  ')).toBe('css');
  });

  test('uses the last dotted segment', () => {
    expect(resolveFiletypeFromFileName('src/types.d.ts')).toBe('typescript');
    expect(resolveFiletypeFromFileName('button.test.tsx')).toBe('tsx');
    expect(resolveFiletypeFromFileName('docker-compose.yml')).toBe('yaml');
  });

  test('does not invent filetypes without filename or extension', () => {
    expect(resolveFiletypeFromFileName('')).toBe('text');
    expect(resolveFiletypeFromFileName('typescript')).toBe('text');
    expect(resolveFiletypeFromFileName('notes.unknownext')).toBe('text');
  });

  test('every mapped language id exists in the Shiki registry', async () => {
    const { bundledLanguages } = await import('shiki/langs');
    const names = [...FILENAME_CASES, ...EXTENSION_CASES].map(([name]) => name);
    for (const name of names) {
      const lang = resolveFiletypeFromFileName(name);
      expect(`${name}: ${lang}`).toBe(
        `${name}: ${Object.hasOwn(bundledLanguages, lang) ? lang : 'text'}`,
      );
    }
  });
});

describe('resolveShikiLanguage paths', () => {
  test('resolves paths through the local filetype lookup', () => {
    expect(resolveShikiLanguage('src/app/page.tsx')).toBe('tsx');
    expect(resolveShikiLanguage('cmd/server/main.go')).toBe('go');
    expect(resolveShikiLanguage('scripts/release.sh')).toBe('bash');
  });

  test('keeps bare language tokens and rejects unknown paths', () => {
    expect(resolveShikiLanguage('ts')).toBe('ts');
    expect(resolveShikiLanguage('dockerfile')).toBe('dockerfile');
    expect(resolveShikiLanguage('makefile')).toBe('makefile');
    expect(resolveShikiLanguage('text')).toBe('text');
    expect(resolveShikiLanguage('')).toBe('text');
    expect(resolveShikiLanguage('src/unknown.unknownext')).toBe('text');
  });
});

describe('lazy Shiki grammar loading', () => {
  test('highlights a grammar the core highlighter does not preload', async () => {
    const lines = await highlightCodeLines('local answer = 42', 'lua');
    expect(lines).not.toBeNull();
    const tokens = lines?.[0] ?? [];
    expect(tokens.map((token) => token.content).join('')).toBe('local answer = 42');
    expect(tokens.some((token) => token.htmlStyle !== undefined)).toBe(true);
  });

  test('degrades unknown languages to plain tokens', async () => {
    const lines = await highlightCodeLines('plain prose', 'not-a-real-language');
    expect(lines).not.toBeNull();
    expect(lines?.[0]?.map((token) => token.content).join('')).toBe('plain prose');
  });
});

describe('markdown-shiki module graph', () => {
  const source = readFileSync(join(import.meta.dir, 'markdown-shiki.ts'), 'utf8');
  const valueImports = (source.match(/^import (?!type\b)[^;]*;$/gm) ?? []).join('\n');

  test('never imports the diff bundle or the grammar registry eagerly', () => {
    expect(source).not.toContain('@pierre/diffs');
    expect(valueImports).not.toContain('shiki/langs');
  });
});
