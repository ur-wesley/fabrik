#!/usr/bin/env node
// Generates an ed25519 key pair for signing GUI update manifests and, optionally,
// wires it up: saves the private key outside the repo, appends the public key to
// gui/internal/appupdate/update-pubkeys.txt, and stores the private key as the
// GitHub Actions secret FABRIK_UPDATE_SIGNING_KEY (via `gh`, piped on stdin).
//
// Usage:
//   node scripts/gen-update-key.mjs                       # print both keys (no files written)
//   node scripts/gen-update-key.mjs --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret
//
// Options:
//   --out <path>      write the private key (PKCS8 PEM) to <path>; must be outside the repo
//   --force           allow --out to overwrite an existing file
//   --write-pubkey    append the public key to update-pubkeys.txt (skips duplicates)
//   --gh-secret       run `gh secret set FABRIK_UPDATE_SIGNING_KEY` with the private key on stdin
//   --env <name>      with --gh-secret: set it as a secret of that GitHub environment
//   --pubkeys <path>  override the public key file (default gui/internal/appupdate/update-pubkeys.txt)
//
// Rotation: run again with --write-pubkey. The new key is appended, so the old key
// stays trusted until you remove it one release later.
import { spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

export const SECRET_NAME = "FABRIK_UPDATE_SIGNING_KEY";
export const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const DEFAULT_PUBKEYS = path.join(REPO_ROOT, "gui", "internal", "appupdate", "update-pubkeys.txt");

/** Generates a key pair. Returns the private key as PKCS8 PEM and the raw public key as base64. */
export function generateKeyPair() {
  const { publicKey, privateKey } = crypto.generateKeyPairSync("ed25519");
  const privatePem = privateKey.export({ type: "pkcs8", format: "pem" });
  // SPKI DER for ed25519 is a 12-byte prefix followed by the raw 32-byte key.
  const spkiDer = publicKey.export({ type: "spki", format: "der" });
  const publicB64 = spkiDer.subarray(spkiDer.length - 32).toString("base64");
  return { privatePem, publicB64 };
}

/** Expands a leading ~ and resolves to an absolute path. */
export function resolveUserPath(p) {
  if (p === "~" || p.startsWith("~/") || p.startsWith("~\\")) {
    return path.resolve(os.homedir(), p.slice(2));
  }
  return path.resolve(p);
}

/** Reports whether target is root itself or inside it (case-insensitive on Windows). */
export function isInside(root, target) {
  const norm = (p) => (process.platform === "win32" ? p.toLowerCase() : p);
  const rel = path.relative(norm(path.resolve(root)), norm(path.resolve(target)));
  return rel === "" || (!rel.startsWith("..") && !path.isAbsolute(rel));
}

/** Writes the private key to outPath. Refuses paths inside the repo and existing files unless force. */
export function writePrivateKey(outPath, privatePem, { force = false, repoRoot = REPO_ROOT } = {}) {
  const target = resolveUserPath(outPath);
  if (isInside(repoRoot, target)) {
    throw new Error(`refusing to write the private key inside the repo: ${target}`);
  }
  fs.mkdirSync(path.dirname(target), { recursive: true });
  // "wx" fails if the file exists; mode 0600 is honored on unix (Windows ignores it).
  fs.writeFileSync(target, privatePem, { mode: 0o600, flag: force ? "w" : "wx" });
  return target;
}

/** Appends publicB64 to the pubkeys file unless already present. Returns true if it was added. */
export function appendPublicKey(pubkeysPath, publicB64) {
  const existing = fs.existsSync(pubkeysPath) ? fs.readFileSync(pubkeysPath, "utf8") : "";
  const keys = existing
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith("#"));
  if (keys.includes(publicB64)) return false;
  const sep = existing === "" || existing.endsWith("\n") ? "" : "\n";
  fs.writeFileSync(pubkeysPath, `${existing}${sep}${publicB64}\n`);
  return true;
}

/** Stores the private key as a GitHub secret. The value goes over stdin, never argv. */
export function setGitHubSecret(privatePem, { env, run = spawnSync } = {}) {
  const args = ["secret", "set", SECRET_NAME];
  if (env) args.push("--env", env);
  const res = run("gh", args, { input: privatePem, stdio: ["pipe", "inherit", "inherit"], cwd: REPO_ROOT });
  if (res.error) throw new Error(`could not run gh: ${res.error.message}`);
  if (res.status !== 0) throw new Error(`gh secret set exited with code ${res.status}`);
}

export function parseArgs(argv) {
  const opts = { out: "", force: false, writePubkey: false, ghSecret: false, env: "", pubkeys: DEFAULT_PUBKEYS };
  const needValue = (flag, i) => {
    const v = argv[i + 1];
    if (!v || v.startsWith("--")) throw new Error(`${flag} needs a value`);
    return v;
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    switch (a) {
      case "--out": opts.out = needValue(a, i++); break;
      case "--force": opts.force = true; break;
      case "--write-pubkey": opts.writePubkey = true; break;
      case "--gh-secret": opts.ghSecret = true; break;
      case "--env": opts.env = needValue(a, i++); break;
      case "--pubkeys": opts.pubkeys = resolveUserPath(needValue(a, i++)); break;
      case "-h":
      case "--help": opts.help = true; break;
      default: throw new Error(`unknown option: ${a}`);
    }
  }
  if (opts.env && !opts.ghSecret) throw new Error("--env only makes sense with --gh-secret");
  return opts;
}

function main() {
  let opts;
  try {
    opts = parseArgs(process.argv.slice(2));
  } catch (err) {
    console.error(`error: ${err.message}\nRun with --help for usage.`);
    process.exit(2);
  }
  if (opts.help) {
    const src = fs.readFileSync(fileURLToPath(import.meta.url), "utf8");
    console.log(src.split("\n").slice(1, 20).map((l) => l.replace(/^\/\/ ?/, "")).join("\n"));
    return;
  }

  const { privatePem, publicB64 } = generateKeyPair();
  const printOnly = !opts.out && !opts.writePubkey && !opts.ghSecret;

  try {
    // Persist the private key first: if a later step fails, the key is not lost.
    if (opts.out) {
      const p = writePrivateKey(opts.out, privatePem, { force: opts.force });
      console.log(`Private key written to ${p}. Back it up offline; losing it stops auto-updates.`);
    }
    if (opts.ghSecret) {
      setGitHubSecret(privatePem, { env: opts.env });
      console.log(`GitHub secret ${SECRET_NAME} set${opts.env ? ` in environment "${opts.env}"` : ""}.`);
    }
    if (opts.writePubkey) {
      const added = appendPublicKey(opts.pubkeys, publicB64);
      console.log(`Public key ${added ? "appended to" : "already in"} ${path.relative(REPO_ROOT, opts.pubkeys)}. Commit that file.`);
    }
  } catch (err) {
    console.error(`error: ${err.message}`);
    if (!opts.out) {
      // Without --out the key exists only in memory; print it so it is not lost.
      console.error("The private key was not saved anywhere. Here it is so you can store it now:\n");
      console.error(privatePem);
    }
    process.exit(1);
  }

  if (opts.ghSecret && !opts.out) {
    console.log("Note: no --out given, so the only copy of the private key is the GitHub secret (write-only).");
    console.log("If you need an offline backup, rerun with --out and rotate.");
  }
  if (printOnly) {
    process.stdout.write(`# Private key (PKCS8 PEM): GitHub secret ${SECRET_NAME}. Never commit it; back it up offline.
${privatePem}
# Public key (raw ed25519, base64): append to gui/internal/appupdate/update-pubkeys.txt
${publicB64}

# Tip: node scripts/gen-update-key.mjs --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret
`);
  } else if (!opts.writePubkey) {
    console.log(`Public key (append to update-pubkeys.txt): ${publicB64}`);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
