// Pack a Vite frontend build directory into a deterministic dist.tar.gz so the
// Go embed (//go:embed all:frontend/dist) stores one compressed archive instead
// of raw JS/CSS/WASM blobs in runtime.rodata. Pure Node built-ins only:
// node:fs, node:path, node:zlib. No external packages.
//
// Usage: node scripts/pack-frontend-dist.mjs [--dir <path>]
//   --dir <path>  directory to pack (default: gui/frontend/dist). Relative paths
//                 resolve against the current working directory (the Taskfile
//                 runs this from gui/frontend with --dir dist).
//
// Behavior:
//   - Writes <dir>/dist.tar.gz as POSIX ustar + gzip(level 9) with deterministic
//     mtime=0, uid/gid=0, fixed modes, and sorted forward-slash relative paths
//     (index.html, assets/..., no leading ./ or /).
//   - Deletes every other file/subdirectory inside <dir> so the Go embed only
//     sees dist.tar.gz.
//   - If dist.tar.gz is already the sole entry in <dir> it exits 0 as a no-op so
//     re-runs are idempotent.
//   - Prints a before/after MiB summary.

import { readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import zlib from "node:zlib";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const DEFAULT_DIR = path.join(ROOT, "gui", "frontend", "dist");
const ARCHIVE_NAME = "dist.tar.gz";
const MIB = 1048576;

function fail(msg) {
  console.error(`pack-frontend-dist: ${msg}`);
  process.exit(1);
}

function parseArgs(argv) {
  let dir = DEFAULT_DIR;
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--dir") {
      const value = argv[i + 1];
      if (!value) fail("--dir requires a path, e.g. --dir dist");
      dir = path.resolve(process.cwd(), value);
      i++;
    } else if (a.startsWith("--dir=")) {
      const value = a.slice("--dir=".length);
      if (!value) fail("--dir requires a path, e.g. --dir=dist");
      dir = path.resolve(process.cwd(), value);
    } else if (a === "--help" || a === "-h") {
      console.log("Usage: node scripts/pack-frontend-dist.mjs [--dir <path>]");
      process.exit(0);
    } else {
      fail(`unknown argument: ${a}`);
    }
  }
  return dir;
}

// Recursively collect entries under `sourceDir`, skipping the existing archive
// at the root. Returns entries sorted by relative forward-slash path so the tar
// output is deterministic.
function collect(sourceDir) {
  const entries = [];
  const walk = (abs, rel) => {
    const dirents = readdirSync(abs, { withFileTypes: true });
    for (const d of dirents) {
      if (rel === "" && d.name === ARCHIVE_NAME) continue;
      const childAbs = path.join(abs, d.name);
      const childRel = rel ? `${rel}/${d.name}` : d.name;
      if (d.isDirectory()) {
        entries.push({ rel: childRel, abs: childAbs, isDir: true, size: 0 });
        walk(childAbs, childRel);
      } else if (d.isFile()) {
        entries.push({ rel: childRel, abs: childAbs, isDir: false, size: statSync(childAbs).size });
      }
    }
  };
  walk(sourceDir, "");
  entries.sort((a, b) => (a.rel < b.rel ? -1 : a.rel > b.rel ? 1 : 0));
  return entries;
}

function octal(value, length) {
  const digits = value.toString(8);
  if (digits.length > length - 1) fail(`value ${value} does not fit in ${length} octal bytes`);
  return `${digits.padStart(length - 1, "0")}\0`;
}

// Split a path into ustar `name` (<=100) and `prefix` (<=155) fields, or fail.
function splitUstar(relPath) {
  if (Buffer.byteLength(relPath) <= 100) return { name: relPath, prefix: "" };
  for (let i = relPath.length - 1; i >= 0; i--) {
    if (relPath[i] !== "/") continue;
    const prefix = relPath.slice(0, i);
    const name = relPath.slice(i + 1);
    if (
      name.length > 0 &&
      Buffer.byteLength(name) <= 100 &&
      Buffer.byteLength(prefix) <= 155
    ) {
      return { name, prefix };
    }
  }
  fail(`path too long for ustar: ${relPath}`);
  return { name: "", prefix: "" };
}

function makeHeader(entry) {
  const header = Buffer.alloc(512, 0);
  const { name, prefix } = splitUstar(entry.isDir ? `${entry.rel}/` : entry.rel);
  const size = entry.isDir ? 0 : entry.size;

  header.write(name, 0, 100, "utf8");
  header.write(octal(entry.isDir ? 0o755 : 0o644, 8), 100, 8, "ascii"); // mode
  header.write(octal(0, 8), 108, 8, "ascii"); // uid
  header.write(octal(0, 8), 116, 8, "ascii"); // gid
  header.write(octal(size, 12), 124, 12, "ascii"); // size
  header.write(octal(0, 12), 136, 12, "ascii"); // mtime = 0 (deterministic)
  header.write("        ", 148, 8, "ascii"); // checksum placeholder
  header.write(entry.isDir ? "5" : "0", 156, 1, "ascii"); // typeflag
  header.write("ustar\0", 257, 6, "ascii"); // magic
  header.write("00", 263, 2, "ascii"); // version
  header.write(prefix, 345, 155, "utf8"); // prefix

  let sum = 0;
  for (let i = 0; i < 512; i++) sum += header[i];
  header.write(`${sum.toString(8).padStart(6, "0")}\0 `, 148, 8, "ascii");
  return header;
}

function buildTar(entries) {
  const chunks = [];
  for (const entry of entries) {
    chunks.push(makeHeader(entry));
    if (!entry.isDir) {
      const data = readFileSync(entry.abs);
      chunks.push(data);
      const pad = (512 - (data.length % 512)) % 512;
      if (pad > 0) chunks.push(Buffer.alloc(pad, 0));
    }
  }
  chunks.push(Buffer.alloc(1024, 0)); // two zero blocks terminate the archive
  return Buffer.concat(chunks);
}

function topLevelEntries(dir) {
  return readdirSync(dir).sort();
}

function main() {
  const dir = parseArgs(process.argv.slice(2));
  const displayDir = path.relative(process.cwd(), dir).replace(/\\/g, "/") || ".";

  try {
    if (!statSync(dir).isDirectory()) fail(`${displayDir} is not a directory`);
  } catch (err) {
    if (err && err.code === "ENOENT") fail(`${displayDir} does not exist`);
    throw err;
  }

  const top = topLevelEntries(dir);
  if (top.length === 1 && top[0] === ARCHIVE_NAME) {
    console.log(`pack-frontend-dist: ${displayDir} already contains only ${ARCHIVE_NAME} — nothing to do`);
    return;
  }

  const entries = collect(dir);
  if (entries.length === 0) {
    fail(`no files to pack in ${displayDir} (and no ${ARCHIVE_NAME})`);
  }

  const beforeBytes = entries.reduce((sum, e) => sum + e.size, 0);
  const fileCount = entries.reduce((n, e) => (e.isDir ? n : n + 1), 0);
  console.log(
    `pack-frontend-dist: ${displayDir} ${(beforeBytes / MIB).toFixed(2)} MiB across ${fileCount} files`,
  );

  const tar = buildTar(entries);
  const gz = zlib.gzipSync(tar, { level: 9 });
  const archivePath = path.join(dir, ARCHIVE_NAME);
  writeFileSync(archivePath, gz);

  // Keep only the archive so //go:embed all:frontend/dist embeds just this file.
  for (const name of topLevelEntries(dir)) {
    if (name === ARCHIVE_NAME) continue;
    rmSync(path.join(dir, name), { recursive: true, force: true });
  }

  console.log(
    `pack-frontend-dist: wrote ${displayDir}/${ARCHIVE_NAME} ${(gz.length / MIB).toFixed(2)} MiB ` +
      `(tar ${(tar.length / MIB).toFixed(2)} MiB, gzip level 9)`,
  );
}

main();
