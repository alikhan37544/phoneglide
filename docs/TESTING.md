# PhoneGlide manual test plan

This is the owner-executable test plan for the hardware on hand and the hosts
we support. It is written for the MVP and for regression testing every
milestone in [ROADMAP.md](ROADMAP.md). Run the checklists in order, record
results in the regression matrix, and attach evidence for failures.

- Mark each item **PASS**, **FAIL**, **BLOCKED**, or **N/A** with the build/commit,
  host OS, device OS/build, transport, and timestamp.
- A milestone is releasable when all **P0** checks pass on the target host and
  hardware, and no failure leaks secrets or leaves orphan processes.
- Test on a trusted local network. Never paste real clipboard contents or
  personal file contents into bug reports; use the sentinel values below.

## Test hardware and hosts

| Label | Device | Platform / notes |
|---|---|---|
| `vivo` | vivo X200T | OriginOS. Wireless ADB is currently visible. Confirm Developer options and Wireless debugging stay enabled; note the current wireless-debugging IP:port before testing. OriginOS may require extra toggles for USB debugging input/control. |
| `pixel` | Xiaomi 11T Pro running custom Android 17 ("pixel") | Treat as the Android 17 test device. Record exact ROM/build. Test USB and wireless debugging. Do not assume root; PhoneGlide must work without it. |
| `iphone` | iPhone 12 mini | If updated to iOS 27+: CoreDevice `ios-mirror` path. Otherwise: AirPlay/`uxplay` fallback only. Record exact iOS version. |
| `linux` | Current Linux host with graphical session | Primary host. Needs `adb`, `scrcpy` 5.x, optional `pymobiledevice3`, `libimobiledevice`/`usbmuxd`, `uxplay`, `qrencode`, BlueZ + NetworkManager. |
| `windows` | Windows host (later) | Packaging/discovery/security smoke; run after Windows packaging lands. |
| `macos` | macOS host (later) | Packaging/discovery/security smoke; run after macOS packaging lands. |

### Environment setup

```sh
# From the repository root
make build
make test
make vet
./bin/phoneglide doctor
```

Tool overrides use environment variables from
[ARCHITECTURE.md](ARCHITECTURE.md): `PHONEGLIDE_ADB`, `PHONEGLIDE_SCRCPY`,
`PHONEGLIDE_PYMOBILEDEVICE3`, `PHONEGLIDE_DEVICE_ID`,
`PHONEGLIDE_IDEVICEINFO`, `PHONEGLIDE_UXPLAY`,
`PHONEGLIDE_BLUETOOTHCTL`, `PHONEGLIDE_NMCLI`. Use these to test missing-tool
handling without uninstalling tools.

Token location is `<config>/phoneglide/token` mode `0600` (on Linux typically
`~/.config/phoneglide/token`). For API checks:

```sh
TOKEN="$(cat ~/.config/phoneglide/token)"   # adjust path if XDG_CONFIG_HOME differs
curl -sS -H "X-PhoneGlide-Token: $TOKEN" http://127.0.0.1:17665/api/state
```

Replace `vivo` / `pixel` device IDs with the actual values from
`./bin/phoneglide devices` or `/api/state` (IDs look like
`android:192.168.1.8:43965` or `android:<serial>`; URL-encode them in API
paths). Quote IDs in the shell when in doubt.

## 1. Build, install, and doctor

Start with a clean shell in the repository root.

- [ ] `make build` succeeds and produces `./bin/phoneglide`.
- [ ] `make test` passes; `make vet` passes.
- [ ] `./bin/phoneglide doctor` runs without requiring a phone connected.
- [ ] `doctor` reports presence/absence and usable versions for: `adb`,
      `scrcpy` (5.x required for Android MVP), `pymobiledevice3`, `uxplay`,
      `qrencode`, `bluetoothctl`, `nmcli`, and iOS helpers
      (`idevice_id`/`ideviceinfo`). Optional tools being absent is reported as
      optional/info, not as a crash.
- [ ] `doctor` exits non-zero for a missing *required* MVP tool (e.g. run with
      `PHONEGLIDE_ADB=/nonexistent/adb ./bin/phoneglide doctor`); verify the
      missing tool is named and remediation is shown.
- [ ] Tool override works: point `PHONEGLIDE_SCRCPY` at the real `scrcpy` and
      confirm `doctor`/mirror use it; point it at a nonexistent path and
      confirm a clear error instead of a stack trace.
- [ ] No graphical session: launch `serve` from an SSH shell and verify the
      daemon/API still runs and mirror attempts fail with a clear "no display"
      message rather than hanging.
- [ ] `./bin/phoneglide serve --open` starts the daemon on `127.0.0.1:17665`,
      opens the tokenized URL, and the UI loads devices/state.
- [ ] Run `./bin/phoneglide serve` a second time while the first is running:
      port-in-use error is clear, and the first daemon is unaffected.
- [ ] Token file exists with mode `0600`; on Windows/macOS verify the
      equivalent per-user ACL/location when those hosts are tested.
- [ ] `SIGINT`/`Ctrl-C` stops the daemon cleanly, prints no panic, and leaves
      no child `scrcpy`/`adb`/`uxplay`/`pymobiledevice3` processes running.
- [ ] Restart the daemon: token is reused (not broken for the already-open
      workspace) and state rebuilds from live discovery.

## 2. Discovery: USB, Wi-Fi, Bluetooth

Start the daemon (`./bin/phoneglide serve --open` in one terminal) and use a
second terminal for CLI checks.

### USB

- [ ] `vivo` on USB (USB debugging on, RSA prompt accepted): appears in
      `./bin/phoneglide devices` and `/api/state` with driver `android`,
      transport `usb`, correct name/model/OS, and state `online`.
- [ ] `pixel` on USB: same checks; record the custom Android 17 OS string.
- [ ] `iphone` on USB (trusted, unlocked): appears with driver `ios`,
      transport `usb`, state `online`, plus capability notes if iOS 27+
      requirements are missing.
- [ ] Unplug and replug a USB Android device: `offline`/missing transition is
      reflected, then `online` again after refresh/reconnect; no duplicate
      device entries.
- [ ] Revoke USB debugging authorizations on the phone and reconnect:
      device reports `unauthorized` (not silently missing) and instructions
      to accept the RSA prompt. Accept the prompt and confirm it returns to
      `online`.
- [ ] Multiple devices connected at once (e.g. `vivo` wireless + `pixel` USB
      + `iphone` USB): all appear with distinct IDs and per-device metadata;
      `./bin/phoneglide devices` does not block on a slow device.

### Wi-Fi / wireless ADB

- [ ] `vivo` wireless ADB (`apex`/current endpoint on same LAN): appears with
      transport `wifi`, address `host:port`, state `online`; `doctor`/state
      discovery shows mDNS services (or notes mDNS unavailable) without
      duplicating the ADB endpoint.
- [ ] `pixel` enabled for Wireless debugging: pairing/connect flow below;
      connected device appears with transport `wifi`.
- [ ] Both phones over Wi-Fi simultaneously: independent sessions, no ID or
      state collisions.
- [ ] Reboot the phone or toggle Wireless debugging off/on: old endpoint goes
      stale/offline, new endpoint is discoverable or connectable after
      re-pairing/connecting; daemon does not claim stale device is online.
- [ ] Move host/phone to a guest or isolated Wi-Fi (AP isolation): connection
      fails with an actionable error/diagnostic; daemon does not loop
      aggressively or claim success from mDNS alone.
- [ ] Disconnect via UI or API:
      `curl -sS -X POST -H "X-PhoneGlide-Token: $TOKEN" -H 'Content-Type: application/json' -d '{"device_id":"<id>"}' http://127.0.0.1:17665/api/disconnect`
      → device leaves the online list; USB devices are not accidentally
      disconnected by a wireless disconnect action.

### Bluetooth bootstrap (Linux)

- [ ] `./bin/phoneglide bt status` reports `available:true`, adapter
      powered/address/name, known devices, and PAN interfaces when BlueZ +
      NetworkManager are present.
- [ ] From UI or API, scan for devices (`POST /api/bt/scan`, e.g.
      `{"seconds":8}`): phone appears with address/name and pairing state.
- [ ] Pair/trust the phone via `bluetoothctl`/API (`POST /api/bt/pair`):
      phone-side confirmation appears; after acceptance status shows paired.
- [ ] Enable Bluetooth tethering/PAN on the phone, then connect
      (`POST /api/bt/connect` with `address` and `port`, default 5555): host
      joins PAN, obtains an IP, and reports the discovered phone/gateway
      address; ADB wireless connect succeeds on the expected port or returns
      an explicit failure.
- [ ] Stop tethering/disconnect PAN: device goes offline cleanly; host does
      not leave a broken default route that breaks normal internet (verify
      `ip route`/internet works).
- [ ] Simulate missing BlueZ/NetworkManager via
      `PHONEGLIDE_BLUETOOTHCTL=/nonexistent` and
      `PHONEGLIDE_NMCLI=/nonexistent`: `bt status` reports
      `available:false`/clear error and other features still work.
- [ ] Bluetooth-disabled adapter: status reports powered false with a clear
      message, no crash.

## 3. Pairing

### Android Wireless Debugging pairing

- [ ] On the phone: Developer options → Wireless debugging → Pair device with
      pairing code. Run:
      `./bin/phoneglide pair-wifi <ip:pairing-port> <six-digit-code>` or use
      the UI.
- [ ] Success returns paired + connected details; the device appears online
      over Wi-Fi; `./bin/phoneglide connect-wifi <ip:connect-port>` (or UI)
      connects again after pairing.
- [ ] Wrong code: error is clear and non-destructive; phone stays unpaired;
      retry with correct code succeeds.
- [ ] Expired/closed pairing dialog: error explains that the pairing
      port/code changed and to reopen the dialog; daemon does not hang.
- [ ] Pairing port vs connect port: confirm the flow uses the pairing port
      for `adb pair` and the connect/mDNS port for `adb connect` (Android 11+
      often differs); verify on both `vivo` and `pixel`.
- [ ] Pair a second phone: first phone's stored pairing/connection is not
      overwritten or disconnected.
- [ ] QR pairing (when Milestone 2 lands): QR includes endpoint/code/protocol
      version, is single-use, expires, and pairing from the phone's scanner
      works; an expired/reused QR is rejected.
- [ ] Bluetooth pairing prompt denial/timeout: returned error is explicit and
      does not leave the adapter stuck scanning.
- [ ] Stored endpoint reconnect (when Milestone 2 lands): reboot phone, keep
      wireless debugging enabled, restart daemon → device reconnects
      automatically per backoff or shows why it cannot; "forget endpoint"
      removes it.

<a id="connection-matrix"></a>

### Connection matrix (Milestone 2 gate)

Run these once the Milestone 2 connection features land. Use the two Android
devices; record transport and endpoint for each row.

- [ ] **USB:** both phones discover/connect/mirror over USB on Linux.
- [ ] **Same-LAN Wi-Fi:** both phones connect via mDNS/pairing; survives host
      and phone Wi-Fi toggle; stored endpoint reconnects after daemon restart.
- [ ] **Phone hotspot:** host joins the phone's Wi-Fi hotspot; phone gateway
      address is discovered; ADB wireless connects on the correct port
      (Android 11+ port is not necessarily 5555).
- [ ] **Host hotspot:** phone joins host hotspot; device connects and mDNS or
      manual endpoint works when client isolation is off.
- [ ] **Bluetooth PAN:** Linux BlueZ + NetworkManager bootstrap reaches an IP
      and connects ADB; disabling tethering restores host networking.
- [ ] **IPv6:** if the LAN has IPv6, connect using a bracketed `[addr]:port`
      endpoint, verify mDNS dual-stack dedup, and confirm stored endpoint
      reconnects.
- [ ] **USB-C Ethernet:** if an adapter/device supports it, the new interface
      is detected and ADB connects over it; unsupported hardware reports a
      clear reason.
- [ ] **Negative tests:** guest Wi-Fi/AP isolation and mDNS-blocked network
      produce actionable diagnostics (no false "online"); Android 11+
      wireless debugging port change after reboot is handled by re-pair or
      stored-endpoint refresh.
- [ ] **QR pairing (when shipped):** QR contains endpoint/code/protocol
      version; scanner flow works; expired/reused QR rejected.

## 4. Mirror: open, close, reconnect

Run `./bin/phoneglide serve --open`. Launch mirror via UI or
`./bin/phoneglide mirror <device-id>`.

- [ ] Android (`vivo` USB/Wi-Fi, `pixel` USB/Wi-Fi): `mirror` opens a native
      `scrcpy` window titled with the device name; live screen updates;
      mouse/keyboard input works (respecting OEM security toggles).
- [ ] Session appears in `./bin/phoneglide sessions` and `/api/sessions`
      with kind `mirror`, state `running`, non-zero `pid`, correct
      device_id.
- [ ] Close the mirror window (window close button): session transitions to
      `exited`/`ended` with no lingering `scrcpy` process; device stays
      online; a new mirror can be opened immediately.
- [ ] Stop via UI/API (`DELETE /api/sessions/<id>`): process exits, session
      marked ended, window disappears.
- [ ] Kill the `scrcpy` process externally
      (`kill <pid>` from session details): daemon notices exit, updates
      state, does not leave session stuck `running`.
- [ ] Unplug USB / disable Wi-Fi during mirror: session ends or errors
      clearly; daemon recovers when device returns; no zombie scrcpy/zombie
      windows.
- [ ] Closing a browser tab/workspace does **not** kill the daemon or native
      mirror window; reopening the UI still shows the running session.
- [ ] Two mirrors on two different devices simultaneously: both independent;
      stopping one does not affect the other.
- [ ] Session options spot-check: `no_audio`, `turn_screen_off`, `stay_awake`
      (where supported by the driver) behave as documented; defaults do not
      break input.
- [ ] `POST /api/sessions` with missing/invalid device or unauthorized token
      returns a clear non-2xx error, not a partial session.

## 5. Multi-window app mode (Android)

Target: Android 10+ for virtual displays, Android 11+ for audio. Run each app
from the app drawer/`./bin/phoneglide apps <device-id>` and
`./bin/phoneglide app <device-id> <package>`; use packages with distinct UIs
(e.g. browser, settings, notes/maps). Verify with `vivo` and `pixel` over USB
first, then Wi-Fi.

- [ ] App drawer lists third-party apps with readable labels/icons; package
      name is the fallback if metadata is unavailable.
- [ ] Launch app A in its own window: window shows app A on a virtual display,
      independent of the phone's main screen; session kind `app`, package set,
      state `running`.
- [ ] Launch app B and app C simultaneously (3+ app windows total): each
      opens its own scrcpy window with the correct title/package, runs
      independently, and all three appear in `sessions`/API.
- [ ] In each window, basic interaction works (tap, scroll, type) without
      affecting the other windows or mirroring the main screen.
- [ ] Resize each window (drag edges/maximize/fullscreen where available):
      Android display resizes/letterboxes sensibly; UI remains usable; no
      crashes.
- [ ] Rotate the phone and/or resize to a portrait-like window: app layout
      adapts; input coordinates remain accurate; no black frame or stuck
      orientation.
- [ ] Close each app window independently (window close button, UI stop,
      `DELETE /api/sessions/<id>`): only that session/process exits; other
      windows stay running and usable.
- [ ] Audio: play media in one app window on Android 11+; audio is forwarded
      as expected (or clearly absent on Android 10 per capability note)
      without breaking other windows; `no_audio` option disables it.
- [ ] Screen off (`turn_screen_off` or power button/lock): app windows keep
      updating/accepting input as permitted by device/OEM settings; document
      OEM restrictions if the phone pauses virtual displays.
- [ ] Lock phone with PIN/biometric while app windows are open: expected
      behavior is documented (windows may pause/blank when locked); unlocking
      restores them; no daemon crash or stuck session. Banking/DRM screens
      show protected content as blank/unavailable, never a bypass.
- [ ] Stop the phone's Wi-Fi/USB during app windows: sessions error/exit
      cleanly; on reconnect new windows can be opened.
- [ ] Stop the daemon (`Ctrl-C`/Quit) with 3+ app windows open: **all**
      child `scrcpy` windows/processes terminate; phone virtual displays are
      released; no orphan processes remain (`pgrep -af scrcpy` empty).
- [ ] `desktop` session kind opens a blank virtual display window when
      requested; closing it follows the same independent cleanup rules.
- [ ] Performance sanity: opening 3 app windows doesn't freeze the daemon
      HTTP API (`/api/state` still responds promptly) or consume runaway
      CPU/memory; record observations for slow devices.

## 6. Files

Use a harmless test directory on the phone (e.g. `/sdcard/Download/PhoneGlideTest`)
and a small test file plus a larger file.

- [ ] `GET /api/devices/<id>/files?path=/sdcard` (or UI file browser) lists
      directories/files with name, path, dir flag, size, modified time.
- [ ] Navigate into directories and back; invalid/nonexistent path returns a
      clear error, not an empty list.
- [ ] Upload a file (`PUT /files?path=...&name=...` or UI): appears in the
      listing with correct size; file opens on the phone; overwrite behavior
      is documented/consistent.
- [ ] Download a file (`GET /files/download`): bytes match original
      (checksum), `Content-Disposition` includes filename.
- [ ] Delete a file and an empty directory: removed on phone and from
      listing; deleting a nonexistent path returns a clear error.
- [ ] Path traversal attempts (`path=/sdcard/../../etc/passwd`, encoded
      variants, `name=../x`) are rejected or contained by validation; test
      via API and record response.
- [ ] Filenames with spaces/unicode and shell metacharacters (`;`, `$(...)`,
      quotes) upload/download/delete correctly; no shell interpretation,
      no command execution (verify on phone).
- [ ] Large upload/download (e.g. 100–500 MB): stays responsive, progress is
      shown where implemented, cancellation leaves no partial destination
      file (Milestone 1) and doesn't corrupt existing files.
- [ ] Files while another file operation/session is running: operations are
      independent and daemon remains responsive.
- [ ] Disconnect device mid-transfer: clear error, partial temp cleaned up,
      no daemon crash.
- [ ] iOS files: `capabilities.files` is honestly `false` when unsupported;
      when implemented (Milestone 3), test AFC listing/upload/download on
      `iphone` with the same safety checks.

## 7. Clipboard

- [ ] Set text from desktop to Android (`POST /api/devices/<id>/clipboard`
      `{"text":"PG-CLIP-<timestamp>"}`): paste on phone yields exactly that
      text.
- [ ] Get clipboard from Android (`GET /api/devices/<id>/clipboard`): shows
      text copied on phone; JSON escapes newlines/unicode correctly.
- [ ] Sentinel check: copy a unique sentinel on phone and set another from
      desktop; grep daemon logs for both sentinels → absent. Clipboard text
      must not appear in logs, session metadata, or process command lines.
- [ ] Empty/non-text or large clipboard content: no crash; behavior and
      limits documented; newline/emoji preserved.
- [ ] Clipboard on iOS: capability is `false` for CoreDevice/AirPlay paths
      (or explicitly reported where supported); UI does not call an
      unsupported endpoint silently.
- [ ] Clipboard access requires the API token; unauthorized request rejected.

<a id="ios-27-coredevice-mirror"></a>

## 8. iOS 27+ CoreDevice mirror: requirements and failures

Use `iphone` (iPhone 12 mini). Confirm its iOS version first. On iOS <27 the
CoreDevice path should be reported unavailable and only AirPlay offered.

Prerequisites to set up the happy path: `pymobiledevice3` installed
(`PHONEGLIDE_PYMOBILEDEVICE3` if needed), USB cable, phone unlocked and
trusted, Developer Mode enabled, matching Developer Disk Image mounted
(`pymobiledevice3 mounter auto-mount`), `usbmuxd` available.

- [ ] Happy path: `./bin/phoneglide devices` shows `ios:<udid>` with name,
      model, iOS version, transport `usb`; `doctor` and device capabilities
      show requirements satisfied.
- [ ] `ios-mirror` session starts (`POST /api/sessions` kind `ios-mirror` or
      `./bin/phoneglide mirror <ios-id>`): session returns non-empty localhost
      `url` and port, state `running`; opening the URL in a browser shows the
      live phone screen; input/control works as supported by this path.
- [ ] Only localhost access: the `serve-web` URL is reachable from the host,
      and not exposed on `0.0.0.0` (check listening sockets/firewall).
- [ ] Stop session: session ends, child `pymobiledevice3` process exits, port
      is released; next session gets a working (possibly new) port.
- [ ] Start two iOS mirror sessions sequentially and then in parallel on the
      same device: ports do not collide; behavior of parallel sessions is
      either supported independently or rejected with a clear error.
- [ ] Unplug USB during session: session state reflects error/exit, daemon
      stays healthy; replug/restart session recovers.
- [ ] Lock phone / disconnect/reconnect USB: note whether mirror requires
      unlock/trust again; UI should say what is needed.

Failure checks (reset each condition and confirm an actionable error, no
silent failure, no daemon crash):

| Condition | How to induce | Expected |
|---|---|---|
| `pymobiledevice3` missing | `PHONEGLIDE_PYMOBILEDEVICE3=/nonexistent/pymobiledevice3 ./bin/phoneglide serve` (or hide from PATH) | Capability/doctor says tool missing; `ios-mirror` returns clear error naming the missing tool; discovery/AirPlay still work |
| Untrusted host | On the "Trust This Computer" prompt choose "Don't Trust" (or reset trust via the phone's trust settings) | Device shows unauthorized/untrusted with instruction to unlock, tap Trust, reconnect; no empty viewer |
| Developer Mode off | Settings → Privacy & Security → Developer Mode off (requires restart confirm) | Capability note/mirror error says Developer Mode required; other iOS info still reported |
| DDI missing/wrong | Unmount/use fresh iOS version without matching DDI (`pymobiledevice3 mounter list`/device detail) | Error explains Developer Disk Image not mounted; shows `pymobiledevice3 mounter auto-mount` guidance; PhoneGlide does not download/redistribute DDI |
| iOS < 27 | Use pre-27 iOS (or simulate by disabling path in test setup if separate device unavailable) | `ios-mirror` rejected as unsupported with iOS version; AirPlay offered instead |
| Device not unlocked | Lock phone before starting | Clear "unlock device" error; no hang |
| Port/process failure | Occupy port or break the serve-web command via override/test hook | Session state `error` with stderr summary (no secrets), process cleaned up |
| Wi-Fi only / no USB | Unplug USB, connect over LAN if CoreDevice Wi-Fi is available | Treated as experimental/unavailable per capability note; guidance to use USB for reliable mirroring |
| `usbmuxd` missing/stopped | Stop `usbmuxd` service | Discovery degrades with clear tool/service error; Android paths unaffected |

## 9. AirPlay fallback (older iPhone / optional)

Prerequisites: `uxplay` installed (`PHONEGLIDE_UXPLAY` override), host and
iPhone on same LAN, firewall allows AirPlay/mirroring ports, graphical session
available.

- [ ] With CoreDevice unavailable/unsupported, device capabilities offer
      `airplay`; starting an `airplay` session launches a supervised `uxplay`
      process and session appears as kind `airplay`, state `running`.
- [ ] On iPhone Control Center → Screen Mirroring, the host/uxplay receiver
      appears; connecting shows the phone screen in the uxplay window.
- [ ] Audio: phone audio plays through host while mirroring (subject to
      uxplay/OS audio setup).
- [ ] Explicitly confirm **passive** behavior: no touch/keyboard input from
      desktop to phone, and UI does not expose control for AirPlay sessions.
- [ ] DRM/protected video (e.g. streaming service playback) is black/refused
      and not bypassed; UI states protected content limitation.
- [ ] Stop AirPlay session from PhoneGlide and from iPhone: uxplay process
      exits, session ends, port/window released; no orphan uxplay.
- [ ] Deny/missing local network or firewall block on phone/host: receiver
      doesn't appear; PhoneGlide logs/doctor mention network/firewall
      requirements; no crash.
- [ ] `uxplay` missing: `airplay` capability false/error names `uxplay` and
      install guidance; Android/iOS discovery unaffected.
- [ ] Start/stop AirPlay twice: second start works (no stuck receiver name or
      port conflict).

<a id="security-checklist"></a>

## 10. Security checklist

Run with a sentinel value unique to the session (e.g.
`PG-SENTINEL-20261231-XYZZY`) placed in clipboard, a test file, and app text.
Record evidence.

### Network exposure

- [ ] While daemon runs, `ss -ltnp` (Linux) shows the API bound to
      `127.0.0.1:17665` (or chosen port), **not** `0.0.0.0`/`::`; test from a
      second machine on the LAN that `curl http://<host-ip>:17665/api/state`
      fails/refuses.
- [ ] iOS `serve-web` session URL binds localhost only; companion/preview
      listeners do not expose an unauthenticated port on the LAN.
- [ ] Changing `--open`/browser origin works only with the tokenized URL;
      API requests without a token return 401/403 (or documented non-2xx),
      including `/api/state`, `/api/sessions`, `/files`, `/clipboard`.

### Authentication and tokens

- [ ] Request with missing token, empty token, and wrong token all fail
      (including `POST /api/sessions` and file mutations).
- [ ] Request with `X-PhoneGlide-Token` header succeeds; `?token=` works for
      initial browser bootstrap/download and is rejected when wrong.
- [ ] Token file is `0600` (and not world-readable); token isn't printed by
      `doctor`, daemon startup logs, session API responses, or child process
      command lines (`ps` check).
- [ ] UI stores token in `sessionStorage`, not `localStorage`/cookies; log
      out/close tab clears it; check browser devtools.
- [ ] Restart daemon: existing token still works; deleting/rotating token
      file invalidates old token and UI re-auth works via `--open`.
- [ ] CORS/CSRF check: a random web page cannot read `/api/state` without
      the token; no wildcard `Access-Control-Allow-Origin` with credentials.

### Content and logging hygiene

- [ ] Put `PG-SENTINEL...` in clipboard (both directions), upload a text file
      containing it, type it into an app on the phone, and copy a
      notification containing it (if notifications exist): grep daemon logs,
      `doctor` bundle, state JSON, and session metadata for the sentinel →
      **zero matches**; file *names* may appear in file listings, file
      *contents* must not appear in logs.
- [ ] Error messages for failures do not echo clipboard/file bodies, tokens,
      or full command lines containing secrets.
- [ ] Logs/state contain no private keys or pairing records copied from
      adb/usbmuxd/BlueZ; inspect config dir and daemon JSON.
- [ ] Daemon does not invoke a shell: filenames/arguments with shell
      metacharacters (tested in Files) cause no execution; process list shows
      argument-array invocation.

### Filesystem and API validation

- [ ] Path traversal (`../`, URL-encoded, absolute paths outside allowed
      root) rejected for files list/upload/download/delete.
- [ ] Method/body validation: malformed JSON, unknown driver/kind, missing
      `package` for app, invalid session id → clear non-2xx error, no crash.
- [ ] `DELETE` of another session while one runs affects only the target;
      revoked/invalid token cannot stop sessions.
- [ ] External tool override to a malicious/missing path is handled as a
      normal failure (no shell interpolation of tool path).
- [ ] Unauthorized device connect/pair/disconnect/bt requests rejected.

### Process and cleanup

- [ ] Stop daemon with active mirror + 3 app windows + iOS/AirPlay session:
      every child process exits (`pgrep -af 'scrcpy|uxplay|pymobiledevice3'`
      shows none); phone virtual displays closed/released.
- [ ] Crash/force-kill daemon (`kill -9`): children are expected to be
      cleaned up by supervisor logic on next start or OS session end; record
      any orphans and verify next start reconciles state (no phantom running
      sessions).
- [ ] Browser workspace can't invoke arbitrary host commands via API
      (no command/exec endpoint, path containment holds).

## 11. Regression matrix template

Copy this table into the test record for each milestone/release. One row per
device/transport combination; use short PASS/FAIL + issue link.

| Date / build | Host | Device | OS/build | Transport | Discovery | Pair | Mirror | Multi-window | Files | Clipboard | iOS req/AirPlay | Security | Notes |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 2026-__-__ / `<commit>` | Linux | vivo X200T | OriginOS `<ver>` | USB | | | | | | | N/A | | |
| 2026-__-__ / `<commit>` | Linux | vivo X200T | OriginOS `<ver>` | Wi-Fi | | | | | | | N/A | | |
| 2026-__-__ / `<commit>` | Linux | vivo X200T | OriginOS `<ver>` | Bluetooth PAN | | | | | | | N/A | | |
| 2026-__-__ / `<commit>` | Linux | Xiaomi 11T Pro ("pixel") | Android 17 `<ROM/build>` | USB | | | | | | | N/A | | |
| 2026-__-__ / `<commit>` | Linux | Xiaomi 11T Pro ("pixel") | Android 17 `<ROM/build>` | Wi-Fi | | | | | | | N/A | | |
| 2026-__-__ / `<commit>` | Linux | iPhone 12 mini | iOS `<ver>` (27+ CoreDevice) | USB | | N/A | | N/A | | N/A | | | |
| 2026-__-__ / `<commit>` | Linux | iPhone 12 mini | iOS `<ver>` (older AirPlay) | LAN | | N/A | | N/A | N/A | N/A | | | |
| 2026-__-__ / `<commit>` | Windows | `<device>` | `<ver>` | USB/Wi-Fi | | | | | | | | | |
| 2026-__-__ / `<commit>` | macOS | `<device>` | `<ver>` | USB/Wi-Fi | | | | | | | | | |

Minimum gate rows before an MVP release: `vivo` USB + Wi-Fi, `pixel` USB +
Wi-Fi, `iphone` iOS 27+ USB (or documented BLOCKED if unavailable) and AirPlay
fallback, plus the full security checklist on Linux. Record `BLOCKED` with the
reason (e.g. iOS not updated) rather than leaving blank.

<a id="companion-app-test-checklist"></a>

## 12. Companion apps test checklist (after Milestone 4 lands)

Run only once companion builds exist; until then mark N/A. Full design and
expected behavior are in [COMPANION_APPS.md](COMPANION_APPS.md).

### Android companion (vivo and pixel)

- [ ] Fresh install: onboarding explains each permission with rationale;
      denied permissions remove only the related capability.
- [ ] Pairing via QR, manual code, and (if implemented) BLE/NFC; expired/
      reused code rejected; wrong SAS/fingerprint aborts with warning; paired
      device shows correct stable ID and capabilities.
- [ ] Re-pair/TOFU: changing daemon fingerprint requires confirmation; unpair
      deletes keys/tokens on both sides; revoked pairing denies reconnection.
- [ ] Screen mirror: MediaProjection consent prompt appears; starting/
      stopping works; ongoing notification visible; rotation/resize correct;
      lock/protected (`FLAG_SECURE`/banking/DRM) content not bypassed.
- [ ] Kill switch (in-app and notification): capture, input, audio, and
      active session stop immediately; daemon marks session ended; restart
      requires fresh consent.
- [ ] Input via AccessibilityService (if shipped): works only during active
      session after explicit grant; revoking accessibility in settings stops
      input; view-only mode works without it. Record Play policy status.
- [ ] Clipboard get/set: foreground/user-triggered only; sentinel absent from
      logs.
- [ ] Files via SAF: user-selected tree only; upload/download/delete obey
      grants; cancellation cleans partial files; no `MANAGE_EXTERNAL_STORAGE`.
- [ ] Notifications (opt-in): enabling listener + app grant streams filtered
      notifications with content-redaction default; disabling stops stream;
      sentinel content absent from logs; notification history not persisted.
- [ ] Share target: share text/file from another app to PhoneGlide; desktop
      prompts accept/reject; transfer completes and lands only in chosen
      folder; rejecting deletes pending transfer.
- [ ] Background/foreground: backgrounding app during active capture follows
      foreground-service rules; swiping/stopping service ends session;
      battery-optimization killed process reconnects only after user/UI
      action; no invisible background capture.
- [ ] ADB fallback: device connected via both companion and ADB shows
      capability differences clearly; multi-window still available through
      ADB path when selected.

### iOS companion (iPhone 12 mini, TestFlight build)

- [ ] Fresh install: local network permission explained and requested;
      denial gives clear error and no false "connected" state.
- [ ] Pairing via QR/manual code; expired/reused rejected; new daemon
      fingerprint requires confirmation; unpair works.
- [ ] Foreground mirror/broadcast: ReplayKit broadcast is user-started from
      Control Center/picker, visible system indicator, stops from system
      indicator or app; extension exits cleanly; daemon session ends.
- [ ] Backgrounding app: capture stops/suspends per iOS rules; UI explains
      that no background daemon exists; returning requires restart.
- [ ] Capabilities: input/control, notifications, SMS/iMessage, background
      sync, and arbitrary filesystem access all report `false`; UI does not
      offer them. Confirm no private API or notification mirroring exists.
- [ ] Files/photos: user picks files/photos explicitly; transfer goes only
      to chosen desktop folder; share extension with large item shows
      progress or clear limitation; cancel cleans up.
- [ ] Clipboard: foreground-only user-triggered action; no polling.
- [ ] Kill switch: stops broadcast/session immediately; daemon state updates.
- [ ] TestFlight/App Review notes checked: usage strings accurate, no
      misleading background/remote-control claims.

## 13. Windows and macOS smoke checklist (later hosts)

Repeat the full checklist sections applicable to each host and confirm:

- [ ] `make build`/release artifact starts; `doctor` checks platform tools,
      graphical session, firewall/localhost binding, and helper paths.
- [ ] Token location/ACL is per-user and not world-readable; API still binds
      `127.0.0.1`.
- [ ] USB discovery works with platform tooling (`adb`, usbmuxd/Apple
      Mobile Device Support); Wi-Fi discovery/pairing works with firewall
      prompts handled.
- [ ] Mirror and multi-window app mode open/close/reconnect and daemon exit
      cleanup pass with no orphan processes.
- [ ] Bluetooth bootstrap behavior is either implemented and tested or
      reports a clear unsupported-platform message.
- [ ] Security checklist (bind, token, sentinel logs, cleanup) passes.
- [ ] Packaging/signing (Windows installer/zip, macOS notarized app) installs
      on a clean user account and uninstalls without leaving daemon processes
      or secrets.

## Defect report template

Include: build commit, host OS/version, device label + OS/build, transport,
exact CLI/API command or UI steps, expected vs actual, session/device IDs,
relevant log excerpt with secrets/content redacted, screenshots/recording,
whether it reproduces after daemon restart/phone reconnect, and any orphan
processes left behind (`pgrep -af 'scrcpy|uxplay|pymobiledevice3|phoneglide'`).
