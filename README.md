# PhoneGlide

**One desktop, every phone.**

PhoneGlide is a local-first desktop companion for Android and iOS. It mirrors phones, opens each Android app in its own desktop window, manages files and apps, and discovers devices over USB, Wi-Fi, or Bluetooth-assisted setup.

No cloud account is required. The daemon listens only on localhost and authenticates its local API with a per-user token.

**Version 1.0.0** — first stable release. Android is the primary working path. iPhone mirroring targets iOS 27+ through Apple's CoreDevice developer services; older iPhones can use the optional passive AirPlay fallback.

**New here?** Download the installer for your OS from [GitHub Releases](https://github.com/alikhan37544/phoneglide/releases) and follow the [Install & Connection Guide](docs/INSTALL.md) for Linux, Windows, macOS, Android, and iPhone setup.

## Features

- **Native multi-window Android** — phone mirror plus one native window per Android app on its own virtual display (`scrcpy --new-display --flex-display`). iPhone mirror, app drawer, files, and device details open inside the main PhoneGlide window (no extra popups).
- **Any Android phone** — USB or wireless ADB; no vendor account or vendor protocol.
- **iOS 27+ mirroring and control** — via Apple CoreDevice (Developer Mode + Developer Disk Image required). Default **Native decode** uses `pymobiledevice3 serve-vnc` + PhoneGlide's built-in viewer (server-side HEVC via libav/VideoToolbox), so it works in every browser on Linux, Windows, and macOS. Optional **Browser HEVC (WebCodecs)** uses `pymobiledevice3 serve-web`. Pick the decoder in **Features → iPhone mirror decoder**.
- **Adaptive mirror streaming** — iPhone viewer and Android scrcpy use the same quality profiles: **Adaptive** (fills the viewer at crisp resolution and adapts JPEG quality to the link), **High FPS**, **Balanced**, **Sharp**, and **Data saver** (640 px/10 fps for slow links). Pick it above the Android Mirror button, in the iPhone viewer toolbar, or in **Features → Mirror quality**.
- **iPhone viewer controls** — Fit (scales up to fill the window, including HiDPI), zoom −/+ (up to 400%), 1:1 native pixels (scrollable), manual Rotate 90° (auto-rotation resumes after a full cycle), Home, and Fullscreen. Rotated input maps correctly on Linux, Windows, and macOS.
- **Cross-platform host** — the Go daemon and browser UI run on Linux, Windows, and macOS. `scrcpy`, `adb`, and the iOS tools are external runtime dependencies.
- **Connections**
  - USB (ADB / usbmuxd)
  - Wireless debugging over the same Wi-Fi, phone hotspot, or Wi-Fi Direct group (mDNS discovery, pairing code, `adb connect`)
  - One-tap wired → wireless: **Switch to Wi-Fi** for USB Android (`adb tcpip 5555` + connect) and **Enable iPhone Wi-Fi** for USB iPhone (Wi-Fi connections + promptless RemotePairing over USB)
  - Hotspot/tethering suggestions in Add device (Android hotspot, USB tether, iPhone hotspot, Windows mobile hotspot)
  - Bluetooth-assisted bootstrap for the phone's Bluetooth hotspot/tethering (Linux/BlueZ + NetworkManager)
- **Device tools** — app drawer, launch app in its own window, file browser and transfer, screenshots. Clipboard sync and notification mirroring are roadmap items (see [docs/ROADMAP.md](docs/ROADMAP.md)).
- **Local UI** — panels and the iPhone viewer open in-app without popups; Android mirror/app windows are native scrcpy windows.
- **CLI and HTTP API** — scriptable from the terminal.

## Themes

Pick a theme under **Appearance** in the sidebar; the choice is remembered per browser.

- **Light (default)** — calm, Apple-inspired neutral surfaces, one accent, bundled Inter font.
- **Dark** — matching dark appearance.
- **Auto** — follows the operating system's light/dark appearance.
- **Sticker Book** — the loud, colorful poster/sticker theme with Fredoka and Space Grotesk.

## Feature toggles

Every capability can be switched on or off in **Features** (sidebar) or with the CLI. Disabled features are removed from device capabilities and rejected by the daemon, so the UI adapts immediately.

```sh
phoneglide features
phoneglide features set control=off multi_window=off
phoneglide features set control=on multi_window=on
```

Features: `mirror`, `control`, `multi_window`, `virtual_display`, `apps`, `files`, `clipboard`, `audio`, `screenshots`, `wireless`, `bluetooth`, `ios_coredevice`, `airplay`.

## Install

Grab the package for your computer from [GitHub Releases](https://github.com/alikhan37544/phoneglide/releases):

- **Linux:** `PhoneGlide-1.0.0-linux-amd64.deb` (Ubuntu 24.04+/Debian 13+) or the portable `.tar.gz` with `./install.sh`.
- **Windows:** `PhoneGlide-1.0.0-windows-amd64-setup.exe` (per-user, no admin) or the portable `.zip`.
- **macOS 11+:** `PhoneGlide-1.0.0-macos-universal.dmg` (Apple Silicon + Intel) or `.zip`.

Then install the host tools for your phones (`adb` + `scrcpy` 5.x for Android; `pymobiledevice3` and `usbmuxd`/`libimobiledevice` for iPhone). The complete walkthrough — install, wired and wireless Android, wired and wireless iPhone, hotspots, troubleshooting — is in **[docs/INSTALL.md](docs/INSTALL.md)**.

Build from source instead:

```sh
make build
./bin/phoneglide doctor
./bin/phoneglide serve --open
```

Then open <http://127.0.0.1:17665>. The tokenized URL opens automatically from `--open`.

CLI examples:

```sh
phoneglide devices
phoneglide mirror android:192.168.1.8:43965
phoneglide app android:192.168.1.8:43965 org.mozilla.firefox
phoneglide desktop android:192.168.1.8:43965
phoneglide apps android:192.168.1.8:43965
phoneglide connect-wifi 192.168.1.8:43965
phoneglide pair-wifi 192.168.1.8:37123 123456
phoneglide bt status
phoneglide sessions
phoneglide stop <session-id>
```

## Android setup

1. Enable **Developer options → USB debugging**.
2. Connect by USB and accept the RSA prompt on the phone.
3. For wireless: enable **Wireless debugging**, then use the UI or `phoneglide pair-wifi` with the pairing IP/port and six-digit code. Devices already advertising `_adb-tls-connect._tcp` can be connected directly.
4. `scrcpy` 5.x must be installed on the host path. The daemon pushes the matching scrcpy server automatically.

Virtual displays/app windows need Android 10+; audio forwarding needs Android 11+. Some OEMs (Xiaomi/HyperOS, vivo/OriginOS) require extra per-app or security toggles for USB debugging input control.

## iOS setup

- Discovery, device info, and basic files use `usbmuxd`/libimobiledevice (`idevice_id`, `ideviceinfo`, `idevicebackup2`, `ifuse`).
- Mirroring + control on **iOS 27+** requires:
  - `pymobiledevice3` installed on the host
  - Developer Mode enabled on the phone
  - a matching Developer Disk Image mounted (`pymobiledevice3 mounter auto-mount`)
  - USB or wireless: use **Device details → Enable iPhone Wi-Fi** (or Add device → Enable Wi-Fi) once over USB to enable Wi-Fi connections and pair RemotePairing; the iPhone then works on the same Wi-Fi or phone hotspot, and USB stays the fastest transport
  - **Decoder option**: Native (default; works everywhere, automatic landscape/portrait rotation), Browser HEVC (WebCodecs; needs a browser with HEVC support), or Auto (HEVC on macOS, Native elsewhere)
- AirPlay fallback for older iPhones requires `uxplay`; it is passive (no remote control) and cannot show DRM video.
- Notifications, SMS/iMessage reading, and persistent background sync are not possible for third-party iOS apps. See [docs/ROADMAP.md](docs/ROADMAP.md).

## Native desktop app

The browser UI can also run inside a native **Tauri 2** shell on Linux, Windows, and macOS. The shell starts (or attaches to) the local daemon, injects the API token, and hosts the main workspace. App drawers, files, device details, and the iPhone viewer open as in-app overlays; a separate-window button remains in each overlay bar for multi-monitor use.

```sh
make build        # builds bin/phoneglide (the daemon/CLI)
make desktop      # builds desktop/target/debug/phoneglide-desktop
./desktop/target/debug/phoneglide-desktop
```

The shell looks for the daemon via `PHONEGLIDE_BIN`, next to the desktop executable, on `PATH`, or in the repository `bin/` directory. See [desktop/README.md](desktop/README.md) for sidecar placement, Linux WebKitGTK prerequisites, Windows/macOS notes, and the JS bridge (`open_panel`, `open_viewer`, `daemon_info`, `quit_app`).

## Development

```sh
make test
make build
make run
make dist   # cross-compile Linux/Windows/macOS daemon binaries into dist/
```

See:

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- [docs/API.md](docs/API.md)
- [docs/INSTALL.md](docs/INSTALL.md)
- [RELEASE_NOTES.md](RELEASE_NOTES.md)
- [docs/ROADMAP.md](docs/ROADMAP.md)
- [docs/TESTING.md](docs/TESTING.md)

## License

MIT. Third-party tools remain under their own licenses. PhoneGlide does not redistribute scrcpy, Apple Developer Disk Images, or vendor software.
