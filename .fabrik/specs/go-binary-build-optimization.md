# Go Binary & Build Optimization

## Problem

Fabrik's Go binaries and Wails build pipeline have unnecessary binary bloat and build-cache thrashing:
- `gui/bin/fabrik-gui.exe` (dev) is **141.4 MiB**; stripped `-tags production` `fabrik-gui.exe` is **114.75 MiB** because `//go:embed all:frontend/dist` stores 37–45 MiB of JS/CSS/WASM uncompressed in `runtime.rodata` (solid `.tar.gz` compresses it to **12.72 MiB**).
- `cli/internal/trim2/model.bin` (**3.40 MiB**) is embedded uncompressed across `fabrik`, `fabrik-gui`, and `fabrik-server` (**2.09 MiB** gzipped).
- `gui/build/{Taskfile.yml,windows/Taskfile.yml,linux/Taskfile.yml,darwin/Taskfile.yml}` run `go mod tidy` on every build, pass `-gcflags=all="-l"` in `DEV=true` (defeating Go's package cache across ~505 packages), and re-run `wails3 generate bindings -clean=true` on `*_test.go` edits.
- Some server/CI builds omit `-buildvcs=false` or `-trimpath -ldflags="-s -w"`.

## Proposed Changes

1. **Solid-compressed embedded frontend assets (`gui/assets_fs.go`, `gui/main.go`, `gui/build/Taskfile.yml`)**:
   - Add stdlib `newEmbeddedAssetFS(assets embed.FS)` supporting both `frontend/dist/dist.tar.gz` (lazy `sync.Once` extraction into an `fs.FS` with `io.ReadSeeker`) and raw `frontend/dist` fallback.
   - Pack `dist.tar.gz` in Taskfile (or Vite plugin per user choice) before `go build`.
2. **Compressed `trim2` model (`cli/internal/trim2/model.bin.gz`, `cli/internal/trim2/model.go`)**:
   - Store `model.bin.gz` (2.09 MiB) and decompress lazily in `model()` / `ParseModel()` via stdlib `compress/gzip`.
3. **Taskfile & Flag Hygiene (`gui/build/*.yml`, `gui/Taskfile.yml`, `.github/workflows/{ci,release}.yml`, `gui/go.mod`)**:
   - Remove `common:go:mod:tidy` from build/bindings hot deps; remove `-gcflags=all="-l"` from `DEV=true`; exclude `**/*_test.go` from `generate:bindings` `sources`.
   - Standardize `-trimpath -buildvcs=false -ldflags="-s -w"` across server/CI builds and prune unused indirects in `gui/go.mod`.

## Acceptance Criteria

- `cd cli && go test ./... && go vet ./...` passes.
- `cd gui && go test ./... && go vet ./...` and `go test -tags headless -run TestServerCLI .` pass.
- `fabrik-gui.exe` shrinks by ~27–33 MiB and `fabrik` / `fabrik-server` shrink by ~1.31 MiB without breaking asset loading or `trim2`.
