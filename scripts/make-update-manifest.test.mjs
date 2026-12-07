// Run with: node --test scripts/make-update-manifest.test.mjs
// Keys and dist fixtures are generated per test in the OS temp dir and removed afterwards.
import { test, beforeEach, afterEach } from "node:test";
import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import {
  ASSET_SPEC,
  buildManifest,
  loadSigningKey,
  parsePubkeys,
  serializeManifest,
  signManifest,
  verifyManifest,
} from "./make-update-manifest.mjs";

const VERSION = "3.3.0";
const ALL_ASSETS = [
  ...Object.values(ASSET_SPEC.platforms).map((s) => s.asset),
  ...Object.values(ASSET_SPEC.cli).map((s) => s.asset),
];

let tmp;
let distDir;
let privateKey;
let pubkeysText;

function rawPublicKeyBase64(publicKey) {
  const der = publicKey.export({ type: "spki", format: "der" });
  return der.subarray(der.length - 32).toString("base64");
}

// Builds a signed manifest in distDir the same way the CLI does.
function buildAndSign(dir = distDir, key = privateKey) {
  const manifest = buildManifest({ version: VERSION, distDir: dir, pubDate: new Date("2026-12-10T12:00:00Z") });
  const bytes = serializeManifest(manifest);
  fs.writeFileSync(path.join(dir, "gui-update.json"), bytes);
  fs.writeFileSync(path.join(dir, "gui-update.json.sig"), signManifest(bytes, key));
  return manifest;
}

beforeEach(() => {
  tmp = fs.mkdtempSync(path.join(os.tmpdir(), "fabrik-update-test-"));
  distDir = path.join(tmp, "dist");
  fs.mkdirSync(distDir);
  for (const asset of ALL_ASSETS) {
    fs.writeFileSync(path.join(distDir, asset), `dummy payload for ${asset}\n`);
  }
  const pair = crypto.generateKeyPairSync("ed25519");
  privateKey = pair.privateKey;
  pubkeysText = `# test key\n${rawPublicKeyBase64(pair.publicKey)}\n`;
});

afterEach(() => {
  fs.rmSync(tmp, { recursive: true, force: true });
});

test("build, sign and verify pass for a complete dist", () => {
  const manifest = buildAndSign();
  assert.equal(manifest.version, VERSION);
  assert.equal(manifest.notes_url, "https://github.com/ur-wesley/fabrik/releases/tag/v3.3.0");
  assert.equal(manifest.pub_date, "2026-12-10T12:00:00Z");
  assert.equal(manifest.platforms["windows-amd64"].kind, "nsis");

  const verified = verifyManifest({ distDir, pubkeysText });
  assert.deepEqual(verified, manifest);
});

test("leading v is stripped from the version", () => {
  const manifest = buildManifest({ version: "v3.3.0", distDir, pubDate: new Date(0) });
  assert.equal(manifest.version, "3.3.0");
});

test("manifest bytes are exactly the JSON with 2-space indent and a trailing newline", () => {
  buildAndSign();
  const text = fs.readFileSync(path.join(distDir, "gui-update.json"), "utf8");
  assert.ok(text.endsWith("}\n"));
  assert.equal(text, `${JSON.stringify(JSON.parse(text), null, 2)}\n`);
});

test("tampering one manifest byte fails verification", () => {
  buildAndSign();
  const p = path.join(distDir, "gui-update.json");
  const bytes = fs.readFileSync(p);
  const idx = bytes.indexOf("3.3.0");
  bytes[idx + 4] = "1".charCodeAt(0); // 3.3.0 -> 3.3.1
  fs.writeFileSync(p, bytes);
  assert.throws(() => verifyManifest({ distDir, pubkeysText }), /does not verify/);
});

test("a wrong public key fails verification", () => {
  buildAndSign();
  const other = crypto.generateKeyPairSync("ed25519");
  const wrongPubkeys = `${rawPublicKeyBase64(other.publicKey)}\n`;
  assert.throws(() => verifyManifest({ distDir, pubkeysText: wrongPubkeys }), /does not verify/);
});

test("a signature made with another private key fails verification", () => {
  const other = crypto.generateKeyPairSync("ed25519");
  buildAndSign(distDir, other.privateKey);
  assert.throws(() => verifyManifest({ distDir, pubkeysText }), /does not verify/);
});

test("build throws when an expected asset is missing", () => {
  fs.rmSync(path.join(distDir, "fabrik-linux-arm64"));
  assert.throws(
    () => buildManifest({ version: VERSION, distDir }),
    /missing release assets .*fabrik-linux-arm64/,
  );
});

test("loading a missing signing key throws", () => {
  assert.throws(() => loadSigningKey(undefined), /FABRIK_UPDATE_SIGNING_KEY is missing or empty/);
  assert.throws(() => loadSigningKey("   "), /missing or empty/);
});

test("loading a non-ed25519 signing key throws", () => {
  const rsa = crypto.generateKeyPairSync("rsa", { modulusLength: 2048 });
  const pem = rsa.privateKey.export({ type: "pkcs8", format: "pem" });
  assert.throws(() => loadSigningKey(pem), /must be an ed25519 key, got rsa/);
});

test("an empty pubkeys file fails verification", () => {
  buildAndSign();
  assert.throws(() => verifyManifest({ distDir, pubkeysText: "# only comments\n\n" }), /no public keys/);
  assert.deepEqual(parsePubkeys("# only comments\n\n"), []);
});

test("a changed asset (sha mismatch) fails verification", () => {
  buildAndSign();
  fs.writeFileSync(path.join(distDir, "fabrik-gui-linux-amd64.AppImage"), "tampered payload");
  assert.throws(
    () => verifyManifest({ distDir, pubkeysText }),
    /sha256 mismatch for fabrik-gui-linux-amd64\.AppImage/,
  );
});

test("parsePubkeys accepts rotation (several keys) and rejects malformed lines", () => {
  const a = rawPublicKeyBase64(crypto.generateKeyPairSync("ed25519").publicKey);
  const b = rawPublicKeyBase64(crypto.generateKeyPairSync("ed25519").publicKey);
  assert.deepEqual(parsePubkeys(`# old\n${a}\n\n# new\n${b}\n`), [a, b]);
  assert.throws(() => parsePubkeys("not-a-key\n"), /not a base64 raw ed25519 public key/);
});
