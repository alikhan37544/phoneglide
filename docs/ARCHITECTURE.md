# PhoneGlide architecture

PhoneGlide is a local daemon plus one or more thin clients. The daemon owns device discovery, connection state, media/app sessions, and the local API. The browser UI (or CLI) never talks to phones directly.

```
┌──────────────────────────────────────────────┐
│  Browser UI  │  CLI  │  scripts / future apps │
└──────────────┬───────────────────────────────┘
               │ localhost HTTP + token
┌──────────────▼───────────────────────────────┐
│              phoneglide daemon               │
│  state cache · session manager · API · auth  │
│                                              │
│  ┌────────────┐  ┌────────────┐  ┌────────┐  │
│  │  Android   │  │    iOS     │  │Connect │  │
│  │ ADB driver │  │  driver    │  │ mDNS   │  │
│  └─────┬──────┘  └─────┬──────┘  │ Wi-Fi  │  │
│        │               │         │ BlueZ  │  │
└────────┼───────────────┼─────────┴───┬────┘
         │               │             │
    adb + scrcpy    usbmuxd +      adb pair/connect
    server (5.x)    pymobiledevice3 nmcli/Bluetooth
```

## Windows

PhoneGlide distinguishes **workspace windows** from **native mirror windows**.

- **Native mirror windows** are real OS windows owned by `scrcpy` (Android) or the device viewer web server (iOS 27+ `serve-vnc` with PhoneGlide's built-in viewer by default; optional `serve-web`). The daemon launches and supervises them as sessions. Each Android app launch uses its own `scrcpy --new-display --start-app=<pkg>` process, so several apps can be open simultaneously, each with an independent virtual display. App windows whose launcher activity allows rotation use a flex display (`--flex-display --render-fit=letterbox`) so they reflow and fill any window size/shape, including maximized and fullscreen. Orientation-locked apps (detected from the launcher activity's manifest `screenOrientation`) use a fixed virtual display instead, avoiding the scrcpy 5.x flex rotation/resize feedback loop, and `--render-fit=letterbox` scales them upright when resized or maximized on Windows, Linux, and macOS. Flex app/desktop windows do not apply a `--max-size` cap because the virtual display must be able to match the window dimensions.
- **Workspace panels** are in-app overlays inside the main PhoneGlide window (apps, files, device details, and the iPhone viewer). They share the same daemon session and refresh through the API; a separate-window button is available for multi-monitor use.

Closing the browser tab does not stop the daemon or native mirror windows. `DELETE /api/sessions/{id}` (or Stop in the UI) stops a session; stopping an already ended session dismisses it. The daemon shuts down all child sessions on exit.

## Android

- Discovery: `adb devices -l` every refresh with a short metadata cache.
- Device identity: `android:<adb-serial>`.
- Mirror: `scrcpy -s <serial> --window-title <title> ...`.
- Rotatable app window: `scrcpy -s <serial> --new-display=WxH/DPI --flex-display --render-fit=letterbox --start-app=<package> --keep-active --window-title ...`.
- Orientation-locked app window: same without `--flex-display` (Android rotates the fixed virtual display once to the app's orientation and the window scales upright).
- Desktop mode: `scrcpy -s <serial> --new-display=WxH/DPI --flex-display --render-fit=letterbox --keep-active --window-title ...`; the Android launcher can be started explicitly as an app window if needed.
- Files: `adb shell ls -la`, `adb pull`, `adb push`, `adb shell rm` with argument validation and path containment.
- Wireless: mDNS via `adb mdns services`; pairing via `adb pair host:port code`; connecting via `adb connect host:port`.
- Bluetooth: host-side Linux BlueZ (`bluetoothctl`) for discovery/pairing, then NetworkManager (`nmcli`) to join the phone's Bluetooth PAN/tethering network. Once an IP is obtained, ADB wireless connect uses the gateway/phone address on port 5555 (Android 10 and older) or mDNS-discovered wireless debugging.

## iOS

- Discovery: usbmuxd via `idevice_id -l` / `pymobiledevice3 usbmux list` (JSON), with metadata from `ideviceinfo` when available.
- Device identity: `ios:<udid>`.
- CoreDevice mirror/control (iOS 27+): start `pymobiledevice3 developer core-device display serve-vnc --bind 127.0.0.1 --port <ephemeral>` by default and bridge its RFB stream through the daemon's WebSocket viewer; optionally start `serve-web --bind 127.0.0.1 --http-port <ephemeral>` for browser HEVC/WebCodecs. Requirements and caveats are surfaced as capability notes.
- AirPlay fallback: optional `uxplay` process; passive mirroring/audio only; exposed as a mirror capability when UxPlay is installed and no CoreDevice path is available.
- Files: browsing/upload/download/delete are currently Android-only. iOS AFC/libimobiledevice adapters remain roadmap work; capabilities report `files:false` for iOS.

## Security model

- Daemon binds to `127.0.0.1` by default; non-loopback `--addr` is rejected unless `--allow-remote` is explicitly passed.
- A random per-user token is stored at `<config>/phoneglide/token` (0600) and required for every `/api/*` request via `X-PhoneGlide-Token`. Query `?token=` is accepted only for safe GET reads/downloads and the iOS viewer WebSocket upgrade. `--open` uses a short-lived single-use bootstrap ticket; the UI stores the token in `sessionStorage` and supports `#token=` fragment handoff. Mutating requests require the header and are checked against the `Origin`.
- Responses include CSP, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: SAMEORIGIN`, and a restrictive `Permissions-Policy`; the Tauri shell also configures CSP.
- No shell is used for external commands; arguments are passed as arrays. Paths from the API are normalized and constrained to the requested device directory where applicable.
- Logs never include clipboard contents, notification text, or file bodies.
- Device pairing material remains in the standard OS stores (`adb` keys, usbmuxd pairing records, BlueZ); PhoneGlide does not copy private keys into its config.

## Host portability

Go code uses only the standard library plus `github.com/coder/websocket` for the local viewer WebSocket. External tools are resolved from PATH and can be overridden with environment variables (`PHONEGLIDE_ADB`, `PHONEGLIDE_SCRCPY`, `PHONEGLIDE_PYMOBILEDEVICE3`, `PHONEGLIDE_DEVICE_ID`, `PHONEGLIDE_IDEVICEINFO`, `PHONEGLIDE_UXPLAY`, `PHONEGLIDE_IFUSE`, `PHONEGLIDE_BLUETOOTHCTL`, `PHONEGLIDE_NMCLI`). Platform-specific connection helpers (BlueZ/PAN) degrade gracefully when unavailable.
