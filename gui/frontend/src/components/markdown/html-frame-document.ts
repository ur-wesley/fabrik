import type { HtmlFrameTheme } from './html-frame-theme';

export const HTML_FRAME_CSP =
  "default-src 'none'; script-src 'unsafe-inline' https://cdn.jsdelivr.net https://cdnjs.cloudflare.com https://unpkg.com; style-src 'unsafe-inline' https://fonts.googleapis.com; font-src data: https://fonts.gstatic.com; img-src data: blob: https:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'";

export const HTML_FRAME_BASE_CSS = [
  'html{box-sizing:border-box;padding:8px;background:transparent;color:var(--foreground);font-family:var(--font-sans);font-size:14px;line-height:1.5;scrollbar-width:none}',
  'body{margin:0}',
  'code,pre{font-family:var(--font-mono)}',
  ':focus-visible{outline:2px solid var(--ring)}',
].join('');

const HTML_FRAME_BOOTSTRAP = [
  '(function () {',
  "  'use strict';",
  '  var host = window.parent;',
  '  if (!host || host === window) { return; }',
  '  var lastHeight = -1;',
  '  var unsafeValue = /[;{}<>]/g;',
  '  var variableName = /^--[a-z0-9-]+$/;',
  '  function post(method, params) {',
  "    host.postMessage({ jsonrpc: '2.0', method: method, params: params || {} }, '*');",
  '  }',
  '  function boxHeight(node) {',
  '    if (!node) { return 0; }',
  '    var rect = node.getBoundingClientRect();',
  '    var painted = rect && typeof rect.height === "number" ? Math.ceil(rect.height) : 0;',
  '    return Math.max(node.scrollHeight || 0, painted);',
  '  }',
  '  function publishSize() {',
  '    var scaled = Math.ceil(Math.max(boxHeight(document.documentElement), boxHeight(document.body)));',
  '    if (!scaled || scaled === lastHeight) { return; }',
  '    lastHeight = scaled;',
  "    post('ui/notifications/size-changed', { height: scaled });",
  '  }',
  '  function observe() {',
  '    if (typeof ResizeObserver === "function") {',
  '      var observer = new ResizeObserver(publishSize);',
  '      if (document.documentElement) { observer.observe(document.documentElement); }',
  '      if (document.body) { observer.observe(document.body); }',
  '    }',
  '    publishSize();',
  '  }',
  '  function applyTheme(appearance, variables) {',
  '    var style = document.getElementById("fabrik-theme");',
  '    if (!style || !variables || typeof variables !== "object") { return; }',
  '    var declarations = [];',
  '    for (var name in variables) {',
  '      if (!Object.prototype.hasOwnProperty.call(variables, name)) { continue; }',
  '      if (!variableName.test(name)) { continue; }',
  '      var value = String(variables[name]).replace(unsafeValue, "").trim();',
  '      if (value !== "") { declarations.push(name + ":" + value); }',
  '    }',
  '    if (declarations.length === 0) { return; }',
  '    var scheme = appearance === "light" ? "light" : "dark";',
  '    style.textContent = ":root{color-scheme:" + scheme + ";" + declarations.join(";") + "}";',
  '  }',
  '  function onHostMessage(event) {',
  '    var data = event.data;',
  '    if (!data || typeof data !== "object") { return; }',
  '    if (data.method !== "ui/notifications/host-context-changed") { return; }',
  '    var params = data.params && typeof data.params === "object" ? data.params : {};',
  '    var context = params.hostContext && typeof params.hostContext === "object" ? params.hostContext : params;',
  '    var styles = context.styles && typeof context.styles === "object" ? context.styles : {};',
  '    applyTheme(context.theme, styles.variables);',
  '    publishSize();',
  '  }',
  '  function onDocumentClick(event) {',
  '    var node = event.target;',
  '    if (!node || typeof node.closest !== "function") { return; }',
  '    var link = node.closest("a[href]");',
  '    if (!link) { return; }',
  '    var href = link.getAttribute("href") || "";',
  '    if (!/^https?:/i.test(href)) { return; }',
  '    event.preventDefault();',
  '    post("ui/open-link", { url: href });',
  '  }',
  '  function onDocumentKeydown(event) {',
  '    if (event.key !== "Escape") { return; }',
  '    post("fabrik/notifications/keydown", { key: "Escape" });',
  '  }',
  '  window.addEventListener("message", onHostMessage);',
  '  document.addEventListener("click", onDocumentClick, true);',
  '  document.addEventListener("keydown", onDocumentKeydown, true);',
  '  if (document.readyState === "loading") {',
  '    document.addEventListener("DOMContentLoaded", observe);',
  '  } else {',
  '    observe();',
  '  }',
  '})();',
].join('\n');

function themeStyle(theme: HtmlFrameTheme): string {
  const declarations = Object.entries(theme.variables)
    .map(([name, value]) => `${name}:${value}`)
    .join(';');
  return `<style id="fabrik-theme">:root{color-scheme:${theme.appearance};${declarations}}</style>`;
}

function headBlock(theme: HtmlFrameTheme): string {
  return [
    `<meta http-equiv="Content-Security-Policy" content="${HTML_FRAME_CSP}">`,
    themeStyle(theme),
    `<style id="fabrik-base">${HTML_FRAME_BASE_CSS}</style>`,
    `<script>${HTML_FRAME_BOOTSTRAP}</script>`,
  ].join('');
}

const FULL_DOCUMENT_PATTERN = /^\s*(?:<!doctype\b[^>]*>\s*)*(?:<!--[\s\S]*?-->\s*)*<html\b[^>]*>/iu;

/** Finds the end of an injectable `<head>` between the root tag and body/script/style. */
function injectableHeadEnd(html: string, start: number): number | null {
  let index = start;
  while (index < html.length) {
    const tagStart = html.indexOf('<', index);
    if (tagStart === -1) {
      return null;
    }
    const rest = html.slice(tagStart);
    if (rest.startsWith('<!--')) {
      const commentEnd = html.indexOf('-->', tagStart + 4);
      if (commentEnd === -1) {
        return null;
      }
      index = commentEnd + 3;
      continue;
    }
    if (/^<(?:body|script|style)\b/iu.test(rest)) {
      return null;
    }
    if (/^<code\b/iu.test(rest)) {
      const close = /<\/code\s*>/iu.exec(rest);
      if (close === null) {
        return null;
      }
      index = tagStart + close.index + close[0].length;
      continue;
    }
    const head = /^<head\b[^>]*>/iu.exec(rest);
    if (head !== null) {
      return tagStart + head[0].length;
    }
    index = tagStart + 1;
  }
  return null;
}

/**
 * Builds the framed `srcdoc`. A fragment is wrapped in a fresh themed document;
 * a full document keeps its own markup and gets the theme, CSP and bootstrap in
 * its head so a single `<html>` root survives.
 */
export function buildHtmlFrameDocument(input: {
  readonly html: string;
  readonly theme: HtmlFrameTheme;
}): string {
  const block = headBlock(input.theme);
  const full = FULL_DOCUMENT_PATTERN.exec(input.html);
  if (full !== null) {
    const rootTag = /<html\b[^>]*>$/iu.exec(full[0])?.[0];
    if (rootTag !== undefined) {
      const rootEnd = full.index + full[0].length;
      const headEnd = injectableHeadEnd(input.html, rootEnd);
      if (headEnd !== null) {
        return `${input.html.slice(0, headEnd)}${block}${input.html.slice(headEnd)}`;
      }
      return `${input.html.slice(0, rootEnd)}<head><meta charset="utf-8">${block}</head>${input.html.slice(rootEnd)}`;
    }
  }
  return [
    '<!DOCTYPE html>',
    '<html>',
    '<head>',
    '<meta charset="utf-8">',
    block,
    '</head>',
    `<body>${input.html}</body>`,
    '</html>',
  ].join('');
}
