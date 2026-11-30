---
wiki_schema: 2
slug: configuring-providers
title: Configuring Providers
kind: topic
generated_at: "2026-11-27T16:31:15Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - cli/internal/canvasacp/claude.go
    - cli/internal/canvasacp/cursor.go
    - cli/internal/canvasacp/antigravity.go
    - cli/canvasapi/acp_discovery.go
    - gui/frontend/src/features/settings/provider-card.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T16:31:15Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Configuring Providers

This page covers how the four chat backends are detected, enabled, and given a default model, custom binary, extra arguments, and environment for Thinking Canvas chats. For starting and driving a chat once a provider is configured, see [Using Thinking Canvas](using-thinking-canvas.md). For the live turn stream and board mutations those chats produce, see [Chat Streaming Sessions](chat-streaming-sessions.md) and [Patch Protocol](canvas-patch-protocol.md); the parent picture is [Thinking Canvas](thinking-canvas.md).

## Overview

For the user, configuring providers means opening the settings screen and seeing four provider cards — `opencode`, `cursor`, `antigravity`, and `claude` — each with a status badge, version badge, `Default` badge when selected, and any discovery error string. Each `ProviderCard` exposes the same controls: a `Provider enabled` switch, a `Default model` combobox, an `Auto-titles` selector, a `Thinking level` selector, a collapsible `CLI & Environment` section with `Binary path`, `Extra CLI args`, and `Environment variables (KEY=VALUE)` fields plus `Save CLI settings` and `Reset edits` buttons, a model allow-list (`ProviderModelsCard`), and a version card with check/install actions (`ProviderVersionCard`).

The user-facing behavior is: pick which backends are on, pick which model each backend uses when a chat does not pick one explicitly, optionally restrict which models are offered per chat, point a backend at a non-`PATH` binary, inject extra CLI flags and secrets, and control reasoning depth. The per-chat model picker is fed directly from discovery: the combobox options are built from `available_models` filtered to enabled models, with the saved `default_model` appended if it is not in the enabled set, and hints such as `No models enabled for this provider.` or `Default model is currently disabled.` guide repair. Switching models per chat therefore never requires retyping IDs — it selects from the same catalog the card curates.

Underneath there is no separate credential vault. Credentials are environment entries stored in the provider config `env` map and edited as `KEY=VALUE` text, merged at spawn time with the materialized runtime environment. Model picks are two layers: a persisted `default_model` per provider plus a persisted per-model enabled set used to compute `models_count`, and an ephemeral per-session `Model` carried on the `SessionHandle` created by `StartSession`. Verified invocations the adapters actually run are the provider CLIs themselves: `cursor-agent models` falling back to `cursor-agent --list-models`, `agy models`, `<binary> --version` with an 8-second timeout for health, and the streaming chat spawns such as `agy --print=... --output-format stream-json` and the `claude` stream-json NDJSON mode. The GUI never shells out; it reads and writes config and discovery payloads, while the sidecar in `cli/canvasapi` owns detection and spawning.

Sources: [cli/canvasapi/acp_discovery.go:L26-L54](cli/canvasapi/acp_discovery.go#L26-L54), [cli/canvasapi/acp_discovery.go:L240-L284](cli/canvasapi/acp_discovery.go#L240-L284), [gui/frontend/src/features/settings/provider-card.tsx:L231-L307](gui/frontend/src/features/settings/provider-card.tsx#L231-L307), [gui/frontend/src/features/settings/provider-card.tsx:L310-L436](gui/frontend/src/features/settings/provider-card.tsx#L310-L436), [cli/internal/canvasacp/cursor.go:L67-L87](cli/internal/canvasacp/cursor.go#L67-L87)

## How it works

The architecture splits into three layers: the SolidJS settings cards, the discovery/registry sidecar, and one adapter struct per CLI backend that owns sessions, active turns, and runtime directories.

```mermaid
graph TD
  ProviderCard["ProviderCard<br/>provider-card.tsx"]
  ACPDiscovery["ACPDiscovery<br/>acp_discovery.go"]
  DiscoverACP["DiscoverACP()<br/>acp_discovery.go"]
  Registry["acpAdapterRegistry<br/>acp_discovery.go"]
  ClaudeAdapter["ClaudeAdapter<br/>claude.go"]
  CursorAdapter["CursorAdapter<br/>cursor.go"]
  AntigravityAdapter["AntigravityAdapter<br/>antigravity.go"]
  OpenCodeAdapter["OpenCodeAdapter"]
  AdapterOptions["AdapterOptions<br/>Binary/ExtraArgs/Env"]
  SessionHandle["SessionHandle<br/>boardID/model/scope"]
  ProviderCard -->|reads/writes| ACPDiscovery
  DiscoverACP -->|parallel discoverOne| ACPDiscovery
  DiscoverACP -->|RefreshACPFromConfig| Registry
  Registry -->|getOrCreate / SetOptions| ClaudeAdapter
  Registry -->|getOrCreate / SetOptions| CursorAdapter
  Registry -->|getOrCreate / SetOptions| AntigravityAdapter
  Registry -->|getOrCreate / SetOptions| OpenCodeAdapter
  AdapterOptions -->|binaryName/extraArgs/envSlice| ClaudeAdapter
  AdapterOptions -->|binaryName/extraArgs/envSlice| CursorAdapter
  AdapterOptions -->|binaryName/extraArgs/envSlice| AntigravityAdapter
  ClaudeAdapter -->|StartSession/Send| SessionHandle
  CursorAdapter -->|StartSession/Send| SessionHandle
  AntigravityAdapter -->|StartSession/Send| SessionHandle
```

A settings save flows through `onSaveProvider(provider, next)` or `onSaveCli(provider, binary, argsText, envText)` into the persisted `CanvasConfigPublic`: fields `enabled`, `default_model`, `thinking_enabled`, `thinking_level`, `title_enabled`, `title_model`, `binary_path`, `extra_args`, and `env`. The sidecar mirrors those fields in `canvasstore.CanvasConfig.ACP.Providers` keyed by lowercased provider ID plus `ACP.DefaultProvider`. On config change `RefreshACPFromConfig` clears the model and usage caches and calls `acpAdapterRegistry.refresh`, which builds `AdapterOptions{Binary, ExtraArgs, Env, ThinkingEnabled, ThinkingLevel}` via `acpAdapterOptions` and either constructs the adapter with `NewCursorAdapterWithOptions`, `NewAntigravityAdapterWithOptions`, `NewClaudeAdapterWithOptions` or pushes the new options into the cached instance with `SetOptions`. Lazy creation follows the same path in `getOrCreate`, so a chat that resolves its backend through `providerFor` always gets options consistent with the last save without restarting the sidecar.

A chat turn then resolves the backend with `providerFor(provider, model)`, which normalizes the ID, rejects disabled providers via `ensureProviderEnabled`, returns a fake backend when `FABRIK_CANVAS_FAKE=1`, and otherwise returns the cached adapter. `StartSession(ctx, boardID, model, scope)` validates that board and model are non-empty and mints a deterministic in-memory handle (`claude-sess-N`, `cursor-sess-N`, `agy-sess-N`) storing `Provider`, `BoardID`, `Model`, and a copy of `Scope`. `Send` and `SendWithAttachments` validate the message, merge stored-handle overrides, materialize a per-board runtime directory and workspace (`MaterializeRuntimeWithProfile`, `runtimeEnv`, `claudeWorkspace` / `cursorWorkspace` / `antigravityWorkspace`), stage attachments to disk and append a file-reference suffix to the prompt, resolve thinking enablement with `ResolveThinking`, and spawn the CLI with merged `ExtraArgs` and `Env` while streaming `PatchEvent` values on a channel via `parseACPStreamLive` (or interactive stdio pipes for `claude` when running on an OS runner). `Interrupt` cancels only the in-flight turn; `Cancel` marks the handle cancelled, aborts the active call, and blocks future sends.

Sources: [cli/canvasapi/acp_discovery.go:L64-L151](cli/canvasapi/acp_discovery.go#L64-L151), [cli/canvasapi/acp_discovery.go:L183-L209](cli/canvasapi/acp_discovery.go#L183-L209), [cli/internal/canvasacp/claude.go:L122-L205](cli/internal/canvasacp/claude.go#L122-L205), [cli/internal/canvasacp/cursor.go:L125-L165](cli/internal/canvasacp/cursor.go#L125-L165), [cli/internal/canvasacp/antigravity.go:L125-L165](cli/internal/canvasacp/antigravity.go#L125-L165), [gui/frontend/src/features/settings/provider-card.tsx:L99-L108](gui/frontend/src/features/settings/provider-card.tsx#L99-L108)

## Discovery payload and health states

Discovery is the read model the cards render. `DiscoverACP()` loads the canvas config (falling back to `DefaultCanvasConfig` on error), refreshes adapter options, then runs `discoverOne` concurrently for `ProviderOpenCode`, `ProviderCursor`, `ProviderAntigravity`, and `ProviderClaude` with a 20-second outer timeout. Each `ACPDiscovery` health card carries the wire shape the GUI types as `CanvasACPDiscovery`:

| Field | Meaning |
|---|---|
| `provider`, `binary`, `configured_binary` | Normalized ID, effective binary after resolution, and raw `binary_path` override from config |
| `enabled`, `is_default` | Whether chats may use this backend; whether it is `ACP.DefaultProvider` |
| `default_model`, `thinking_enabled`, `thinking_level`, `model_access` | Persisted picks echoed for display |
| `available_models`, `total_models_count`, `models_count` | Full catalog, its length, and the count passing `IsModelEnabled` |
| `installed`, `version`, `fallback`, `error` | `LookPath`/resolve success, first line of `<bin> --version`, whether the static list is in use, and model-enumeration stderr |

The key design decision is that missing binaries are never errors. `resolveProviderBinary` reports `installed=false`, `ListModels` returns its static `Default*Models` slice, and `discoverOne` sets `Fallback=true` with `AvailableModels` equal to that static list. When the binary exists, the adapter tries the live enumeration — `cursor-agent models`, `agy models`, or the curated `DefaultClaudeModels` validation for `claude` — and on failure populates `Error` while still returning whatever raw list was captured. `Version` is best-effort: `binaryVersion` runs `<bin> --version` and returns empty string on any failure or timeout, so the card simply shows no version rather than failing the whole discovery. Disabled providers short-circuit to `ModelsCount=0` but still report catalog size in `TotalModelsCount`, which is how the UI can show `No models enabled` versus `binary not installed` distinctly.

| Component | Location | Responsibility |
|---|---|---|
| `ACPDiscovery` | `cli/canvasapi/acp_discovery.go` | Health-card JSON shape shared with the GUI |
| `DiscoverACP`, `discoverOne` | `cli/canvasapi/acp_discovery.go` | Parallel health probing and model counting |
| `providerStatusBadge`, `versionStatusBadge` | `gui/frontend/src/features/settings/` | Badge variants for installed/enabled/error/version states |
| `ProviderVersionCard` | `gui/frontend/src/features/settings/provider-card.tsx` | Check/install/update actions and busy output display |

Sources: [cli/canvasapi/acp_discovery.go:L37-L54](cli/canvasapi/acp_discovery.go#L37-L54), [cli/canvasapi/acp_discovery.go:L225-L313](cli/canvasapi/acp_discovery.go#L225-L313), [gui/frontend/src/features/settings/provider-card.tsx:L137-L143](gui/frontend/src/features/settings/provider-card.tsx#L137-L143), [gui/frontend/src/features/settings/provider-card.tsx:L220-L230](gui/frontend/src/features/settings/provider-card.tsx#L220-L230)

## Models, defaults, and per-chat switching

Model configuration answers the second key question: picks live in canvas config, not in adapter memory. Each provider entry stores `DefaultModel` (string ID) and an enabled-set consulted by `IsModelEnabled(modelID)`. The settings card edits `default_model` through a `ComboboxField` whose options are derived by `catalogIds(available, cfg)` filtered with `isModelEnabled`, so a model disabled in `ProviderModelsCard` immediately disappears from the default picker. The card preserves a currently saved value even if it leaves the enabled set by appending `{value: current, label: current}`, and surfaces `Default model is currently disabled.` as a repair hint. `onToggleModel`, `onEnableAll`, and `onDisableAll` mutate only the enabled-set; `onSaveProvider` with `{...cfg(), default_model: value}` mutates the default. Both paths set the `saving` flag to disable the switch and inputs while the write is in flight, and a `createEffect` resynchronizes the local `binary` / `argsText` / `envText` signals when `config` changes underneath.

The static fallbacks make the picker usable before installation:

| Provider | `ListModels` behavior | Static fallback (`Default*Models`) |
|---|---|---|
| `claude` (`claude`) | Validates context, returns curated list; no `PATH` probe | `default`, `sonnet`, `opus`, `haiku`, `claude-sonnet-4-6`, `claude-opus-4-6`, `claude-haiku-4-5` |
| `cursor` (`cursor-agent`) | `LookPath`; then `cursor-agent models`, fallback `cursor-agent --list-models`, else static | `auto`, `composer-1` |
| `antigravity` (`agy`) | `LookPath`; then `agy models`, else static | `gemini-4-hydrogen-high`, `gemini-4-hydrogen-medium`, `gemini-3.8-flash-high`, `claude-sonnet-4-6` |
| `opencode` (`opencode`) | Live enumeration via its adapter; same health-card counting | Catalog from its adapter (mirrors the same `AvailableModels` counting) |

At chat time the effective model is `mergeSessionHandleOverrides(stored, handle)` — the stored session default overlaid with any per-turn override — so switching models per chat is just starting a session (or a turn) with a different `model` string while the provider-level `default_model` remains the fallback resolved by `defaultModelForProvider`. The discovery `ModelsCount` versus `TotalModelsCount` distinction matters here: `TotalModelsCount=len(raw)` always reflects catalog size, while `ModelsCount` counts only `IsModelEnabled` entries and drops to zero when the provider itself is disabled. A chat that requests a disabled model fails at enablement or filtering time rather than at spawn time, which is why the card warns instead of silently remapping.

Sources: [cli/internal/canvasacp/claude.go:L20-L28](cli/internal/canvasacp/claude.go#L20-L28), [cli/internal/canvasacp/cursor.go:L14-L17](cli/internal/canvasacp/cursor.go#L14-L17), [cli/internal/canvasacp/antigravity.go:L14-L19](cli/internal/canvasacp/antigravity.go#L14-L19), [cli/internal/canvasacp/cursor.go:L67-L87](cli/internal/canvasacp/cursor.go#L67-L87), [cli/internal/canvasacp/antigravity.go:L69-L86](cli/internal/canvasacp/antigravity.go#L69-L86), [gui/frontend/src/features/settings/provider-card.tsx:L145-L163](gui/frontend/src/features/settings/provider-card.tsx#L145-L163), [gui/frontend/src/features/settings/provider-card.tsx:L438-L449](gui/frontend/src/features/settings/provider-card.tsx#L438-L449)

## Binaries, credentials, thinking, and edge cases

Binary and credential overrides answer where secrets live and how providers are launched from custom locations. The persisted fields are `binary_path` (empty means `PATH` default: `opencode`, `cursor-agent`, `agy`, `claude`), `extra_args` (free-form flags edited as text via `argsToText` and stored as a string slice), and `env` (a string-keyed map edited as `KEY=VALUE` lines via `envToText`). The `CLI & Environment` collapsible (`RowButton` with `aria-expanded`, auto-opened on search match) holds local `binary`, `argsText`, and `envText` signals initialized from `providerConfigOf(config, provider)`; `Save CLI settings` calls `onSaveCli(provider, binary(), argsText(), envText())` while `Reset edits` restores the three signals from the last saved config without writing. Placeholders guide input: `defaultBinaryPlaceholder(provider)` for the binary and examples such as `--model gpt-5` and `FOO=bar`. On the backend these become `AdapterOptions{Binary, ExtraArgs, Env}`; `binName()` selects the override or the hard default (`claude`, `cursor-agent`, `agy`), `ExtraArgs` are prepended to the computed run args in `streamCursorRun` / `streamAntigravityRun` / `streamClaudeRun`, and `envSlice()` output is appended to the materialized `runtimeEnv` for the spawned process. Because `refresh` and `getOrCreate` push options into live adapters via `SetOptions`, saving the card affects the next `Send` without recreating sessions.

Thinking and titling are per-provider session defaults, not per-message flags. `thinking_enabled` plus `thinking_level` (normalized by `normalizeThinkingLevel`, selected from `ACP_THINKING_OPTIONS`, displayed as `off` when disabled) are resolved per turn by `ResolveThinking(ThinkingLevel, opts)`; when disabled, `EventKindThinking` events are dropped in `emitClaudeEvent` / `emitCursorEvent` / `emitAntigravityEvent` rather than never being produced. `title_enabled` plus optional `title_model` (`off`, `auto` meaning current session model, or an explicit model ID) controls auto-titling with hints like `Heuristic only — no LLM call.` versus `Uses <model> · 1 call per thread.` Edge cases to expect: an unknown session ID or a send after `Cancel` returns `fabrik: unknown session` or `fabrik: session ... is cancelled`; an empty board or model at `StartSession` returns `fabrik: board id is required` / `fabrik: model is required`; an empty message with no attachments returns `fabrik: message is required`; `Interrupt` on an idle session is a no-op success while `Interrupt` after `Cancel` errors; and `ReplyPermission`, `ReplyQuestion`, and `RejectQuestion` on `ClaudeAdapter` only succeed while a matching `requestID`/`formID` remains in the active turn's `pending` control map, writing `control_response` allow/deny envelopes back over the turn's stdin pipe.

Sources: [cli/canvasapi/acp_discovery.go:L135-L151](cli/canvasapi/acp_discovery.go#L135-L151), [cli/internal/canvasacp/claude.go:L76-L108](cli/internal/canvasacp/claude.go#L76-L108), [cli/internal/canvasacp/cursor.go:L32-L63](cli/internal/canvasacp/cursor.go#L32-L63), [cli/internal/canvasacp/antigravity.go:L39-L65](cli/internal/canvasacp/antigravity.go#L39-L65), [cli/internal/canvasacp/claude.go:L413-L508](cli/internal/canvasacp/claude.go#L413-L508), [gui/frontend/src/features/settings/provider-card.tsx:L165-L196](gui/frontend/src/features/settings/provider-card.tsx#L165-L196), [gui/frontend/src/features/settings/provider-card.tsx:L287-L307](gui/frontend/src/features/settings/provider-card.tsx#L287-L307)
