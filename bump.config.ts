// Release flow: `bun x bumpp`, `bun release`, or `mise run release`.
// bumpp bumps the canonical version in root package.json, then this config's
// `execute` hook propagates it to every other version file via
// scripts/sync-versions.mjs (cli, gui metadata, npm platform packages).
// `all: true` stages everything (bump + propagated files) so the release
// commit includes them all. Run on a clean tree: commit/tag/push are on.
import { defineConfig } from 'bumpp'

export default defineConfig({
  commit: 'chore(release): bump version to {version}',
  tag: 'v{version}',
  push: true,
  all: true,
  execute: 'node scripts/sync-versions.mjs',
})
