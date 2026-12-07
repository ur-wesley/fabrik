import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, beforeEach, test } from "node:test";

import {
  appendPublicKey,
  generateKeyPair,
  isInside,
  parseArgs,
  setGitHubSecret,
  writePrivateKey,
} from "./gen-update-key.mjs";

let tmp;
beforeEach(() => {
  tmp = fs.mkdtempSync(path.join(os.tmpdir(), "gen-update-key-"));
});
afterEach(() => {
  fs.rmSync(tmp, { recursive: true, force: true });
});

test("generated pair signs and verifies with the raw public key", () => {
  const { privatePem, publicB64 } = generateKeyPair();
  const raw = Buffer.from(publicB64, "base64");
  assert.equal(raw.length, 32);
  const data = Buffer.from("manifest");
  const sig = crypto.sign(null, data, crypto.createPrivateKey(privatePem));
  // Rebuild an SPKI key from the raw bytes, the same way the Go side consumes them.
  const spki = Buffer.concat([Buffer.from("302a300506032b6570032100", "hex"), raw]);
  const pub = crypto.createPublicKey({ key: spki, format: "der", type: "spki" });
  assert.ok(crypto.verify(null, data, pub, sig));
});

test("writePrivateKey refuses paths inside the repo", () => {
  const repo = path.join(tmp, "repo");
  fs.mkdirSync(repo);
  assert.throws(
    () => writePrivateKey(path.join(repo, "key.pem"), "PEM", { repoRoot: repo }),
    /inside the repo/,
  );
});

test("writePrivateKey refuses to overwrite unless forced", () => {
  const repo = path.join(tmp, "repo");
  const out = path.join(tmp, "keys", "k.pem");
  writePrivateKey(out, "one", { repoRoot: repo });
  assert.equal(fs.readFileSync(out, "utf8"), "one");
  assert.throws(() => writePrivateKey(out, "two", { repoRoot: repo }), /EEXIST/);
  writePrivateKey(out, "two", { repoRoot: repo, force: true });
  assert.equal(fs.readFileSync(out, "utf8"), "two");
});

test("isInside handles the root, children, and siblings", () => {
  const root = path.join(tmp, "repo");
  assert.ok(isInside(root, root));
  assert.ok(isInside(root, path.join(root, "a", "b")));
  assert.ok(!isInside(root, path.join(tmp, "repo-other")));
  assert.ok(!isInside(root, tmp));
});

test("appendPublicKey keeps comments, adds a newline, and skips duplicates", () => {
  const file = path.join(tmp, "update-pubkeys.txt");
  fs.writeFileSync(file, "# comment"); // no trailing newline
  assert.equal(appendPublicKey(file, "KEY1"), true);
  assert.equal(appendPublicKey(file, "KEY1"), false);
  assert.equal(appendPublicKey(file, "KEY2"), true);
  assert.equal(fs.readFileSync(file, "utf8"), "# comment\nKEY1\nKEY2\n");
});

test("setGitHubSecret passes the key on stdin, never in argv", () => {
  const calls = [];
  const run = (cmd, args, opts) => {
    calls.push({ cmd, args, opts });
    return { status: 0 };
  };
  setGitHubSecret("SECRET-PEM", { env: "release", run });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].cmd, "gh");
  assert.deepEqual(calls[0].args, ["secret", "set", "FABRIK_UPDATE_SIGNING_KEY", "--env", "release"]);
  assert.equal(calls[0].opts.input, "SECRET-PEM");
  assert.ok(!calls[0].args.join(" ").includes("SECRET-PEM"));
});

test("setGitHubSecret surfaces gh failures", () => {
  assert.throws(() => setGitHubSecret("x", { run: () => ({ status: 1 }) }), /exited with code 1/);
  assert.throws(() => setGitHubSecret("x", { run: () => ({ error: new Error("ENOENT") }) }), /could not run gh/);
});

test("parseArgs validates flags", () => {
  const o = parseArgs(["--out", "k.pem", "--write-pubkey", "--gh-secret", "--env", "release"]);
  assert.equal(o.out, "k.pem");
  assert.ok(o.writePubkey && o.ghSecret);
  assert.equal(o.env, "release");
  assert.throws(() => parseArgs(["--out"]), /needs a value/);
  assert.throws(() => parseArgs(["--env", "x"]), /only makes sense/);
  assert.throws(() => parseArgs(["--bogus"]), /unknown option/);
});
