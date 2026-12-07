// Builds, signs and verifies the GUI update manifest published with each release.
//
// Build (release CI):
//   FABRIK_UPDATE_SIGNING_KEY="$(cat key.pem)" \
//     node scripts/make-update-manifest.mjs --version 3.3.0 --dist dist [--repo ur-wesley/fabrik]
//   Writes dist/gui-update.json and dist/gui-update.json.sig (base64 ed25519 signature).
//
// Verify (release CI, or locally against a downloaded release):
//   node scripts/make-update-manifest.mjs --verify --dist dist [--pubkeys gui/internal/appupdate/update-pubkeys.txt]
//   Checks the signature against any key in the pubkeys file, then checks every
//   asset hash and size in the manifest against the files in dist.
//
// Exit codes: 0 success, 1 failure (fail closed), 2 usage error.
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const MANIFEST_NAME = "gui-update.json";
const SIGNATURE_NAME = "gui-update.json.sig";
const SIGNING_KEY_ENV = "FABRIK_UPDATE_SIGNING_KEY";
const DEFAULT_REPO = "ur-wesley/fabrik";
const DEFAULT_PUBKEYS = path.join(ROOT, "gui", "internal", "appupdate", "update-pubkeys.txt");

// Every asset the manifest must describe. Keep in sync with .github/workflows/release.yml.
export const ASSET_SPEC = {
  platforms: {
    "windows-amd64": { asset: "fabrik-gui-windows-amd64-installer.exe", kind: "nsis" },
    "darwin-arm64": { asset: "fabrik-gui-darwin-arm64.app.tar.gz", kind: "app-tar" },
    "linux-amd64": { asset: "fabrik-gui-linux-amd64.AppImage", kind: "appimage" },
  },
  cli: {
    "windows-amd64": { asset: "fabrik-windows-amd64.exe" },
    "linux-amd64": { asset: "fabrik-linux-amd64" },
    "linux-arm64": { asset: "fabrik-linux-arm64" },
    "darwin-arm64": { asset: "fabrik-darwin-arm64" },
  },
};

// DER prefix of an SPKI structure holding an ed25519 public key (followed by 32 raw bytes).
const ED25519_SPKI_PREFIX = Buffer.from("302a300506032b6570032100", "hex");

export class UsageError extends Error {}

export function normalizeVersion(version) {
  const v = String(version ?? "").trim().replace(/^v/, "");
  if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(v)) {
    throw new Error(`invalid version "${version}": expected X.Y.Z (a leading "v" is allowed)`);
  }
  return v;
}

function hashFile(filePath) {
  const hash = crypto.createHash("sha256");
  const fd = fs.openSync(filePath, "r");
  try {
    const buf = Buffer.allocUnsafe(1 << 20);
    let size = 0;
    let n;
    while ((n = fs.readSync(fd, buf, 0, buf.length, null)) > 0) {
      hash.update(buf.subarray(0, n));
      size += n;
    }
    return { sha256: hash.digest("hex"), size };
  } finally {
    fs.closeSync(fd);
  }
}

function assetPath(distDir, asset) {
  return path.join(distDir, asset);
}

function missingAssets(distDir) {
  const missing = [];
  for (const spec of [...Object.values(ASSET_SPEC.platforms), ...Object.values(ASSET_SPEC.cli)]) {
    const p = assetPath(distDir, spec.asset);
    if (!fs.existsSync(p) || !fs.statSync(p).isFile()) missing.push(spec.asset);
  }
  return missing;
}

// Builds the manifest object for the assets in distDir. Throws if any expected asset is absent.
export function buildManifest({ version, repo = DEFAULT_REPO, distDir, pubDate } = {}) {
  if (!distDir) throw new Error("distDir is required");
  const v = normalizeVersion(version);
  const missing = missingAssets(distDir);
  if (missing.length > 0) {
    throw new Error(`missing release assets in ${distDir}: ${missing.join(", ")}`);
  }

  const manifest = {
    version: v,
    pub_date: (pubDate ?? new Date()).toISOString().replace(/\.\d{3}Z$/, "Z"),
    notes_url: `https://github.com/${repo}/releases/tag/v${v}`,
    platforms: {},
    cli: {},
  };
  for (const [key, spec] of Object.entries(ASSET_SPEC.platforms)) {
    const { sha256, size } = hashFile(assetPath(distDir, spec.asset));
    manifest.platforms[key] = { asset: spec.asset, sha256, size, kind: spec.kind };
  }
  for (const [key, spec] of Object.entries(ASSET_SPEC.cli)) {
    const { sha256, size } = hashFile(assetPath(distDir, spec.asset));
    manifest.cli[key] = { asset: spec.asset, sha256, size };
  }
  return manifest;
}

// The exact bytes that get written to disk and signed.
export function serializeManifest(manifest) {
  return Buffer.from(`${JSON.stringify(manifest, null, 2)}\n`, "utf8");
}

// Parses an ed25519 PKCS8 PEM private key. Rejects any other key type.
export function loadSigningKey(pem) {
  if (!pem || !String(pem).trim()) {
    throw new Error(`${SIGNING_KEY_ENV} is missing or empty; cannot sign the update manifest`);
  }
  let key;
  try {
    key = crypto.createPrivateKey({ key: pem, format: "pem" });
  } catch (err) {
    throw new Error(`${SIGNING_KEY_ENV} is not a valid PEM private key: ${err.message}`);
  }
  if (key.asymmetricKeyType !== "ed25519") {
    throw new Error(`${SIGNING_KEY_ENV} must be an ed25519 key, got ${key.asymmetricKeyType}`);
  }
  return key;
}

// Returns the base64 raw ed25519 signature over the manifest bytes.
export function signManifest(manifestBytes, privateKey) {
  return crypto.sign(null, manifestBytes, privateKey).toString("base64");
}

// Parses the pubkeys file: "#" comments, blank lines skipped, one base64 raw ed25519 key per line.
// Returns the base64 key strings. Throws on a malformed key.
export function parsePubkeys(text) {
  const keys = [];
  text.split(/\r?\n/).forEach((raw, idx) => {
    const line = raw.trim();
    if (line === "" || line.startsWith("#")) return;
    const bytes = Buffer.from(line, "base64");
    if (bytes.length !== 32 || bytes.toString("base64") !== line) {
      throw new Error(`pubkeys line ${idx + 1} is not a base64 raw ed25519 public key`);
    }
    keys.push(line);
  });
  return keys;
}

export function publicKeyFromRaw(base64Key) {
  return crypto.createPublicKey({
    key: Buffer.concat([ED25519_SPKI_PREFIX, Buffer.from(base64Key, "base64")]),
    format: "der",
    type: "spki",
  });
}

// Verifies the manifest + signature in distDir against the trusted keys, then checks every
// asset in the manifest against the files in distDir. Returns the parsed manifest, or throws.
export function verifyManifest({ distDir, pubkeysText }) {
  if (!distDir) throw new Error("distDir is required");
  const keys = parsePubkeys(pubkeysText ?? "");
  if (keys.length === 0) {
    throw new Error("no public keys found in the pubkeys file; refusing to verify");
  }

  const manifestBytes = fs.readFileSync(path.join(distDir, MANIFEST_NAME));
  const sigText = fs.readFileSync(path.join(distDir, SIGNATURE_NAME), "utf8").trim();
  const sig = Buffer.from(sigText, "base64");
  const signedBy = keys.some((k) => crypto.verify(null, manifestBytes, publicKeyFromRaw(k), sig));
  if (!signedBy) {
    throw new Error("manifest signature does not verify against any trusted public key");
  }

  let manifest;
  try {
    manifest = JSON.parse(manifestBytes.toString("utf8"));
  } catch (err) {
    throw new Error(`${MANIFEST_NAME} is not valid JSON: ${err.message}`);
  }

  const problems = [];
  const checkEntry = (section, key, spec, entry) => {
    const where = `${section}.${key}`;
    if (!entry || typeof entry !== "object") {
      problems.push(`${where}: missing from manifest`);
      return;
    }
    if (entry.asset !== spec.asset) {
      problems.push(`${where}: asset is "${entry.asset}", expected "${spec.asset}"`);
    }
    if (spec.kind !== undefined && entry.kind !== spec.kind) {
      problems.push(`${where}: kind is "${entry.kind}", expected "${spec.kind}"`);
    }
    const p = assetPath(distDir, spec.asset);
    if (!fs.existsSync(p) || !fs.statSync(p).isFile()) {
      problems.push(`${where}: asset ${spec.asset} missing from dist`);
      return;
    }
    const { sha256, size } = hashFile(p);
    if (entry.sha256 !== sha256) problems.push(`${where}: sha256 mismatch for ${spec.asset}`);
    if (entry.size !== size) problems.push(`${where}: size mismatch for ${spec.asset}`);
  };
  for (const [key, spec] of Object.entries(ASSET_SPEC.platforms)) {
    checkEntry("platforms", key, spec, manifest.platforms?.[key]);
  }
  for (const [key, spec] of Object.entries(ASSET_SPEC.cli)) {
    checkEntry("cli", key, spec, manifest.cli?.[key]);
  }
  if (problems.length > 0) {
    throw new Error(`manifest does not match dist: ${problems.join("; ")}`);
  }
  return manifest;
}

const USAGE = `usage:
  node scripts/make-update-manifest.mjs --version X.Y.Z --dist DIR [--repo owner/name]
  node scripts/make-update-manifest.mjs --verify --dist DIR [--pubkeys FILE]`;

export function parseArgs(argv) {
  const opts = { verify: false, version: undefined, dist: undefined, repo: DEFAULT_REPO, pubkeys: undefined };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    const value = () => {
      const v = argv[++i];
      if (v === undefined || v.startsWith("--")) throw new UsageError(`${arg} requires a value`);
      return v;
    };
    switch (arg) {
      case "--verify":
        opts.verify = true;
        break;
      case "--version":
        opts.version = value();
        break;
      case "--dist":
        opts.dist = value();
        break;
      case "--repo":
        opts.repo = value();
        break;
      case "--pubkeys":
        opts.pubkeys = value();
        break;
      default:
        throw new UsageError(`unknown argument: ${arg}`);
    }
  }
  if (!opts.dist) throw new UsageError("--dist is required");
  if (!opts.verify && !opts.version) throw new UsageError("--version is required to build a manifest");
  if (!/^[\w.-]+\/[\w.-]+$/.test(opts.repo)) throw new UsageError(`invalid --repo "${opts.repo}"`);
  return opts;
}

function run(argv) {
  const opts = parseArgs(argv);
  const distDir = path.resolve(opts.dist);

  if (opts.verify) {
    const pubkeysPath = path.resolve(opts.pubkeys ?? DEFAULT_PUBKEYS);
    const pubkeysText = fs.readFileSync(pubkeysPath, "utf8");
    const manifest = verifyManifest({ distDir, pubkeysText });
    const count = Object.keys(manifest.platforms).length + Object.keys(manifest.cli).length;
    console.log(`verified ${MANIFEST_NAME} v${manifest.version}: signature ok, ${count} assets match ${distDir}`);
    return;
  }

  const manifest = buildManifest({ version: opts.version, repo: opts.repo, distDir });
  const privateKey = loadSigningKey(process.env[SIGNING_KEY_ENV]);
  const bytes = serializeManifest(manifest);
  const signature = signManifest(bytes, privateKey);
  fs.writeFileSync(path.join(distDir, MANIFEST_NAME), bytes);
  fs.writeFileSync(path.join(distDir, SIGNATURE_NAME), signature);
  console.log(`wrote ${MANIFEST_NAME} and ${SIGNATURE_NAME} for v${manifest.version} in ${distDir}`);
}

const isEntryPoint = process.argv[1] !== undefined &&
  import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;

if (isEntryPoint) {
  try {
    run(process.argv.slice(2));
  } catch (err) {
    if (err instanceof UsageError) {
      console.error(`error: ${err.message}\n${USAGE}`);
      process.exitCode = 2;
    } else {
      console.error(`error: ${err.message}`);
      process.exitCode = 1;
    }
  }
}
