# PhoneGlide HTTP API

Base URL: `http://127.0.0.1:17665`

Every `/api/*` request requires the token from `<config>/phoneglide/token` (or `PHONEGLIDE_TOKEN` with at least 16 characters), either as:

- `X-PhoneGlide-Token: <token>` header (preferred; required for POST/PATCH/PUT/DELETE), or
- `?token=<token>` query parameter for safe GET/HEAD reads, downloads, and the iOS viewer WebSocket upgrade.

Unauthenticated `POST /api/bootstrap` exchanges a short-lived, single-use ticket (normally delivered in the `#bootstrap=` fragment by `phoneglide serve --open`) for the API token. `POST /api/shutdown` is authenticated and asks the daemon to exit gracefully (used by the desktop shell). The UI also accepts a `#token=<token>` URL fragment and removes it from history immediately.

Mutating requests from a browser include `Origin`; cross-origin mutations are rejected with 403. Responses include security headers (CSP, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: SAMEORIGIN`). Unless noted, responses are `application/json`. Errors are `{"error":"human readable message"}` with a non-2xx status; unknown `/api/*` paths return JSON 404.

Device IDs are stable strings of the form `android:<serial>` or `ios:<udid>`. They may contain `:` and `.`; URL-encode them in paths.

## Data shapes

```jsonc
// Device
{
  "id": "android:192.168.1.8:43965",
  "driver": "android",
  "name": "vivo X200T",
  "model": "V2561",
  "os": "Android 17",
  "serial": "192.168.1.8:43965",
  "transport": "wifi",            // usb | wifi | bluetooth | unknown
  "address": "192.168.1.8:43965",
  "state": "online",             // online | offline | unauthorized | pairing | error
  "battery": 84,                  // -1 if unknown
  "capabilities": {
    "mirror": true,
    "control": true,
    "multi_window": true,
    "virtual_display": true,
    "apps": true,
    "files": true,
    "clipboard": false,
    "audio": true,
    "wireless": true,
    "bluetooth": true,
    "screenshot": true,
    "airplay": false,               // iOS: UxPlay fallback available
    "coredevice": true,             // iOS: CoreDevice services available
    "notes": ["Virtual displays require Android 10+"]
  }
}

// Session
{
  "id": "s-1a2b3c",
  "device_id": "android:192.168.1.8:43965",
  "driver": "android",
  "kind": "app",                 // mirror | app | desktop | ios-mirror | ios-native | airplay
  "title": "PhoneGlide — Firefox",
  "package": "org.mozilla.firefox",
  "state": "running",            // starting | running | exited | error
  "pid": 4242,
  "url": "",                     // viewer URL for iOS sessions
  "port": 0,
  "quality": "auto",
  "error": "",
  "created_at": "2026-12-31T14:30:00Z",
  "ended_at": "2026-12-31T15:00:00Z" // omitted while active
}

// App
{ "package": "org.mozilla.firefox", "label": "Firefox", "system": false } // label may equal package
// App-list response: { "apps": [...], "pending": 0 }
// pending counts labels still being resolved in the background; re-fetch to pick them up.
```

## State

### `GET /api/state`

Returns everything the UI needs to render:

```json
{
  "devices": [],
  "sessions": [],
  "platform": "linux",
  "version": "1.1.2",
  "tools": { "adb": true, "scrcpy": true, "pymobiledevice3": true, "uxplay": false, "bluetoothctl": true, "nmcli": true },
  "discovery": {
    "mdns": [ { "name": "adb-...", "type": "_adb-tls-connect._tcp", "address": "192.168.1.8:43965" } ],
    "mdns_error": ""
  },
  "saved_endpoints": ["192.168.1.8:43965"],
  "remembered_devices": [
    {
      "driver": "android",
      "id": "android:192.168.1.8",
      "name": "Pixel",
      "host": "192.168.1.8",
      "address": "192.168.1.8:43965",
      "last_seen": "2026-12-31T14:30:00Z"
    }
  ],
  "dependencies": {
    "managed_dir": "/home/user/.config/phoneglide/tools",
    "installing": true,
    "ready": false,
    "items": [
      { "id": "scrcpy", "name": "scrcpy 5.x", "installed": false, "state": "downloading", "progress": 42, "message": "Downloading scrcpy · 4.8 MB / 11.6 MB", "required": true },
      { "id": "adb", "name": "ADB", "installed": false, "state": "missing", "required": true },
      { "id": "pymobiledevice3", "name": "pymobiledevice3", "installed": false, "state": "missing", "required": true }
    ]
  }
}
```

`saved_endpoints` lists remembered Android wireless addresses; they are retried
on startup, on refresh, and in the background, and stale wireless-debugging
ports are refreshed via mDNS on the same host. `remembered_devices` includes
both Android wireless and iPhone Wi-Fi records (no pairing secrets are stored),
remains visible while offline, and is only removed by an explicit forget action
or a wireless disconnect.

### `GET /api/dependencies`

Returns the dependency installer status (same shape as `dependencies` in
`/api/state`). Missing required tools (`scrcpy` 5.x, `adb`, `pymobiledevice3`)
are reported as `state: "missing"` and the desktop/web UI prompts the user
before installing them.

### `POST /api/dependencies/install`

Starts a background install pass for missing dependencies into the per-user
managed tools directory (`<config>/phoneglide/tools` or
`PHONEGLIDE_TOOLS_DIR`). Returns `{"ok":true,"started":true,"dependencies":...}`;
`started` is `false` if an install pass is already running. Downloads official
releases over HTTPS and verifies scrcpy/uv SHA-256 checksums when available.

### `DELETE /api/remembered`

Body `{"id":"android:192.168.1.8"}` or `{"address":"192.168.1.8:43965"}`
(query parameters `id`/`address` are also accepted). Removes the remembered
device and any saved Android wireless endpoint. A matching online Android
wireless device is disconnected first. Returns `{"ok":true}`.

### `GET /api/health`

Returns `{"ok":true,"version":"1.1.2"}`. Requires auth.

### `GET /api/devices/{id}/screenshot`

Returns raw `image/png` bytes for the device screenshot (the response is
validated as PNG). Requires auth and the `screenshots` feature.

### `GET /api/ios-viewer/{id}/ws`

WebSocket bridge for the native iOS viewer (`ios-native` sessions). Pass the
token as `?token=` (browser WebSocket headers are not configurable). The server
checks the Origin and session state before upgrading.

### `POST /api/refresh`

Forces device rediscovery and returns the same shape as `/api/state`.

## Settings / feature toggles

Every major feature can be turned on or off globally. Disabled features are removed from each device's `capabilities` and rejected by the corresponding endpoints, so clients can simply render from capabilities.

### `GET /api/settings`

Returns settings plus `ios_decoder` and `mirror_quality` (the example above is abbreviated). `saved_endpoints` live in `/api/state`.

```json
{
  "features": {
    "mirror": true,
    "control": true,
    "multi_window": true,
    "virtual_display": true,
    "apps": true,
    "files": true,
    "clipboard": true,
    "audio": true,
    "screenshots": true,
    "wireless": true,
    "bluetooth": true,
    "ios_coredevice": true,
    "airplay": true
  }
}
```

### `PATCH /api/settings`

Body: `{"features":{"control":false,"multi_window":false},"ios_decoder":"native","mirror_quality":"auto"}`. All fields are optional; features are partial, unknown names and invalid values return 400. `ios_decoder` accepts `native` (default), `webcodecs`, or `auto`. `mirror_quality` accepts `auto` (default), `high_fps`, `balanced`, `sharp`, or `data_saver`. Changing `mirror_quality` restarts active Android scrcpy sessions with the new quality arguments and updates new/active iPhone streams. Persists to `<config>/phoneglide/settings.json` (mode 0600) and returns the updated settings object. The next `/api/state` reflects the new capabilities.

### `GET /api/devices/{id}/orientation`

Returns `{"orientation":"rot270","rotation":270}`. iOS 27+ reads `get-display-info`; Android returns `rot0`. Used by the native iPhone viewer to rotate frames automatically on every OS (serve-vnc only rotates server-side on macOS).

Feature enforcement:

- `mirror` gates mirror/app/desktop/AirPlay session starts.
- `control` adds `--no-control` to Android scrcpy sessions.
- `multi_window` gates Android app windows and desktop virtual displays.
- `virtual_display` gates virtual-display sessions.
- `apps` gates the app drawer, app launching and iOS CoreDevice app list.
- `files` gates all file endpoints.
- `clipboard` gates clipboard endpoints.
- `audio` forces `--no-audio`/no audio on sessions.
- `screenshots` gates the screenshot endpoint.
- `wireless` gates direct wireless connect, pairing and Bluetooth-to-ADB bootstrap.
- `bluetooth` gates Bluetooth scan/pair/connect.
- `ios_coredevice` gates iOS 27+ mirror, apps, clipboard and screenshots; when off, iOS mirror falls back to `airplay` if enabled.
- `airplay` gates UxPlay sessions.

## Devices

### `GET /api/devices/{id}`

Returns a single `Device` plus `"detail"` with driver-specific key/values.

### `GET /api/devices/{id}/apps`

Returns `{"apps": [App...]}`. Android lists third-party packages (or all with `?all=1`) via `pm list packages`. iOS 27+ lists installed apps via CoreDevice (`pymobiledevice3 developer core-device list-apps`); without `all=1`, user apps are preferred.

### `POST /api/devices/{id}/apps/launch`

Body: `{"package":"org.mozilla.firefox"}`. Brings the app to the foreground on the phone itself. Android uses a launcher intent (`monkey`); iOS uses CoreDevice `launch-application`. Returns `{"ok":true,"message":"..."}`. Does not create a desktop window; use `POST /api/sessions` with `kind:"app"` for Android app windows.

### `GET /api/devices/{id}/clipboard`

Returns `{"text":"..."}`. Implemented for iOS 27+ via CoreDevice pasteboard; Android returns 400/501 until a companion helper is added.

### `POST /api/devices/{id}/clipboard`

Body `{"text":"..."}`. Implemented for iOS 27+ via CoreDevice pasteboard; Android unsupported over ADB.

### `POST /api/devices/{id}/sessions` — preferred alias for launching a session

Body is the same as `POST /api/sessions`.

### `GET /api/devices/{id}/files?path=/sdcard`

Returns:

```json
{
  "path": "/sdcard",
  "entries": [
    { "name": "Download", "path": "/sdcard/Download", "is_dir": true, "size": 4096, "modified": "2026-12-31 12:00" }
  ]
}
```

Requires `capabilities.files`. Currently Android only.

### `PUT /api/devices/{id}/files?path=/sdcard/Download&name=photo.jpg`

Raw request body is the file contents. Returns `{"ok":true,"path":"/sdcard/Download/photo.jpg","bytes":1234}`. Max body 2 GiB.

### `GET /api/devices/{id}/files/download?path=/sdcard/Download/photo.jpg`

Returns raw file bytes with `Content-Disposition: attachment`.

### `DELETE /api/devices/{id}/files?path=/sdcard/Download/photo.jpg`

Deletes a file/directory on the device.

### `GET /api/devices/{id}/clipboard`

Returns `{"text":"..."}`. Android only.

### `POST /api/devices/{id}/clipboard`

Body `{"text":"..."}`. Sets device clipboard.

## Connections

### `POST /api/connect`

Body `{"driver":"android","address":"192.168.1.8:43965"}`. Connects to an address (Android ADB wireless). Returns `{"ok":true,"message":"connected to 192.168.1.8:43965"}`. Errors are non-2xx.

### `POST /api/disconnect`

Body `{"device_id":"android:192.168.1.8:43965"}`. Disconnects wireless ADB or stops driver connection. Does not stop sessions automatically.

### `POST /api/pair/wireless`

Body `{"host":"192.168.1.8","port":"37123","code":"123456"}`.

Calls `adb pair host:port code`. On success, waits briefly for the matching `_adb-tls-connect._tcp` mDNS service (falling back to a direct multicast DNS query when `adb mdns services` yields no connect service) and connects to it. The paired phone is persisted immediately; if the connect service is not found yet it stays under Remembered and reconnects when its port is advertised. Returns `{"ok":true,"message":"...","paired":"...","connected":"..."}`.

## Sessions

### `POST /api/sessions`

Starting a session that is already active for the same device (and package, for `app`) returns the existing session instead of spawning a duplicate window. iOS allows only one mirror session per phone; requesting another returns the running one so the UI can reopen it.

Mirror quality profile (`mirror_quality` setting) maps to Android scrcpy limits: `auto` = full size/8 Mbps/60 fps on USB, 1280 px/4 Mbps/60 fps on Wi-Fi or Bluetooth; `high_fps` = 1600 px/12 Mbps/120 fps; `balanced` = 1280 px/4 Mbps/60 fps; `sharp` = 1920 px/12 Mbps/60 fps; `data_saver` = 720 px/800 kbps/30 fps. Explicit `options.max_size`, `bit_rate`, and `max_fps` override the profile. For `ios-native`, the viewer streams JPEG frames over WebSocket. The client sends `config` (`profile`, `viewport`, optional `max_dim` for 1:1 native) and `stats` (`kbps`, `fps`); the server encodes at the viewer-requested resolution capped by the profile (Auto fills the viewport and adapts JPEG quality to the link; High FPS 1280 px, Balanced 1600 px, Sharp 2048 px, Data saver 640 px/10 fps). Stream status text messages include encoded `width`/`height`, `native_width`/`native_height`, `pre_rotated` (true on macOS where serve-vnc rotates frames), `max_dim`, and `quality`. Stale frames are dropped instead of queued. The viewer's Rotate button offsets upright frame coordinates sent to serve-vnc, so touch input stays aligned when the phone is rotated or manually turned.

Body:

```json
{
  "device_id": "android:192.168.1.8:43965",
  "kind": "mirror",          // mirror | app | desktop | ios-mirror | airplay
  "package": "org.mozilla.firefox",  // required for kind=app
  "title": "Firefox",        // optional; daemon prefixes "PhoneGlide — "
  "width": 1280,             // app/desktop virtual display
  "height": 900,
  "dpi": 160,
  "options": {
    "no_audio": false,
    "turn_screen_off": false,
    "stay_awake": true,
    "always_on_top": false,
    "max_size": 0,
    "bit_rate": "",
    "fullscreen": false
  }
}
```

Rules:

- `mirror`: Android `scrcpy` mirror of the main display; iOS uses `ios-mirror` automatically when driver is ios.
- `app`: Android only; launches the package on a new virtual display inside its own scrcpy window. Rotatable apps use a flex display so they reflow to any window size/shape; orientation-locked apps use a fixed display and scale upright. Requires `multi_window`.
- `desktop`: Android only; opens a new flex virtual display window.
- `ios-native` (default): iOS 27+; starts `pymobiledevice3 developer core-device display serve-vnc` (server-side libav/VideoToolbox HEVC decode) and returns a session with relative `url` `/ios-viewer.html?session=<id>`. PhoneGlide's viewer connects to `GET /api/ios-viewer/{id}/ws` (WebSocket; JPEG frames + pointer/key events) and polls `GET /api/devices/{id}/orientation` for automatic rotation. Works in browsers without HEVC WebCodecs.
- `ios-mirror`: iOS 27+; starts `pymobiledevice3 developer core-device display serve-web` on a free local port. Returns a session with `url` (e.g. `http://127.0.0.1:18080/`). Requires browser HEVC WebCodecs support.
- `airplay`: iOS fallback; starts `uxplay`.

Decoder selection for iOS CoreDevice sessions: `options.decoder` may be `"native"`, `"webcodecs"`, or `"auto"`. If omitted, the persisted `ios_decoder` setting is used (default `"native"`; `"auto"` = `webcodecs` on macOS, `native` elsewhere).

Returns the created `Session` with status 201.

### `GET /api/sessions`

Returns `{"sessions":[...]}`.

### `GET /api/sessions/{id}`

Returns one `Session`.

### `DELETE /api/sessions/{id}`

Stops the session and its process. Returns `{"ok":true}`.

### `POST /api/android/wireless`

Body `{"device_id":"android:<usb-serial>"}`. For a USB-connected Android phone: finds the phone's Wi-Fi IPv4 address, runs `adb tcpip 5555`, connects to `<ip>:5555`, saves the endpoint, and returns `{"ok":true,"wireless":true,"address":"192.168.x.x:5555","message":"..."}`. Both devices must share a Wi-Fi network or phone hotspot. While the USB cable remains plugged in, `/api/state` keeps the USB entry and hides the Wi-Fi duplicate; unplugging reveals the wireless entry.

### `POST /api/ios/wireless`

Body `{"device_id":"ios:<usb-udid>"}`. For a USB-connected iPhone: runs `pymobiledevice3 lockdown wifi-connections on`, then `pymobiledevice3 lockdown remotepairing --pair` (promptless over the trusted USB cable), waits briefly for the phone to advertise RemotePairing over Bonjour, and returns `{"ok":true,"wireless":true,"message":"..."}`. Wireless iPhones are discovered with `pymobiledevice3 remote browse` and use `--remotepairing-host <ip>:<port>` for CoreDevice commands and native mirroring. Works on the same Wi-Fi network or phone hotspot.

### `GET /api/network`

Returns local IPv4 addresses, default gateway/interface, whether a tethering interface is detected, and likely phone hotspot/tether addresses (`192.168.43.1`, `192.168.42.129`, `172.20.10.1`, `192.168.137.1`, plus the current gateway). Used by Add device → Direct connect / Enable Wi-Fi as one-tap suggestions. No network scanning is performed.

## Bluetooth (Linux/BlueZ + NetworkManager)

### `GET /api/bt/status`

```json
{
  "available": true,
  "powered": true,
  "address": "F4:28:9D:62:BF:20",
  "name": "archlinux",
  "devices": [ { "address": "AA:BB:CC:DD:EE:FF", "name": "vivo X200T", "paired": true, "connected": false } ],
  "pan": [ { "name": "phone-hotspot", "device": "bnep0", "state": "activated" } ],
  "error": ""
}
```

### `POST /api/bt/scan`

Body `{"seconds":8}` (clamped 3–20). Returns the status shape after scanning.

### `POST /api/bt/pair`

Body `{"address":"AA:BB:CC:DD:EE:FF"}`. Pairs with the device via `bluetoothctl` and trusts it. Devices may show a confirmation prompt.

### `POST /api/bt/connect`

Body `{"address":"AA:BB:CC:DD:EE:FF", "port":5555}`. Connects to the phone's Bluetooth PAN/tethering network (via NetworkManager if available), finds the phone/gateway address, then attempts ADB wireless connect on `port` (default 5555). Also updates the cached ADB endpoint. Returns `{"ok":true,"message":"...","address":"192.168.x.x:5555"}`.
