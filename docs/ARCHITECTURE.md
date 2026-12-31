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

- **Native mirror windows** are real OS windows owned by `scrcpy` (Android) or the device viewer web server (iOS 27+ `serve-web`). The daemon launches and supervises them as sessions. Each Android app launch uses its own `scrcpy --new-display --flex-display --start-app=<pkg>` process, so several apps can be open simultaneously, each with an independent virtual display.
- **Workspace panels** are browser windows opened by the UI (`window.open`) for the app drawer, files, or device details. They share the same daemon session and refresh through the API.

Closing the browser tab does not stop the daemon or native mirror windows. `POST /api/sessions/{id}` (or Quit in the UI) stops a session. The daemon shuts down all child sessions on exit.

## Android

- Discovery: `adb devices -l` every refresh with a short metadata cache.
- Device identity: `android:<adb-serial>`.
- Mirror: `scrcpy -s <serial> --window-title <title> ...`.
- App window: `scrcpy -s <serial> --new-display=WxH/DPI --flex-display --start-app=<package> --keep-active --window-title ...`.
- Desktop mode: `scrcpy -s <serial> --new-display=WxH/DPI --flex-display --keep-active --window-title ...`; the Android launcher can be started explicitly as an app window if needed.
- Files: `adb shell ls -la`, `adb pull`, `adb push`, `adb shell rm` with argument validation and path containment.
- Wireless: mDNS via `adb mdns services`; pairing via `adb pair host:port code`; connecting via `adb connect host:port`.
- Bluetooth: host-side Linux BlueZ (`bluetoothctl`) for discovery/pairing, then NetworkManager (`nmcli`) to join the phone's Bluetooth PAN/tethering network. Once an IP is obtained, ADB wireless connect uses the gateway/phone address on port 5555 (Android 10 and older) or mDNS-discovered wireless debugging.

## iOS

- Discovery: usbmuxd via `idevice_id -l` / `pymobiledevice3 usbmux list` (JSON), with metadata from `ideviceinfo` when available.
- Device identity: `ios:<udid>`.
- CoreDevice mirror/control (iOS 27+): start `pymobiledevice3 developer core-device display serve-web --port <ephemeral>` as a supervised session; expose its localhost URL to the UI. Requirements and caveats are surfaced as capability notes.
- AirPlay fallback: optional `uxplay` process; passive mirroring/audio only.
- Files: `pymobiledevice3 afc`/`idevicebackup2` adapters can be added as optional capabilities. The MVP exposes device info and mirror; file support is gated by tooling availability.

## Security model

- Daemon binds to `127.0.0.1` by default.
- A random per-user token is stored at `<config>/phoneglide/token` (0600) and required for every `/api/*` request via `X-PhoneGlide-Token` header or `token` query parameter for initial browser load. The UI stores it in `sessionStorage`.
- No shell is used for external commands; arguments are passed as arrays. Paths from the API are normalized and constrained to the requested device directory where applicable.
- Logs never include clipboard contents, notification text, or file bodies.
- Device pairing material remains in the standard OS stores (`adb` keys, usbmuxd pairing records, BlueZ); PhoneGlide does not copy private keys into its config.

## Host portability

Go code uses build-tag-free standard library only for the daemon. External tools are resolved from PATH and can be overridden with environment variables (`PHONEGLIDE_ADB`, `PHONEGLIDE_SCRCPY`, `PHONEGLIDE_PYMOBILEDEVICE3`, `PHONEGLIDE_DEVICE_ID`, `PHONEGLIDE_IDEVICEINFO`, `PHONEGLIDE_UXPLAY`, `PHONEGLIDE_BLUETOOTHCTL`, `PHONEGLIDE_NMCLI`). Platform-specific connection helpers (BlueZ/PAN) degrade gracefully when unavailable.
