// Keep versions in sync: root package.json is the source of truth.
// Release flow is bumpp (`bun x bumpp`, `bun release`, or `mise run release`):
// bumpp bumps root package.json, then bump.config.ts runs this script WITHOUT
// flags to propagate the new version into cli/package.json,
// cli/internal/version/package.json, gui/frontend/package.json, gui/build/*
// metadata, and all npm platform packages. `--set X.Y.Z` below is the manual
// equivalent for scripting; CI gates with `--check`.
// Usage: node scripts/sync-versions.mjs [--check] [--set X.Y.Z] [--print-version]
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const rootPkgPath = path.join(ROOT, "package.json");
const cliPkgPath = path.join(ROOT, "cli", "package.json");
const cliEmbeddedPkgPath = path.join(ROOT, "cli", "internal", "version", "package.json");
const guiFrontendPkgPath = path.join(ROOT, "gui", "frontend", "package.json");
const guiConfigYmlPath = path.join(ROOT, "gui", "build", "config.yml");
const guiWindowsInfoPath = path.join(ROOT, "gui", "build", "windows", "info.json");
const guiWindowsManifestPath = path.join(ROOT, "gui", "build", "windows", "wails.exe.manifest");
const guiDarwinPlistPath = path.join(ROOT, "gui", "build", "darwin", "Info.plist");
const guiDarwinDevPlistPath = path.join(ROOT, "gui", "build", "darwin", "Info.dev.plist");
const guiLinuxNfpmPath = path.join(ROOT, "gui", "build", "linux", "nfpm", "nfpm.yaml");
const npmDir = path.join(ROOT, "npm");

const PLATFORMS = [
  "fabrik-win32-x64",
  "fabrik-linux-x64",
  "fabrik-linux-arm64",
  "fabrik-darwin-arm64",
];

function readJson(p) {
  return JSON.parse(fs.readFileSync(p, "utf8"));
}

function deepEqual(a, b) {
  if (a === b) return true;
  if (typeof a !== "object" || typeof b !== "object" || !a || !b) return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const keysA = Object.keys(a);
  const keysB = Object.keys(b);
  if (keysA.length !== keysB.length) return false;
  return keysA.every((k) => Object.prototype.hasOwnProperty.call(b, k) && deepEqual(a[k], b[k]));
}

function writeJson(p, obj) {
  fs.writeFileSync(p, JSON.stringify(obj, null, 2) + "\n");
}

function main() {
  const args = process.argv.slice(2);
  const check = args.includes("--check");
  const printVersion = args.includes("--print-version");
  const setIdx = args.indexOf("--set");
  const setVersion = setIdx !== -1 ? args[setIdx + 1] : null;
  if (setIdx !== -1 && !setVersion) {
    console.error("sync-versions: --set requires a version, e.g. --set 1.2.3");
    process.exit(1);
  }

  const rootPkg = readJson(rootPkgPath);
  const sourceVersion = setVersion || rootPkg.version;
  if (printVersion) {
    console.log(sourceVersion);
    return;
  }
  if (!/^\d+\.\d+\.\d+(-.+)?$/.test(sourceVersion)) {
    console.error(`sync-versions: invalid version ${sourceVersion}`);
    process.exit(1);
  }

  const problems = [];
  const updates = [];

  function ensureVersion(label, pkg) {
    if (pkg.version !== sourceVersion) {
      problems.push(`${label}: ${pkg.version} != ${sourceVersion}`);
      pkg.version = sourceVersion;
      updates.push(label);
    }
  }

  if (rootPkg.version !== sourceVersion) {
    problems.push(`root: ${rootPkg.version} != ${sourceVersion}`);
    rootPkg.version = sourceVersion;
    updates.push("root");
  }

  rootPkg.optionalDependencies = rootPkg.optionalDependencies || {};
  for (const plat of PLATFORMS) {
    const key = `@ur-wesley/${plat}`;
    if (rootPkg.optionalDependencies[key] !== sourceVersion) {
      problems.push(`root optionalDependencies[${key}]: ${rootPkg.optionalDependencies[key]} != ${sourceVersion}`);
      rootPkg.optionalDependencies[key] = sourceVersion;
      updates.push(`root optionalDependencies[${key}]`);
    }
  }
  const LIFECYCLE_FIELDS = ["postinstall", "install", "preinstall", "preprepare"];
  for (const field of LIFECYCLE_FIELDS) {
    if (rootPkg.scripts && rootPkg.scripts[field]) {
      problems.push(`root scripts.${field} must not exist (no postinstall allowed)`);
    }
  }
  if (!rootPkg.publishConfig || rootPkg.publishConfig.access !== "public") {
    problems.push(`root: publishConfig.access must be "public"`);
    rootPkg.publishConfig = { access: "public" };
    updates.push("root publishConfig");
  }

  const cliPkg = readJson(cliPkgPath);
  ensureVersion("cli/package.json", cliPkg);

  const cliEmbeddedPkg = readJson(cliEmbeddedPkgPath);
  ensureVersion("cli/internal/version/package.json", cliEmbeddedPkg);

  const guiFrontendPkg = readJson(guiFrontendPkgPath);
  ensureVersion("gui/frontend/package.json", guiFrontendPkg);

  const textWrites = new Map();
  function syncRegex(label, filePath, re, buildLine) {
    const raw = textWrites.get(filePath) ?? fs.readFileSync(filePath, "utf8");
    const m = raw.match(re);
    if (!m) {
      problems.push(`${label}: expected version pattern not found`);
      return;
    }
    if (m[2] !== sourceVersion) {
      problems.push(`${label}: ${m[2]} != ${sourceVersion}`);
      const next = raw.replace(re, (_, prefix, _ver, suffix) => buildLine(prefix, sourceVersion, suffix));
      textWrites.set(filePath, next);
      updates.push(label);
    }
  }

  syncRegex("gui/build/config.yml", guiConfigYmlPath, /^(\s*version:\s*")([^"]+)(")/m, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/linux/nfpm/nfpm.yaml", guiLinuxNfpmPath, /^(version:\s*")([^"]+)(")/m, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/windows/wails.exe.manifest", guiWindowsManifestPath, /(name="io\.fabrik\.gui"\s+version=")([^"]+)(")/, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/darwin/Info.plist (CFBundleShortVersionString)", guiDarwinPlistPath, /(<key>CFBundleShortVersionString<\/key>\s*<string>)([^<]+)(<\/string>)/, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/darwin/Info.plist (CFBundleVersion)", guiDarwinPlistPath, /(<key>CFBundleVersion<\/key>\s*<string>)([^<]+)(<\/string>)/, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/darwin/Info.dev.plist (CFBundleShortVersionString)", guiDarwinDevPlistPath, /(<key>CFBundleShortVersionString<\/key>\s*<string>)([^<]+)(<\/string>)/, (p, v, s) => `${p}${v}${s}`);
  syncRegex("gui/build/darwin/Info.dev.plist (CFBundleVersion)", guiDarwinDevPlistPath, /(<key>CFBundleVersion<\/key>\s*<string>)([^<]+)(<\/string>)/, (p, v, s) => `${p}${v}${s}`);

  const guiWindowsInfo = readJson(guiWindowsInfoPath);
  let guiWindowsInfoDirty = false;
  if (guiWindowsInfo.fixed?.file_version !== sourceVersion) {
    problems.push(`gui/build/windows/info.json (fixed.file_version): ${guiWindowsInfo.fixed?.file_version} != ${sourceVersion}`);
    guiWindowsInfo.fixed = guiWindowsInfo.fixed || {};
    guiWindowsInfo.fixed.file_version = sourceVersion;
    guiWindowsInfoDirty = true;
  }
  if (guiWindowsInfo.fixed?.product_version !== sourceVersion) {
    problems.push(`gui/build/windows/info.json (fixed.product_version): ${guiWindowsInfo.fixed?.product_version} != ${sourceVersion}`);
    guiWindowsInfo.fixed = guiWindowsInfo.fixed || {};
    guiWindowsInfo.fixed.product_version = sourceVersion;
    guiWindowsInfoDirty = true;
  }
  if (guiWindowsInfo.info?.["0409"]?.FileVersion !== sourceVersion) {
    problems.push(`gui/build/windows/info.json (0409.FileVersion): ${guiWindowsInfo.info?.["0409"]?.FileVersion} != ${sourceVersion}`);
    guiWindowsInfo.info = guiWindowsInfo.info || {};
    guiWindowsInfo.info["0409"] = guiWindowsInfo.info["0409"] || {};
    guiWindowsInfo.info["0409"].FileVersion = sourceVersion;
    guiWindowsInfoDirty = true;
  }
  if (guiWindowsInfo.info?.["0409"]?.ProductVersion !== sourceVersion) {
    problems.push(`gui/build/windows/info.json (0409.ProductVersion): ${guiWindowsInfo.info?.["0409"]?.ProductVersion} != ${sourceVersion}`);
    guiWindowsInfo.info = guiWindowsInfo.info || {};
    guiWindowsInfo.info["0409"] = guiWindowsInfo.info["0409"] || {};
    guiWindowsInfo.info["0409"].ProductVersion = sourceVersion;
    guiWindowsInfoDirty = true;
  }
  if (guiWindowsInfoDirty) {
    updates.push("gui/build/windows/info.json");
  }

  const platPkgs = PLATFORMS.map((plat) => {
    const p = path.join(npmDir, plat, "package.json");
    return { label: `npm/${plat}/package.json`, path: p, pkg: readJson(p) };
  });
  for (const { label, pkg } of platPkgs) ensureVersion(label, pkg);
  for (const { label, pkg } of platPkgs) {
    for (const field of LIFECYCLE_FIELDS) {
      if (pkg.scripts && pkg.scripts[field]) {
        problems.push(`${label}: scripts.${field} must not exist (no lifecycle on platform pkgs)`);
        delete pkg.scripts[field];
        updates.push(`${label} scripts.${field}`);
      }
    }
    if (pkg.private) {
      problems.push(`${label}: private must not be set (platform pkgs are published)`);
      delete pkg.private;
      updates.push(`${label} private`);
    }
    if (!pkg.publishConfig || pkg.publishConfig.access !== "public") {
      problems.push(`${label}: publishConfig.access must be "public"`);
      pkg.publishConfig = { access: "public" };
      updates.push(`${label} publishConfig`);
    }
  }

  const expectedRepo = "https://github.com/ur-wesley/fabrik";
  function ensureRepo(label, pkg) {
    const url = pkg.repository && pkg.repository.url;
    if (url !== expectedRepo) {
      problems.push(`${label}: repository.url is ${JSON.stringify(url)} != ${JSON.stringify(expectedRepo)} (required for npm provenance)`);
      pkg.repository = { type: "git", url: expectedRepo };
      updates.push(label + " repository");
    }
  }
  ensureRepo("root package.json", rootPkg);
  for (const { label, pkg } of platPkgs) ensureRepo(label, pkg);

  // Drift guard: cli/internal/deps/deps.json (embedded, ships) is the source of truth.
  // A legacy install/deps.json copy, if present, must be deep-equal to it.
  const embeddedDepsPath = path.join(ROOT, "cli", "internal", "deps", "deps.json");
  const legacyDepsPath = path.join(ROOT, "install", "deps.json");
  if (fs.existsSync(legacyDepsPath)) {
    const embeddedDeps = readJson(embeddedDepsPath);
    const legacyDeps = readJson(legacyDepsPath);
    if (!deepEqual(legacyDeps, embeddedDeps)) {
      problems.push("install/deps.json drifted from cli/internal/deps/deps.json");
    }
  }

  if (check) {
    if (problems.length) {
      console.error("version mismatch:\n  - " + problems.join("\n  - "));
      console.error("\nRun: node scripts/sync-versions.mjs  (or npm run versions:sync)");
      process.exit(1);
    }
    console.log(`versions OK (${sourceVersion})`);
    return;
  }

  writeJson(rootPkgPath, rootPkg);
  writeJson(cliPkgPath, cliPkg);
  writeJson(cliEmbeddedPkgPath, cliEmbeddedPkg);
  writeJson(guiFrontendPkgPath, guiFrontendPkg);
  if (guiWindowsInfoDirty) {
    fs.writeFileSync(guiWindowsInfoPath, JSON.stringify(guiWindowsInfo, null, "\t"));
  }
  for (const [p, content] of textWrites) {
    fs.writeFileSync(p, content);
  }
  for (const { path: p, pkg } of platPkgs) writeJson(p, pkg);
  console.log(updates.length ? `synced to ${sourceVersion}: ${updates.join(", ")}` : `already in sync (${sourceVersion})`);
}

main();
