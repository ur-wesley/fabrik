// Stage SHA-256-pinned rtk binary into gui/bin/ from cli/internal/deps/deps.json.
// Usage: node scripts/fetch-rtk.mjs [--os windows|darwin|linux] [--arch amd64|arm64] [--out gui/bin] [--dry-run] [--force]
import { execFileSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, "..");
const DEPS_PATH = path.join(ROOT, "cli", "internal", "deps", "deps.json");

function normOS(raw) {
  const s = (raw || process.platform).toLowerCase();
  if (s === "win32" || s === "windows") return "windows";
  if (s === "darwin" || s === "macos") return "darwin";
  if (s === "linux") return "linux";
  throw new Error(`Unsupported OS: ${raw}`);
}

function normArch(raw) {
  const s = (raw || process.arch).toLowerCase();
  if (s === "x64" || s === "x86_64" || s === "amd64") return "amd64";
  if (s === "arm64" || s === "aarch64") return "arm64";
  throw new Error(`Unsupported arch: ${raw}`);
}

function parseArgs(argv) {
  const opts = {
    os: normOS(),
    arch: normArch(),
    out: path.join(ROOT, "gui", "bin"),
    dryRun: false,
    force: false,
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "--dry-run") opts.dryRun = true;
    else if (arg === "--force") opts.force = true;
    else if (arg === "--os" && argv[i + 1]) opts.os = normOS(argv[++i]);
    else if (arg === "--arch" && argv[i + 1]) opts.arch = normArch(argv[++i]);
    else if (arg === "--out" && argv[i + 1]) opts.out = path.resolve(argv[++i]);
    else throw new Error(`Unknown or incomplete flag: ${arg}`);
  }
  return opts;
}

function findFileRecursive(dir, targetName) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      const hit = findFileRecursive(full, targetName);
      if (hit) return hit;
    } else if (entry.name.toLowerCase() === targetName.toLowerCase()) {
      return full;
    }
  }
  return null;
}

function existingMatchesVersion(targetPath, wantVersion) {
  if (!fs.existsSync(targetPath)) return false;
  try {
    const out = execFileSync(targetPath, ["--version"], { encoding: "utf8", timeout: 3000 });
    return out.includes(wantVersion);
  } catch {
    return false;
  }
}

async function fetchBuffer(url) {
  const res = await fetch(url, { redirect: "follow" });
  if (!res.ok) {
    throw new Error(`GET ${url}: ${res.status} ${res.statusText}`);
  }
  return Buffer.from(await res.arrayBuffer());
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const deps = JSON.parse(fs.readFileSync(DEPS_PATH, "utf8"));
  const rtk = deps.rtk;
  if (!rtk || !rtk.repo || !rtk.tag || !rtk.assets) {
    throw new Error("cli/internal/deps/deps.json is missing rtk config");
  }
  const key = `${opts.os}_${opts.arch}`;
  if (!rtk.sha256 || !rtk.sha256[key]) {
    throw new Error(`No pinned sha256 for rtk ${key} in cli/internal/deps/deps.json`);
  }
  const asset = rtk.assets[key];
  if (!asset) {
    throw new Error(`No rtk release asset pinned for ${key}`);
  }
  const wantHash = String(rtk.sha256[key]).toLowerCase();
  if (!/^[0-9a-f]{64}$/.test(wantHash)) {
    throw new Error(`Invalid pinned sha256 for rtk ${key}: ${wantHash}`);
  }
  const binName = opts.os === "windows" ? `${rtk.binary}.exe` : rtk.binary;
  const targetPath = path.join(opts.out, binName);
  const baseUrl = `https://github.com/${rtk.repo}/releases/download/${rtk.tag}`;
  const assetUrl = `${baseUrl}/${asset}`;

  if (opts.dryRun) {
    console.log(JSON.stringify({ key, version: rtk.version, assetUrl, sha256: wantHash, targetPath }, null, 2));
    return;
  }

  if (!opts.force && opts.os === normOS() && opts.arch === normArch() && existingMatchesVersion(targetPath, rtk.version)) {
    console.log(`rtk ${rtk.version} already staged at ${targetPath}`);
    return;
  }

  const archiveBuf = await fetchBuffer(assetUrl);
  const gotHash = crypto.createHash("sha256").update(archiveBuf).digest("hex");
  if (gotHash !== wantHash) {
    throw new Error(`SHA-256 mismatch for ${asset}: got ${gotHash}, want ${wantHash}`);
  }

  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "fabrik-rtk-"));
  try {
    const archivePath = path.join(tmpDir, asset);
    const extractDir = path.join(tmpDir, "extract");
    fs.mkdirSync(extractDir, { recursive: true });
    fs.writeFileSync(archivePath, archiveBuf);

    if (asset.endsWith(".zip")) {
      if (process.platform === "win32") {
        execFileSync(
          "powershell.exe",
          ["-NoProfile", "-Command", `Expand-Archive -LiteralPath '${archivePath}' -DestinationPath '${extractDir}' -Force`],
          { stdio: "inherit" },
        );
      } else {
        execFileSync("unzip", ["-q", archivePath, "-d", extractDir], { stdio: "inherit" });
      }
    } else {
      execFileSync("tar", ["-xzf", archivePath, "-C", extractDir], { stdio: "inherit" });
    }

    const extractedBin = findFileRecursive(extractDir, binName);
    if (!extractedBin) {
      throw new Error(`Binary ${binName} not found inside ${asset}`);
    }
    fs.mkdirSync(opts.out, { recursive: true });
    const tmpOut = `${targetPath}.tmp-${process.pid}`;
    fs.copyFileSync(extractedBin, tmpOut);
    if (opts.os !== "windows") {
      fs.chmodSync(tmpOut, 0o755);
    }
    fs.renameSync(tmpOut, targetPath);
    console.log(`Staged rtk ${rtk.version} (${key}) -> ${targetPath}`);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error(`fetch-rtk: ${err.message}`);
  process.exit(1);
});
