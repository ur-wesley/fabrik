# Calm Sounds & Desktop Notifications

## Goal

Add configurable, calm audio alerts and native desktop notifications to the Fabrik desktop GUI (`gui`) so users are gently notified when:
- **Input is required** (Chat permission requests and interactive question forms)
- **Something is ready** (Chat turn finished, Tracker build/verify job finished)
- **Optional soft errors** (Chat stream errors or failed queue jobs, opt-in)

## Design Summary

1. **Zero-Asset Calm Web Audio Synthesizer (`gui/frontend/src/lib/calm-sounds.ts`)**:
   - Synthesizes 6 distinct calm presets (`soft-chime`, `gentle-bell`, `warm-marimba`, `dewdrop`, `singing-bowl`, `whisper-chord`) plus `none` using the Web Audio API (`AudioContext` + gentle gain envelopes + soft peak cap).
   - Includes a per-category cooldown/dedup guard so rapid event bursts never overlap harshly.
2. **Independent Channel & Per-Event Preferences (`gui/frontend/src/stores/notification-prefs.ts`)**:
   - Persisted in `localStorage` under `STORAGE_NOTIFICATION_PREFS_KEY` (`fabrik.notifications.v1`).
   - Master toggles for **Calm sounds** (with volume slider + `onlyWhenUnfocusedSounds` option) and **Desktop notifications** (with `onlyWhenUnfocusedOS` defaulting to `true`).
   - Per-event configuration (`inputRequired`, `chatReady`, `jobReady`, `errorAlert`) choosing sound preset, sound enabled, and OS notification enabled.
3. **Native Wails v3 Notifications (`gui/notifications.go`, `main.go`, `service.go`)**:
   - Registers `notifications.New()` (`github.com/wailsapp/wails/v3/pkg/services/notifications`) and exposes `FabrikService.NotifyOS(...)` for cross-platform Windows Toast / macOS UNNotification / Linux D-Bus alerts.
   - Sends silent OS banners (`NotificationSound{Silent: true}`) whenever an in-app calm sound already played so system chimes never clash with the calm synth.
   - Clicking an OS notification focuses the main window and emits `fabrik-notification-clicked` so the frontend navigates to the relevant screen (`chats` or `tracker`).
4. **Global Alert Coordinator (`gui/frontend/src/lib/alert-coordinator.ts`, `App.tsx`)**:
   - Listens at app root (`App.tsx`) to `canvas-chat-patch`, `canvas-chat-done`, `canvas-chat-error`, and `canvas-queue-updated` so alerts still fire when the user is on another tab or another window.
   - Deduplicates by `question.id` / `permission.id` / `job_id:status`.
5. **Settings & Quick Mute (`notifications-pane.tsx`, `settings-ui.tsx`, `settings-view.tsx`, `header-bar.tsx`, `command-palette.tsx`)**:
   - Adds a **Sounds & Alerts** section to Settings with channel toggles, volume slider, per-event preset pickers, and inline Play preview buttons following `DESIGN.md`.
   - Adds a subtle quick-mute button in `HeaderBar` and a toggle command in `CommandPalette`.

## Verification

- Frontend unit tests (`bun test`): `calm-sounds.test.ts`, `alert-coordinator.test.ts`, `notification-prefs.test.ts`.
- Frontend gates: `cd gui/frontend && bun run check && bun run guard && bun run build`.
- Go gates: `cd gui && go test ./... && go vet ./...`.
