# PhoneGlide Desktop (Tauri 2)

Native desktop shell for PhoneGlide on Linux, Windows, and macOS. It embeds the
daemon's browser UI in a native window, starts the local daemon when needed,
injects the API token, and exposes commands so the web UI can open additional
native windows (workspace panels and iOS viewer windows).

The Go daemon and `web/` UI remain the single source of truth; this directory is
only the native shell. It does not modify `web/`, the Go daemon, or the root
`Makefile`.

## Layout

```text
desktop/
├── Cargo.toml                 # phoneglide-desktop crate (tauri 2, tauri-build 2)
├── Cargo.lock
├── build.rs                   # tauri-build + app command manifest (ACL permissions)
├── tauri.conf.json            # productName PhoneGlide, identifier dev.phoneglide.app
├── capabilities/default.json  # core:default + app command permissions + remote URLs
├── src/main.rs                # daemon bootstrap, token lookup, window + command logic
├── error.html                 # bundled friendly startup-error page (source copy)
├── dist/
│   ├── error.html             # bundled copy used by WebviewUrl::App("error.html")
│   └── index.html             # placeholder frontendDist
├── icons/
│   ├── icon.svg               # source artwork (PhoneGlide glider + phone)
│   ├── icon-1024.png          # master render
│   ├── icon.png               # 1024px app icon
│   ├── 32x32.png
│   ├── 128x128.png
│   ├── 128x128@2x.png
│   ├── icon.ico               # Windows multi-size ICO
│   └── icon.icns              # macOS ICNS
└── README.md
```

## Prerequisites

- Rust 1.77+ and Cargo (tested with Rust 1.101.0).
- The `phoneglide` daemon binary (built from the repo root with `make build` or
  `go build -o bin/phoneglide ./cmd/phoneglide`), either already running or
  available for the shell to spawn.
- Linux system libraries for Tauri/WebKitGTK 4.1:
  - Debian/Ubuntu: `libwebkit2gtk-4.1-dev build-essential pkg-config libgtk-3-dev libsoup-3.0-dev librsvg2-dev libayatana-appindicator3-dev`
  - Fedora: `webkit2gtk4.1-devel gtk3-devel libsoup3-devel librsvg2-devel libappindicator-gtk3-devel`
  - Arch: `webkit2gtk-4.1 gtk3 libsoup3 librsvg` (plus `base-devel`)
  - Verify with `pkg-config --modversion webkit2gtk-4.1 gtk+-3.0 javascriptcoregtk-4.1`.
- macOS: Xcode Command Line Tools (WKWebView is part of the OS; no extra
  libraries).
- Windows: Visual Studio Build Tools with the MSVC toolchain; WebView2 Runtime
  (preinstalled on Windows 10/11).

No `cargo tauri` CLI is required for `cargo check`, `cargo test`, or
`cargo build`; `build.rs` and the `custom-protocol` feature (enabled by default)
embed `dist/` so plain Cargo produces a standalone binary. If you want
installers/bundles, install the optional Tauri CLI
(`cargo install tauri-cli --version "^2"`) and run `cargo tauri build` from this
directory.

## Build and run

From `desktop/`:

```sh
cargo check
cargo test
cargo build            # debug: target/debug/phoneglide-desktop
cargo build --release  # release: target/release/phoneglide-desktop
cargo run              # dev run; finds ../../bin/phoneglide-style dev paths
```

The Linux binary links dynamically against GTK3/WebKitGTK 4.1; distribute it on
a system with those runtime libraries (or use `cargo tauri build` to produce
`.deb`/`.rpm`/AppImage bundles).

### Sidecar daemon placement

The shell looks for the Go daemon in this order:

1. `PHONEGLIDE_BIN` (file path, or a directory containing `phoneglide` /
   `phoneglide.exe`).
2. Next to the desktop executable: `phoneglide` (or `phoneglide.exe` on
   Windows).
3. On `PATH`.
4. Development checkouts relative to `desktop/`: `bin/phoneglide`,
   `../bin/phoneglide` (repo root `bin/`, used by `cargo run`), and
   `../../bin/phoneglide` (also checked relative to the target executable and
   current directory).

For a self-contained distribution, copy the daemon binary next to the desktop
binary/app executable. On macOS app bundles the daemon is named
`phoneglide-daemon` (because `PhoneGlide` and `phoneglide` collide on the
default case-insensitive filesystem); plain `phoneglide` on PATH is still
accepted as a fallback.

```sh
# Linux/macOS release layout
cp ../bin/phoneglide target/release/phoneglide       # beside phoneglide-desktop
# or, in a custom app folder:
cp ../bin/phoneglide /opt/phoneglide/phoneglide

# Windows release layout
copy bin\phoneglide.exe target\release\phoneglide.exe
```

When using `cargo tauri build`, copy `bin/phoneglide` (or `phoneglide.exe`) into
the bundle's executable directory, or add it as a Tauri sidecar binary.

## Runtime behavior

On startup (`src/main.rs`):

1. If `PHONEGLIDE_URL` is set and its host:port is reachable, that base URL is
   used instead of the default. If it is unreachable, the shell falls back to
   `127.0.0.1:17665`.
2. Checks TCP connectivity to `127.0.0.1:17665`. If nothing is listening, it
   locates the daemon (order above) and spawns
   `<binary> serve --addr 127.0.0.1:17665` with null stdin/stdout/stderr, in a
   separate process group / no console window. It waits up to 8 seconds for the
   port and tracks the `Child` in app state.
3. Reads the API token:
   - `PHONEGLIDE_TOKEN` env var (trimmed), else
   - `PHONEGLIDE_CONFIG_DIR/token`, else
   - Linux: `$XDG_CONFIG_HOME/phoneglide/token` or `~/.config/phoneglide/token`
   - macOS: `~/Library/Application Support/phoneglide/token`
   - Windows: `%APPDATA%\phoneglide\token`
   - leading/trailing whitespace and newlines are trimmed.
4. Opens the main window (`main`, 1280×860, title `PhoneGlide`) at
   `http://127.0.0.1:17665/?token=<encoded token>` (or the `PHONEGLIDE_URL` base
   URL, loopback only).
5. If the daemon cannot start or the token is missing, the main window shows the
   bundled friendly error page (`dist/error.html`, sourced from `error.html`)
   with the exact failure detail and instructions to run `phoneglide serve`
   once or set `PHONEGLIDE_TOKEN` / `PHONEGLIDE_BIN` / `PHONEGLIDE_URL`.
6. On `RunEvent::ExitRequested` (and on the `quit_app` command), the shell kills
   the daemon child if—and only if—this desktop process spawned it, then exits.
   An already-running daemon is left alone.

Environment variables:

| Variable | Purpose |
| --- | --- |
| `PHONEGLIDE_URL` | Existing daemon base URL to use when reachable (e.g. `http://127.0.0.1:17665`). |
| `PHONEGLIDE_BIN` | Explicit path (or directory) of the `phoneglide` daemon binary. |
| `PHONEGLIDE_TOKEN` | API token override; takes precedence over the token file. |
| `PHONEGLIDE_CONFIG_DIR` | Config directory override containing `token`. |

Note: if `PHONEGLIDE_URL` points to a different port than 17665, add that URL to
`capabilities/default.json` `remote.urls` if the web UI needs to invoke the
native commands from that origin; the shipped capability grants remote IPC to
`http://127.0.0.1:17665/*` and `http://localhost:17665/*`.

## Native commands / web UI JS API

When the daemon UI is loaded inside Tauri, `withGlobalTauri` is enabled so the
page gets `window.__TAURI__`. The UI should detect Tauri and prefer these
commands over `window.open` popups (keeping `window.open` for browsers):

```js
const tauri = window.__TAURI__;
const inDesktopShell = Boolean(tauri && tauri.core && tauri.core.invoke);

if (inDesktopShell) {
  // Open (or focus) a native workspace panel window.
  // panel: "apps" | "files" | "device" | "pair" | "bluetooth"
  // device is required for apps/files/device; omit/empty for pair/bluetooth.
  await tauri.core.invoke('open_panel', {
    panel: 'apps',
    device: 'android:192.168.1.8:43965',
  });

  await tauri.core.invoke('open_panel', { panel: 'pair', device: '' });

  // Open an iOS serve-web viewer window; loopback http URLs only.
  // title is optional (defaults to "PhoneGlide Viewer").
  await tauri.core.invoke('open_viewer', {
    url: 'http://127.0.0.1:43210/?token=abc',
    title: 'iPhone 12 mini',
  });

  // Daemon connection details.
  const info = await tauri.core.invoke('daemon_info');
  // info = { base_url: "http://127.0.0.1:17665", token: "...", platform: "linux" | "macos" | "windows" }

  // Gracefully quit the native app (stops a self-spawned daemon).
  await tauri.core.invoke('quit_app');
}
```

Command reference:

| Command | Arguments | Result / behavior |
| --- | --- | --- |
| `open_panel` | `{ panel: string, device: string }` | Validates `panel` in `apps, files, device, pair, bluetooth`; `device` is required for `apps`/`files`/`device` and omitted from the URL for `pair`/`bluetooth`. Rejects CR/LF/control characters and device strings over 256 characters. Builds `<base>/?token=...&panel=...&device=<percent-encoded>` (`device` omitted for pair/bluetooth). Reuses and focuses an existing window with the same panel+device (stable label `panel-<panel>-<fnv1a64(device)>`). Sizes: 1000×760 for apps/files/device, 560×680 for pair/bluetooth. Titles: `App drawer · PhoneGlide`, `Files · PhoneGlide`, `Device · PhoneGlide`, `Pair device · PhoneGlide`, `Bluetooth · PhoneGlide`. |
| `open_viewer` | `{ url: string, title?: string }` | Accepts only `http://127.0.0.1:<port>/...` or `http://localhost:<port>/...` with an explicit port 1–65535 (rejects https, other hosts, userinfo, control chars/whitespace, >4096 bytes). Opens a new 1100×800 window with label `viewer-<n>`; title is control-stripped, trimmed, capped at 160 chars, defaulting to `PhoneGlide Viewer`. |
| `daemon_info` | none | Returns `{ base_url, token, platform }` (`platform` is Rust's `std::env::consts::OS`: `linux`, `macos`, or `windows`). Errors if startup failed. |
| `quit_app` | none | Kills the daemon child if the shell spawned it, then exits the app. |

`open_panel`'s title uses the middle dot `·` (U+00B7). Percent-encoding is
implemented manually in `src/main.rs` (RFC 3986 unreserved set) and uses
uppercase hex, e.g. `android:192.168.1.8:43965` →
`android%3A192.168.1.8%3A43965`.

## Tauri 2 capabilities / ACL notes

`tauri.conf.json`:

- `app.withGlobalTauri: true` so remote pages get `window.__TAURI__`.
- `app.windows: []`; the main window (and error window) is created in `setup`
  so the token can be injected into the URL.
- `build.frontendDist: "dist"` embeds the bundled error page and placeholder.
- `app.security.csp: null`: the main content is the daemon-served UI on its own
  HTTP origin; leaving CSP unset avoids Tauri injecting a CSP that could block
  the daemon UI's inline scripts/styles. The bundled error page has no remote
  content. If you want to tighten this later, a CSP needs to allow the daemon
  origin for scripts/styles/fonts/images and connections
  (`http://127.0.0.1:17665`, `http://localhost:17665`).
- `bundle.active: true` with PNG/ICO/ICNS icon paths.

Custom commands in Tauri 2 need ACL permissions when an app manifest is used.
`build.rs` registers the four commands with
`tauri_build::AppManifest::new().commands(&["open_panel", "open_viewer",
"daemon_info", "quit_app"])`. `tauri-build` generates
`allow-open-panel`, `allow-open-viewer`, `allow-daemon-info`, and
`allow-quit-app` under `permissions/autogenerated/` (generated at build time;
ignored via `.gitignore`). `capabilities/default.json` grants `core:default`
plus those four permissions, with:

- `windows: ["*"]` so the main window, deterministic `panel-*` windows, and
  `viewer-*` windows are covered.
- `remote.urls: ["http://127.0.0.1:17665/*", "http://localhost:17665/*"]` so the
  localhost daemon UI (and the panels/viewer navigated to daemon URLs) can call
  the commands. Local bundled `error.html` windows are covered by the default
  local capability scope.

## Icons

Icons were generated locally with no network downloads from `icons/icon.svg`
using `rsvg-convert` and Python/Pillow/struct:

```sh
cd desktop/icons
rsvg-convert -w 1024 -h 1024 icon.svg -o icon-1024.png
# then resize to 32x32.png, 128x128.png, 128x128@2x.png, icon.png
# and pack icon.ico (multi-size ICO) + icon.icns (PNG chunks icp4..ic14)
```

## Verification performed on this Linux host

- `pkg-config --modversion webkit2gtk-4.1 javascriptcoregtk-4.1 gtk+-3.0` →
  `2.54.6`, `2.54.6`, `3.24.52` (dev libs present).
- `cargo check` → success (downloaded crates from crates.io; 373 packages locked,
  Tauri 2.13.1 / tauri-build 2.8.1).
- `cargo test` → 7 passed, 0 failed (percent-encoding, panel validation,
  loopback viewer URL validation, title/length bounds, URL building, labels,
  host/port parsing).
- `cargo build` → success; debug binary at `target/debug/phoneglide-desktop`
  (links against GTK3/WebKitGTK 4.1).
- Launch smoke test on the existing X display with a private test daemon on
  `127.0.0.1:17666` and `PHONEGLIDE_URL=http://127.0.0.1:17666`: the shell
  stayed running until the 6 s timeout (no startup error).
- Error-path smoke test with an empty `PHONEGLIDE_CONFIG_DIR` and no token env:
  the shell printed the missing-token explanation and kept the error window up.
- Caveats: Windows/macOS compilation and installer bundling were not run on this
  Linux host; interactive clicking of the JS IPC commands in a visible window
  was not automated. A live default-port daemon spawn was not exercised because
  an existing daemon already occupied `127.0.0.1:17665` on this host (the spawn
  path was compiled and unit-tested via the parsing/validation helpers only).

## Native desktop chrome

The Tauri shell behaves like a proper desktop app, not just a browser wrapper:

- **Single instance** — launching PhoneGlide again focuses and reveals the existing main window (`tauri-plugin-single-instance`).
- **System tray** — tray icon with **Show PhoneGlide** and **Quit PhoneGlide**. Left-clicking the tray icon reveals the main window. When a tray is available, closing the main window hides it to the tray so mirror/app sessions and the daemon keep running; use **Quit PhoneGlide** (tray, menu, or `Ctrl/Cmd+Q`) to stop the daemon and exit.
- **Native menu** — Show PhoneGlide (`Cmd/Ctrl+Shift+O`), Reload (`Cmd/Ctrl+R`), Toggle Fullscreen (`F11`), Quit (`Cmd/Ctrl+Q`).
- **Native workspace windows** — app drawer, files, device, iOS viewer, and future panels open as real Tauri windows through `open_panel` / `open_viewer`.
- **Themes** — the embedded UI defaults to the Apple-inspired Light theme with Auto, Dark, and Sticker Book options; choices persist per app webview.
- **Release bundles** — `.github/workflows/release.yml` builds the daemon and desktop shell on Linux, Windows, and macOS, stages the daemon beside the desktop executable, and attaches archives to tagged GitHub releases.

Linux tray support uses libayatana-appindicator (installed by the release workflow). On desktops without a tray host the shell logs a warning and keeps the normal close-to-quit behavior.
