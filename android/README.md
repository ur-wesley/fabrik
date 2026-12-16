# Fabrik Android

Native Android client for Fabrik remote environments: pair with a `fabrik-server`, pick a project, and chat with agents from your phone.

- **Language / UI:** Kotlin + Jetpack Compose (Material 3)
- **Min SDK:** 29 (Android 10, native TLS 1.3)
- **Compile / target SDK:** 35
- **JVM target:** 17
- **Build:** Gradle 8.14.2 (wrapper) · AGP 8.9.3 · Kotlin 2.1.21 · Compose BOM 2025.06.01

## Quick start

No manual `JAVA_HOME` or `ANDROID_HOME` juggling is needed. `scripts/android-gradle.mjs`
finds JDK 21 (or 17) from `FABRIK_JAVA_HOME`, `JAVA_HOME`, Eclipse Adoptium, mise, or the
Android Studio JBR, detects the Android SDK, writes a gitignored `android/local.properties`,
and forwards every argument to the Gradle wrapper.

```bash
# From the repository root
mise run android:test       # JVM unit tests + Android debug unit tests
mise run android:lint       # Detekt + Android Lint (debug)
mise run android:apk        # Assemble debug APK
mise run android:install    # Install debug APK on the connected device/emulator
mise run android:check      # Full gate: tests + detekt + lintDebug + assembleDebug

# Direct wrapper (any Gradle task works)
node scripts/android-gradle.mjs :app:assembleDebug
node scripts/android-gradle.mjs :core:network:test --tests "*PairingFixtureTest"
```

The debug APK lands in `android/app/build/outputs/apk/debug/app-debug.apk`.

### Manual setup fallback

- Install a JDK 21 (e.g. Eclipse Adoptium) and the Android SDK with platform 35 and build-tools 35.x.
- If auto-detection misses your paths, set `FABRIK_JAVA_HOME` / `ANDROID_HOME`, or create
  `android/local.properties` yourself (it is gitignored):

  ```properties
  sdk.dir=C\:\\Users\\you\\AppData\\Local\\Android\\Sdk
  ```

- Running `android/gradlew` directly requires `JAVA_HOME` to point at JDK 17/21 (JDK 8 will fail).

## Module dependency graph

```text
:app  (applicationId = io.w4y.fabrik.android)
├── :feature:environments   → :core:protocol, :core:network, :core:designsystem
│                             CameraX, ML Kit Barcode Scanning, Tink (Keystore AEAD)
├── :feature:chat           → :core:protocol, :core:network, :core:chat, :core:designsystem
├── :core:network           → :core:protocol      (OkHttp, coroutines, kotlinx-serialization)
├── :core:chat              → :core:protocol      (coroutines, kotlinx-serialization)
├── :core:protocol          (pure JVM, kotlinx-serialization)
└── :core:designsystem      (Android library, Compose Material 3 + icons)
```

| Module | Type | Package | Purpose |
| --- | --- | --- | --- |
| `:core:protocol` | JVM | `io.w4y.fabrik.core.protocol` | Wire DTOs, protocol version, pair-link contract |
| `:core:network` | JVM | `io.w4y.fabrik.core.network` | OkHttp transport, TLS pinning, streaming RPC |
| `:core:chat` | JVM | `io.w4y.fabrik.core.chat` | Chat state machine, transcript store, Flow APIs |
| `:core:designsystem` | Android lib | `io.w4y.fabrik.core.designsystem` | Fabrik Material 3 theme, tokens, shared UI primitives |
| `:feature:environments` | Android lib | `io.w4y.fabrik.feature.environments` | Environment list, QR pairing, device permissions |
| `:feature:chat` | Android lib | `io.w4y.fabrik.feature.chat` | Chat screens, composer, streaming UI |
| `:app` | Android app | `io.w4y.fabrik.android` | `MainActivity`, navigation host, manifest, `fabrik://pair` deep link |

All seven modules are already included in `settings.gradle.kts`; new source files can be added
per module without touching the build wiring.

## Connecting to a Fabrik remote server

1. On the host machine (VPS / second PC / Tailscale node), start the server:

   ```bash
   fabrik-server start --addr 100.101.102.103 --root ~/fabrik-projects
   fabrik-server pair
   ```

   `fabrik-server pair` prints a single-use `fabrik://pair?...` link and QR code (valid for
   10 minutes). The link carries the server certificate fingerprint, so the client pins TLS
   from the first connection. See `docs/REMOTE.md` for Tailscale/Docker setups and permissions.

2. On the Android device, open the pair link (or scan the QR code). The app is registered for
   `fabrik://pair` (`ACTION_VIEW`, `BROWSABLE`, `singleTask`), so the link opens the pairing
   flow with the host, port, and certificate fingerprint prefilled. Pairing always requires an
   explicit confirmation tap.

3. Camera scanning uses CameraX + ML Kit Barcode Scanning. `CAMERA` is optional
   (`android.hardware.camera` is marked `required="false"`), so devices without a camera can
   still pair by pasting the link or entering the headless pair code.

4. Once paired, the app talks to the server over TLS 1.3 with OkHttp; secrets for paired
   devices are encrypted with Tink AEAD backed by the Android Keystore.

## Static analysis & tests

- **Detekt:** `android/config/detekt/detekt.yml` (Compose-friendly: composable PascalCase
  allowed, generous complexity thresholds, magic numbers disabled for UI/design tokens).
  The root `detekt` task aggregates every module's Detekt run.
- **Lint:** `./gradlew lintDebug` (or `mise run android:lint`).
- **Tests:** JUnit 4 + `kotlin-test`, Coroutines Test, Turbine (Flow), MockWebServer (HTTP),
  Compose UI Test. Every module ships one passing unit test as a smoke check.
- **Gates before PR:** `mise run android:check`.
