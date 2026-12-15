# Releasing GUI Updates (maintainers)

The desktop GUI updates itself from signed release manifests. This guide covers the one-time key setup, what CI publishes, key rotation, local testing, and troubleshooting.

**Quick path:** no key yet? Create the protected `release` environment with tag rule `v*` ([details](#one-time-setup)), then run `bun run update-key -- --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret --env release` and commit `update-pubkeys.txt`. Key already set up? Skip to [What CI publishes](#what-ci-publishes).

## One-time setup

1. Generate the key pair, save the private key outside the repo, store it as the GitHub secret, and add the public key, all in one command (needs `gh auth login`):

   ```bash
   bun run update-key -- --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret
   # same as: node scripts/gen-update-key.mjs --out ... --write-pubkey --gh-secret
   ```

   - `--out` refuses paths inside the repo and won't overwrite an existing file unless you pass `--force`.
   - `--gh-secret` sets `FABRIK_UPDATE_SIGNING_KEY`. The key goes to `gh` on stdin, never on the command line. Use `--env release` to store it as a secret of the protected GitHub environment named `release` that the release job uses. Do not store it as a repository secret.
   - `--write-pubkey` appends the public key to `gui/internal/appupdate/update-pubkeys.txt` and skips duplicates.
   - With no flags, the script only prints both keys and writes nothing.

2. **Protect the `release` environment (once per repo).** In GitHub: **Settings → Environments → New environment → `release`**. Under **Deployment branches and tags**, choose **Selected branches and tags**, add a **tag** rule whose pattern is exactly `v*` (no branch rules), and save. This is what keeps the signing secret away from untrusted `workflow_dispatch` runs on branches: jobs with `environment: release` can only start for refs matching the tag rule. Also add `NPM_TOKEN` (if you use a token fallback instead of npm trusted publishing) as an **environment** secret of `release`.

   Then generate the key into that environment:

   ```bash
   bun run update-key -- --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret --env release
   ```

3. Commit `update-pubkeys.txt`. Never commit the private key.

4. Move the `--out` file to an offline backup (password manager or encrypted drive), then delete the local copy.

> **Critical:** losing the private key means installed apps can no longer auto-update. Users would have to reinstall by hand. Keep at least one offline backup.

## Key script reference

`scripts/gen-update-key.mjs` generates an ed25519 key pair and optionally wires it up. Run it with `bun run update-key -- <options>` or `node scripts/gen-update-key.mjs <options>`. `--help` prints the same usage.

| Option | What it does |
| --- | --- |
| *(none)* | Prints the private PEM and the public key. Writes nothing. |
| `--out <path>` | Writes the private key (PKCS8 PEM) to `<path>`. `~` is expanded. The path must be **outside** the repo. File mode is `0600` on macOS/Linux. Windows ignores the mode, so keep the file in your user profile. |
| `--force` | Lets `--out` overwrite an existing file. Without it, an existing file is never touched. |
| `--write-pubkey` | Appends the public key to `gui/internal/appupdate/update-pubkeys.txt`. Comments and existing keys stay. A key that is already there is not added twice. |
| `--pubkeys <path>` | Uses a different public key file. Useful for tests. |
| `--gh-secret` | Runs `gh secret set FABRIK_UPDATE_SIGNING_KEY` in the repo and passes the key on stdin, never on the command line. Needs `gh auth login` with access to repo secrets. |
| `--env <name>` | With `--gh-secret`: sets the secret on that GitHub environment instead of the repo. Use `--env release`. |

**Order and safety:**

1. The private key is written to `--out` first, so a later failure (for example `gh` not logged in) never loses it.
2. Then the GitHub secret is set, then the public key is appended.
3. If a step fails and there is no `--out`, the script prints the private key to stderr so you can save it.
4. With `--gh-secret` but no `--out`, the GitHub secret is the only copy. GitHub secrets cannot be read back. The script warns about this; if you need a backup, generate a new key with `--out` and rotate.

**Exit codes:** `0` success · `1` a step failed (file exists, path inside repo, `gh` error) · `2` invalid options.

**Common recipes:**

```bash
# First-time setup (after creating the `release` environment with tag rule v*)
bun run update-key -- --out ~/keys/fabrik-update.pem --write-pubkey --gh-secret --env release

# Rotation, step 1 (adds the new public key next to the old one; secret is switched later)
bun run update-key -- --out ~/keys/fabrik-update-2027.pem --write-pubkey

# Throwaway key for a local end-to-end test (never commit the pubkey change)
bun run update-key -- --out ~/tmp/fabrik-test-key.pem --write-pubkey
```

**Script errors:**

| Message | Fix |
| --- | --- |
| `refusing to write the private key inside the repo` | Choose a path outside the checkout, for example `~/keys/...`. |
| `EEXIST: file already exists` | Pick a new file name, or add `--force` if you really mean to replace that key file. |
| `could not run gh` | Install the GitHub CLI, or drop `--gh-secret` and set the secret in the GitHub UI. |
| `gh secret set exited with code N` | Run `gh auth status`. You need admin or write access to repo (or environment) secrets. Your key is already saved if you used `--out`. |
| `--env only makes sense with --gh-secret` | Add `--gh-secret`, or drop `--env`. |

## What CI publishes

The `release` job in `.github/workflows/release.yml` does this for each tag. Before any build can publish, a `test` job calls `.github/workflows/ci.yml` (`workflow_call`) at the release tag and runs the full gate: CLI/GUI Go tests (including the Linux race job), frontend guard/check/typecheck/tests/build, and the Node release-script tests. The `release` and `publish-npm` jobs depend on `test` and run in the protected `release` GitHub environment (deployment tag rule `v*`), so the signing key and publish credentials are only available to tag runs.

1. The macOS build also produces `fabrik-gui-darwin-arm64.app.tar.gz`. The `.dmg` stays for first installs.
2. `checksums.txt` is created.
3. `node src/scripts/make-update-manifest.mjs --version <X.Y.Z> --dist dist --repo <owner/repo>` writes `gui-update.json` and signs it into `gui-update.json.sig`.
4. A verify step re-checks the signature against the committed keys in `src/gui/internal/appupdate/update-pubkeys.txt` and checks every asset hash and size. A mismatched secret fails here.
5. Build provenance is attested over `dist/*`, which includes the manifest and signature.

**Fail-closed rules:** the step fails the release if:

- `FABRIK_UPDATE_SIGNING_KEY` is missing or not an ed25519 PKCS8 PEM,
- `update-pubkeys.txt` has no valid key,
- any platform or CLI asset listed in `ASSET_SPEC` is missing from `dist/`.

Asset list: `windows-amd64` installer, `darwin-arm64` `.app.tar.gz`, `linux-amd64` AppImage, and the four CLI binaries.

## Key rotation

Rotation keeps old and new keys trusted during the switch (see the header of `update-pubkeys.txt`).

1. **Release N:** generate the new key and add its public key next to the old one. Don't touch the secret yet: release N is still signed with the old key, which installed clients already trust.

   ```bash
   bun run update-key -- --out ~/keys/fabrik-update-<year>.pem --write-pubkey
   ```

   Commit `update-pubkeys.txt` and ship release N, so clients learn both keys.
2. **After release N is out:** switch the secret to the new key. Release N+1 is signed with it.

   ```bash
   gh secret set FABRIK_UPDATE_SIGNING_KEY --env release < ~/keys/fabrik-update-<year>.pem
   ```

3. **Release N+1 or later:** remove the **old** public key line once no supported client needs it. Keep the old private key backup until then.

## Local end-to-end test

The app only trusts keys embedded at build time. A test key must be added to `update-pubkeys.txt` in a **local build only**, and must never be committed.

1. Generate a throwaway key. Its public key is appended to `update-pubkeys.txt` for your local build only:

   ```bash
   bun run update-key -- --out ~/tmp/fabrik-test-key.pem --write-pubkey
   ```

2. Remember that `update-pubkeys.txt` now contains the test key. Don't commit it. Undo it afterwards with `git checkout -- gui/internal/appupdate/update-pubkeys.txt` (once the file is committed), or remove the last line by hand.
3. Create a flat `dist` folder with all seven assets. The manifest script requires every asset in `ASSET_SPEC`. Dummy files pass the manifest step, but a real install needs real binaries.
4. Build the manifest and signature:

   ```bash
   FABRIK_UPDATE_SIGNING_KEY="$(cat ~/tmp/fabrik-test-key.pem)" \
     node scripts/make-update-manifest.mjs --version 9.9.9 --dist /path/to/dist
   node scripts/make-update-manifest.mjs --verify --dist /path/to/dist --pubkeys gui/internal/appupdate/update-pubkeys.txt
   ```

5. Serve `dist` with any static server, for example `python -m http.server 8080` run inside that folder.
6. Build and start the GUI with the feed set:

   ```bash
   FABRIK_UPDATE_FEED=http://localhost:8080 <launch the locally built GUI>
   ```

7. Remove the test key from `update-pubkeys.txt` (see step 2) and delete `~/tmp/fabrik-test-key.pem`. Confirm `git status` shows no test material.

**What the feed covers:** `FABRIK_UPDATE_FEED` replaces only the manifest and asset URLs. The signature is still checked against the embedded keys, so a feed cannot install unsigned code.

**What the feed does not cover:** the version check still asks GitHub for the latest stable release (`/repos/{owner}/{repo}/releases/latest`). The manifest `version` must match that tag and be newer than the running build. Pre-releases are invisible to this endpoint, so a fully local test of the discovery step is not possible yet. See [Known gaps](#known-gaps).

## Troubleshooting

| Symptom (banner or log) | Cause | Fix |
| --- | --- | --- |
| `no update signing key embedded` | `update-pubkeys.txt` has no valid key in this build, or a line is malformed (`invalid embedded update keys`). | Add the public key, rebuild. Check base64 and 32-byte length. |
| `installed via package manager` | Linux without `$APPIMAGE` (a `.deb` install). | Download the new `.deb` from the release page. |
| `app folder is not writable; download the update manually` | The install folder (for example `/Applications` or Program Files) is not writable by the user. | Download manually, or reinstall into a writable location. |
| Windows installer exits with code 2 in silent mode, GUI still running | The old GUI did not close within 30 s (60 tries, 500 ms apart). | Close Fabrik, then run the update again. |
| `update manifest signature is invalid` | Manifest edited after signing, a secret that does not match the committed public key, or a wrong key in the build. | Rebuild the manifest with the correct secret. Confirm `--verify` passes locally. |
| `update manifest version does not match release` | `--version` differs from the release tag. | Re-run with the tag version (`X.Y.Z`, no `v`). |
| `release has no update manifest` | The release predates the signed manifest. | Expected for ≤ 3.2.x. Those users reinstall once by hand. |
| `release is missing an asset listed in the update manifest` | An asset in `ASSET_SPEC` was not uploaded. | Re-run the release. The manifest step should have failed first. |

## Known gaps

- **No pre-release channel:** the app reads `/releases/latest`, which skips pre-releases. The `include_prereleases` opt-in from the spec is not implemented. Release-candidate tests therefore cannot be discovered by installed clients yet.
