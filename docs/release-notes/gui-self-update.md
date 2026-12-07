## Fabrik GUI vX.Y.Z: automatic updates

### What's new

- The desktop app checks for new releases at startup and every 6 hours. When one is available, a banner appears.
- Click **Install**. Fabrik downloads the release, verifies its signature, updates the `fabrik` CLI, updates the app, and restarts.
- Supported: Windows installer, macOS app, Linux AppImage. Linux `.deb` users download new versions from this page.

### One-time manual update (versions 3.2.x and older)

Earlier versions have no updater, so this is the last manual update you need to do:

1. Download the installer for your platform from this release.
2. Run it. On Windows, see the migration note below first.
3. From this version on, updates install from the banner.

### Windows: move to a per-user install

Fabrik now installs for the current user (`%LOCALAPPDATA%\Programs\Fabrik`) instead of all users (Program Files). This lets updates run without an admin prompt.

- If you installed Fabrik for all users, the installer detects the old copy and asks to remove it. Accept. Removing it needs an admin prompt.
- To remove it yourself first: open Windows "Apps & features", uninstall the all-users Fabrik entry, then run the new installer.
- Accepting the prompt is recommended. Otherwise two copies of Fabrik will be installed.
