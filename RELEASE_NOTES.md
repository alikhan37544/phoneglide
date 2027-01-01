# PhoneGlide 1.2.0

**One desktop, every phone.** PhoneGlide 1.2.0 is a major Windows reliability, security, Android windowing, and dependency-provisioning update.

## Highlights in 1.2.0

- **Automatic dependency setup (prompt-first):** Android (`adb`, `scrcpy 5.2`) and iOS (`pymobiledevice3`) tools install per-user into `%APPDATA%\phoneglide\tools` with progress, checksum verification, optional iOS classification, and repair support — no administrator rights.
- **Android app windows fixed:** rotatable apps (YouTube Music, etc.) use flex displays and fill any window shape/size including fullscreen; orientation-locked apps (Suno) use fixed displays and scale/letterbox upright without the rotation/flicker loop. Main-display quality `--max-size` caps are restored.
- **iPhone mirror reliability on Windows:** automatic compatibility patch for the `pymobiledevice3` VNC `os.dup` crash; improved viewer DPR, reconnect, input/IME, stuck-key cleanup, ticket-based WebSocket auth, and viewer actions.
- **Windows process and startup hardening:** process-tree termination on stop/cancel, parallel session shutdown, child-exit/identity/version verification in the desktop shell, PerMonitorV2 manifest, rotating daemon logs, persisted window placement, and a 10-second graceful shutdown budget.
- **Windows networking/mDNS:** native default-route detection, tether detection, QM+QU multicast queries on port 5353, IPv6 handling, stricter DNS parsing, deterministic discovery, and host-matched wireless pairing.
- **Security and persistence:** loopback Host/Origin enforcement, single-use ticket downloads/WebSockets, loopback health identity, Windows DACL for token/config, exclusive token creation, atomic writes with Windows retry, corrupt-file quarantine, scoped Forget matching, safe archive extraction, and HTTPS-only checksum-verified downloads.
- **Installer/upgrade:** NSIS stops running apps before upgrade/uninstall, optional removal of user data/tools, WebView2 detection, App Paths for the CLI, LICENSE/README/version metadata, and release artifact/checksum verification.

## Downloads (1.2.0)

| Platform | Package |
| --- | --- |
| Linux x86_64 | `PhoneGlide-1.2.0-linux-amd64.deb` · `PhoneGlide-1.2.0-linux-amd64.tar.gz` |
| Windows x64 | `PhoneGlide-1.2.0-windows-amd64-setup.exe` · `PhoneGlide-1.2.0-windows-amd64.zip` |
| macOS 11+ universal | `PhoneGlide-1.2.0-macos-universal.dmg` · `PhoneGlide-1.2.0-macos-universal.zip` |

`SHA256SUMS.txt` is included with every release.

## PhoneGlide 1.1.2 — previous release

**One desktop, every phone.** PhoneGlide 1.1.2 fixes Android app names so the app drawer and native app-window titles show the real installed app label instead of package-derived names.

## Fixed in 1.1.2

- **Real Android application names:** PhoneGlide now resolves each Android app's `android:label` from its APK manifest/resources (falling back to a humanized package name only when metadata is unavailable). Names like `Level Devil`, `Subway Surf`, `YouTube Music`, `Swiggy`, and `Zomato` appear in the app drawer, search, launch toasts, and native scrcpy window titles (`PhoneGlide — Level Devil`) instead of names like `Game`, `Subwaysurf`, or `com.kiloo.subwaysurf`.
- Labels are cached per package/APK path in `android_app_labels.json` under the PhoneGlide config directory (0600), so the first app-drawer load resolves names and later opens are instant.
- The app drawer shows a longer timeout on first resolution over wireless links and humanizes any remaining unresolved package names in every theme (including Sticker Book).

## Downloads (1.1.2)

| Platform | Package |
| --- | --- |
| Linux x86_64 | `PhoneGlide-1.1.2-linux-amd64.deb` · `PhoneGlide-1.1.2-linux-amd64.tar.gz` |
| Windows x64 | `PhoneGlide-1.1.2-windows-amd64-setup.exe` · `PhoneGlide-1.1.2-windows-amd64.zip` |
| macOS 11+ universal | `PhoneGlide-1.1.2-macos-universal.dmg` · `PhoneGlide-1.1.2-macos-universal.zip` |

`SHA256SUMS.txt` is included with every release.

## Fixed in 1.1.1 (Android wireless scaling + options)

- **Android wireless full-screen scaling:** the default **Adaptive (Auto)** profile no longer adds `--max-size=1280` on Wi-Fi. Android now mirrors at native resolution on Wi-Fi just like USB, so scrcpy flex displays/app windows scale to fill correctly. Explicit profiles (High FPS, Balanced, Sharp, Data saver) still apply their documented caps.
- **Android quality options everywhere:**
  - Active Android session cards now include a **Mirror quality** dropdown; changing it restarts active scrcpy windows with the new profile.
  - The **Apps** panel toolbar now includes a **Mirror quality** dropdown for Android devices.
  - The Features modal now uses a single scroll column (the nested inner scroll/mask was removed), so **Mirror performance → Mirror quality** is reachable and visible.
  - The hero quality bar remains available whenever an Android device is selected.
- Updated quality spec labels to show **full size · 8 Mbps · 60 fps** for Adaptive on both USB and Wi-Fi.

## Downloads (1.1.2)

| Platform | Package |
| --- | --- |
| Linux x86_64 | `PhoneGlide-1.1.2-linux-amd64.deb` · `PhoneGlide-1.1.2-linux-amd64.tar.gz` |
| Windows x64 | `PhoneGlide-1.1.2-windows-amd64-setup.exe` · `PhoneGlide-1.1.2-windows-amd64.zip` |
| macOS 11+ universal | `PhoneGlide-1.1.2-macos-universal.dmg` · `PhoneGlide-1.1.2-macos-universal.zip` |

`SHA256SUMS.txt` is included with every release.

## PhoneGlide 1.1.0 — previous release

**One desktop, every phone.** PhoneGlide 1.1.0 is a reliability, security, and
workflow release: Android mirror-quality edits now apply to active windows,
wireless devices are remembered and reconnect automatically, and the local
daemon/desktop trust model is tighter.

### Android mirror quality now updates active windows
- Changing **Mirror quality** restarts active Android scrcpy windows with the
  new `--max-size`, `--video-bit-rate`, and `--max-fps` arguments instead of
  only affecting future windows.
- Reopening a mirror with unchanged quality reuses the existing window.
- The quality selector now tells you it applies to active and new windows.

### Remembered devices and automatic reconnect
- Saved Android wireless endpoints reconnect:
  - on daemon startup,
  - when you press **Refresh**, and
  - automatically every 15 seconds in the background.
- If a phone’s Android wireless-debugging port changed after a reboot or
  toggle, PhoneGlide resolves the same host through current mDNS services and
  updates the saved endpoint automatically.
- Offline saved endpoints appear under **Remembered** in the sidebar and under
  **Remembered devices** in Add device → Direct connect, with a one-click
  **Reconnect** button.
- Enable iPhone Wi-Fi now refreshes Bonjour discovery on every attempt (and
  forces Bonjour browsing on macOS) so wireless iPhones appear promptly.

### Security and local trust hardening
- `phoneglide serve` now binds loopback only by default; binding to a
  non-loopback address requires the explicit `--allow-remote` flag.
- The API token is no longer written to startup logs. `--open` uses a
  short-lived, single-use bootstrap ticket instead of a long-lived token URL.
- Query-string tokens are accepted only for safe reads/downloads and the iOS
  viewer WebSocket; state-changing requests require the token header.
- Cross-origin mutating API requests are rejected.
- Security headers (CSP, `X-Content-Type-Options`, `Referrer-Policy`,
  `X-Frame-Options`, `Permissions-Policy`) are applied by the daemon and the
  Tauri shell.
- Tauri `PHONEGLIDE_URL` is restricted to loopback origins; unused IPC
  permissions were removed; release builds never search the current working
  directory for daemon binaries.
- Token/settings files are written atomically with secure permissions, tool
  overrides must point to executable files, and short `PHONEGLIDE_TOKEN`
  values are rejected.
- `Server.Handler()` now includes auth, unknown `/api/*` routes return JSON
  404, and failed session launches return errors instead of false success.

### Lifecycle and reliability
- Concurrent starts for the same device/kind are reserved atomically so
  duplicate scrcpy/viewer windows cannot spawn.
- Child sessions run in their own process group on Unix with bounded graceful
  shutdown and force-kill fallback; startup errors are preserved.
- The desktop shell requests a graceful daemon shutdown before force-killing
  it, so open scrcpy/viewer sessions are cleaned up.
- Downloads validate before committing headers, upload size errors report 413,
  and screenshot responses are verified as PNG.
- Fixed the Android output buffer truncation bug that could make large
  `adb` output fail.
- Doctor discovers missing host tools more accurately and reports
  `ideviceinfo`, `qrencode`, `ifuse`, and required-tool failures.

### iOS
- AirPlay fallback via UxPlay is now exposed as an available mirror capability
  on older/unavailable CoreDevice iPhones.
- Unknown iOS versions no longer fabricate a `27+` version.
- Feature toggles now gate iOS viewer input (`control`), iOS app listing
  (`ios_coredevice`), and Android app-window launches (`apps`).
- macOS wireless discovery uses the cross-platform Bonjour path and parses
  native remote-browse arrays as well.
- `pymobiledevice3` data paths follow platform conventions on macOS and
  Windows.

### UI polish and accessibility
- Calm theme modal close button no longer overlaps long titles; modal widths
  stay inside narrow viewports.
- Sticker Book toast/modal/command-palette z-index ordering fixed; skip-link
  styling and contrast improved; ended-session text is readable.
- Narrow layouts show the main content before the sidebar and hide secondary
  sidebar footer cards.
- Remembered devices are surfaced in the sidebar and Add device flow.
- iOS viewer and auth support fragment/bootstrap token handoff.
- Feature selects have accessible names, mobile in-app overlay close buttons
  are labeled, and iframes no longer request unnecessary clipboard access.

### Release engineering
- Version bumped to 1.1.0 across binary, Tauri shell, packaging, docs, and
  workflows (1.1.2 is a patch release on top).
- Roadmap updated with shipped reconnect/quality work and a tracked
  [audit action plan](docs/ACTION_PLAN.md).
- Windows portable instructions corrected to `PhoneGlide Desktop.exe`; macOS
  Gatekeeper guidance updated for macOS 15+.

## Install in one minute

- **Linux:** `sudo apt install ./PhoneGlide-1.2.0-linux-amd64.deb` (Ubuntu
  24.04+/Debian 13+ with WebKitGTK 4.1), or extract the tarball and run
  `./install.sh` for a user-local install.
- **Windows:** run `PhoneGlide-1.2.0-windows-amd64-setup.exe` (per-user, no
  admin rights needed), or extract the portable zip and run
  `PhoneGlide Desktop.exe`.
- **macOS:** open the DMG, drag PhoneGlide to Applications, and on first launch
  use **System Settings → Privacy & Security → Open Anyway** if Gatekeeper
  blocks this ad-hoc signed build.

Host tools: `adb` + `scrcpy` 5.x for Android; `pymobiledevice3` (and
`usbmuxd`/`libimobiledevice`) for iPhone. Full step-by-step setup for every
platform and both phone types is in
[docs/INSTALL.md](https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md).

## Known limitations

- iPhone mirroring targets iOS 27+ CoreDevice (Developer Mode + mounted
  Developer Disk Image). Older iPhones can use optional passive AirPlay via
  UxPlay. iOS allows only one foreground mirror stream per iPhone; parallel
  per-app windows are Android-only.
- The macOS app is ad-hoc signed and not notarized with an Apple Developer ID;
  Windows installers are not yet Authenticode-signed.
- The Linux `.deb` targets distros with WebKitGTK 4.1 (Ubuntu 24.04+/Debian
  13+). Other distros can use the portable tarball or the browser UI.
- Some OEM Android builds (Xiaomi/HyperOS, vivo/OriginOS) require additional
  security toggles for USB debugging control.
- Android clipboard sync, notification mirroring, and companion apps remain on
  the roadmap.

## Verification

- `go test ./...`, `go test -race ./...`, `go vet ./...`,
  `node --check web/app.js`, `node --check web/ios-viewer.js`, and
  `cargo test` pass.
- Verified on Linux with Android over USB and Wi-Fi (vivo X200T, Xiaomi 11T
  Pro) and iPhone 12 mini (iOS 27.3.1) over USB and Wi-Fi/RemotePairing.

**License:** MIT. Third-party tools remain under their own licenses.
