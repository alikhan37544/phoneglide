# PhoneGlide 1.0.0

**One desktop, every phone.** The first stable release of PhoneGlide — a
local-first, cross-platform phone companion for Android and iPhone.

## Downloads

| Platform | Package |
| --- | --- |
| Linux x86_64 | `PhoneGlide-1.0.0-linux-amd64.deb` · `PhoneGlide-1.0.0-linux-amd64.tar.gz` |
| Windows x64 | `PhoneGlide-1.0.0-windows-amd64-setup.exe` · `PhoneGlide-1.0.0-windows-amd64.zip` |
| macOS 11+ universal | `PhoneGlide-1.0.0-macos-universal.dmg` · `PhoneGlide-1.0.0-macos-universal.zip` |

`SHA256SUMS.txt` is included with every release.

## Highlights

- **Android mirroring and multi-window apps** — native scrcpy windows, one
  independent virtual display per app, desktop mode, files, app drawer, and
  screenshots. USB and Wi-Fi/hotspot, with one-tap **Switch to Wi-Fi** for a
  USB-connected Android phone (`adb tcpip 5555` + saved endpoint).
- **iPhone mirroring and control (iOS 27+)** — native server-decoded viewer
  inside the app with Fit, zoom −/+, 1:1 native pixels, manual Rotate, Home,
  keyboard, and touch input. Auto-rotation and rotated input work on Linux,
  Windows, and macOS.
- **iPhone wireless** — **Enable iPhone Wi-Fi** pairs Apple RemotePairing over
  the trusted USB cable with no phone prompts; afterwards the iPhone stays
  available on the same Wi-Fi or phone hotspot.
- **Adaptive high-FPS streaming** — iPhone viewer fills the window at crisp
  resolution (including HiDPI) and adapts JPEG quality to the link; Android
  gets the same quality profiles: Adaptive, High FPS, Balanced, Sharp, and Data
  saver (640 px / 10 fps for weak links).
- **Single-window workspace** — Apps, Files, Device details, and the iPhone
  viewer open in-app; a separate-window button remains for multi-monitor use.
  Active mirror sessions are reused instead of spawning duplicates.
- **Connections** — USB, Wi-Fi, phone hotspots, USB tethering, Bluetooth PAN
  bootstrap (Linux), mDNS discovery, pairing codes, direct connect, and
  hotspot/tethering address suggestions.
- **Polished themes** — Apple-inspired Light (default), Dark, Auto, and the
  colorful Sticker Book alternate.
- **Every capability is a toggle** — 13 feature switches plus iPhone decoder
  and mirror quality, persisted locally and editable in-app or via CLI.
- **Native desktop app** — Tauri 2 shell for Linux, Windows, and macOS with
  tray icon, close-to-tray, native menu, single-instance behavior, and
  automatic local daemon management.

## Install in one minute

- **Linux:** `sudo apt install ./PhoneGlide-1.0.0-linux-amd64.deb` (Ubuntu
  24.04+/Debian 13+ with WebKitGTK 4.1), or extract the tarball and run
  `./install.sh` for a user-local install.
- **Windows:** run `PhoneGlide-1.0.0-windows-amd64-setup.exe` (per-user, no
  admin rights needed), or extract the portable zip and run `PhoneGlide Desktop.exe`.
- **macOS:** open the DMG, drag PhoneGlide to Applications, and right-click →
  Open the first time (ad-hoc signed, not notarized).

Host tools: `adb` + `scrcpy` 5.x for Android; `pymobiledevice3` (and
`usbmuxd`/`libimobiledevice`) for iPhone. Full step-by-step setup for every
platform and both phone types is in
[docs/INSTALL.md](https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md).

## Known limitations

- iPhone mirroring targets iOS 27+ CoreDevice (Developer Mode + mounted
  Developer Disk Image). Older iPhones can use optional passive AirPlay via
  UxPlay. iOS allows only one foreground mirror stream per iPhone; parallel
  per-app windows are Android-only.
- The macOS app is ad-hoc signed and not notarized with an Apple Developer ID,
  so Gatekeeper requires right-click → Open on first launch.
- The Linux `.deb` targets distros with WebKitGTK 4.1 (Ubuntu 24.04+/Debian
  13+). Other distros can use the portable tarball with WebKitGTK 4.1, or the
  browser UI via `phoneglide serve --open`.
- Some OEM Android builds (Xiaomi/HyperOS, vivo/OriginOS) require additional
  security toggles for USB debugging control.
- Notification mirroring, Android clipboard sync, and optional companion apps
  for a no-developer-options consumer path remain on the roadmap.

## Verification

- `go test ./...`, `go vet ./...`, `node --check web/app.js`,
  `node --check web/ios-viewer.js`, and `cargo test` pass.
- Verified on Linux with Android over USB and Wi-Fi (vivo X200T, Xiaomi 11T
  Pro) and iPhone 12 mini (iOS 27.3.1) over USB and Wi-Fi/RemotePairing.

**License:** MIT. Third-party tools remain under their own licenses.
