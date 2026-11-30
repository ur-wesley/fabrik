# Spec: Caveman Compression (`trim2` In + Caveman Out) in GUI Backend

## Goal
Integrate `JuliusBrussee/caveman` (`engine/trim2` for input compression + Caveman concise-reply prompt for output compression) into the `fabrik` GUI backend, controlled via a Chat Composer popup (`CompressionPopover`) with **In** and **Out** configuration and a **Help Info Popover**.

## Scope
1. `cli/internal/trim2/` — pure-Go `trim2` engine + embedded `model.bin` (~3.56 MB) + Apache-2.0 attribution.
2. `cli/internal/trimproxy/` — loopback HTTP reverse proxy for Anthropic/OpenAI `tool_result` compression + SSE pass-through + bounded CCR ring buffer.
3. `cli/internal/canvasstore/config.go` & `cli/canvasapi/config.go` — `CompressionConfig` (`in_enabled`, `in_mode`, `out_enabled`, `out_mode`) persisted in SQLite.
4. `cli/internal/canvasacp/runtime.go`, `cli/canvasapi/acp_context.go`, `cli/internal/mcpserver/usage_wrap.go` — proxy env injection, native `buildScopedContext` & MCP trimming (In), and concise-output directive injection (Out).
5. `gui/` & `gui/frontend/src/features/chats/compression-popover.tsx` — `CompressionStatus` RPC, `CompressionPopover` in `chat-composer.tsx` with In/Out `Switch` + `SelectField` controls and a nested help info `Popover`.

## Open Questions
1. Intercept scope for In (`trim2`): both loopback HTTP proxy + native `fabrik` outputs, or native `fabrik` outputs only?
2. Mirror the controls in Settings → Providers as well, or Chat Composer popup only?
