# PhoneGlide roadmap

This roadmap moves PhoneGlide from the current MVP contract to the full
"one desktop, every phone" product. It is written to be executed: every
milestone has a scope, a definition of done, and testing gates. Dates are
deliberately omitted; milestones are sequential and can overlap only when the
testing gates of the earlier milestone stay green.

> **Status (PhoneGlide 1.1.2):** PhoneGlide 1.0.0 shipped the local daemon,
> web UI, Tauri shell, Android mirroring/app windows, iOS 27+ CoreDevice
> mirroring, and packages for Linux, Windows, and macOS. Version 1.1.2 focuses
> on trust, reliability, remembered-device reconnect, Android quality updates,
> and UI/accessibility polish. The milestone sections below remain the full
> product roadmap: shipped items are called out in their section, and open
> items are tracked in [ACTION_PLAN.md](ACTION_PLAN.md). Check items off only
> when the definition of done and testing gate pass on the hardware in
> [TESTING.md](TESTING.md).

## Shipped in 1.1.2 — reliability, reconnect, and quality updates

- **Security/trust hardening:** loopback-only `serve` by default (explicit
  `--allow-remote` opt-in), token no longer logged, one-time browser bootstrap
  tickets, fragment-based token handoff, query tokens limited to safe reads/WS,
  Origin checks for mutations, security headers/CSP, `Handler()` auth wrapper,
  JSON 404/405 fallback for unknown API routes.
- **Token/config hygiene:** existing token files repaired to `0600`, atomic
  temp-file writes with sync for tokens/settings, executable/permission checks
  for tool overrides, minimum `PHONEGLIDE_TOKEN` length.
- **Android mirror quality updates:** changing **Mirror quality** now restarts
  active Android scrcpy windows with the new `--max-size`, `--video-bit-rate`,
  and `--max-fps` arguments instead of only applying to future windows; the
  active window is reused when quality is unchanged.
- **Remembered devices and reconnect:** saved wireless endpoints are persisted,
  retried on startup, on Refresh, and in a background loop; if a phone's
  Android wireless-debugging port changed, matching mDNS services on the same
  host are used and the saved endpoint is updated. The UI shows offline saved
  endpoints under **Remembered** and in Add device → Direct connect. iOS
  RemotePairing discovery now uses Bonjour on every platform and refreshes its
  cache during Enable Wi-Fi.
- **Lifecycle and launch fixes:** atomic session launch reservation prevents
  duplicate windows, process groups and `WaitDelay` clean up child sessions,
  failed launches return errors instead of HTTP 201 success, startup failure
  reasons are preserved, and the desktop shell asks the daemon to shut down
  gracefully before falling back to killing it.
- **iOS capability honesty:** AirPlay-only iPhones now report a usable mirror
  fallback when UxPlay is installed, feature toggles gate iOS control/apps/
  audio paths, unknown versions no longer fabricate `27+`, and CoreDevice
  requirements are checked before advertising capabilities.
- **First-run and UX polish:** clearer empty/error states, remembered devices
  UI, mobile overlay accessible labels, safer modals/iframes, focus and
  contrast fixes, Sticker Book z-index/skip-link fixes, and iOS viewer/token
  bootstrap support.
- **Release engineering:** version 1.1.2; release notes and docs updated.

## Remaining roadmap focus (next planned milestones)

The highest-priority open items are tracked in [ACTION_PLAN.md](ACTION_PLAN.md):
automatic updates and signed/notarized releases, Windows/macOS CI and
packaging smoke tests, clipboard/screenshot UI actions, drag-and-drop uploads,
companion apps, notification mirroring, and deeper VNC/streaming hardening.

## Principles

- **Local-first.** No account, no cloud relay required for core features.
  Optional remote access, if ever added, must be opt-in and end-to-end
  encrypted.
- **No root, no jailbreak, no DRM bypass.** PhoneGlide uses documented or
  user-consented platform APIs and developer/debug interfaces. It does not
  break app sandboxes or content protection.
- **Driver + capability model.** The daemon exposes one device/session API
  regardless of whether a device is reached through ADB, usbmuxd/CoreDevice,
  AirPlay, or a future companion app. Capabilities advertise what actually
  works; the UI never promises a feature the driver cannot deliver.
- **Consent is explicit and revocable.** Pairing, screen capture, input
  control, clipboard, files, and notifications are separate grants where the
  platform allows it. A global kill switch stops capture and input.
- **External tools stay external.** `adb`, `scrcpy`, `pymobiledevice3`,
  `libimobiledevice`, `uxplay`, BlueZ, and NetworkManager are resolved from
  `PATH` (overridable by environment variables) and remain under their own
  licenses. PhoneGlide does not bundle Apple Developer Disk Images.

## Current MVP (baseline milestone)

The MVP is the smallest useful local companion on a Linux host with the
owner's Android and iOS devices. It establishes the daemon, API, and session
model that all later work builds on.

### Scope

- **Daemon** (`phoneglide serve`): device discovery/state cache, session
  manager, localhost HTTP API with per-user token, no shell invocation,
  child-process cleanup on exit.
- **Web UI**: device list, capabilities, sessions, app drawer, files, and
  connection panels; token bootstrap via `--open`; browser workspace panels
  stay open independently of native windows.
- **Android via ADB + scrcpy 5.x**: USB discovery, main-display mirror,
  multi-window app mode (`--new-display --flex-display --render-fit=letterbox --start-app`), desktop
  virtual display, screenshots, app list/launch, file list/upload/download/
  delete, clipboard get/set.
- **iOS 27+ mirror via `pymobiledevice3` CoreDevice**: discovery through
  usbmuxd, `serve-web` session exposed as a localhost URL, capability notes
  for Developer Mode and Developer Disk Image requirements.
- **AirPlay fallback**: optional `uxplay` passive mirroring/audio for older
  iPhones; no remote control, no DRM video.
- **Connections**: USB ADB; wireless ADB via mDNS and pairing code
  (`adb pair`, `adb connect`); Linux Bluetooth bootstrap using BlueZ +
  NetworkManager to join phone tethering/PAN and then connect ADB.
- **Safety basics**: API bound to `127.0.0.1`, token stored `0600`, logs omit
  clipboard/notification/file contents, argument-array process execution,
  device-path validation.

### Definition of done

- `make build`, `make test`, and `make vet` pass on Linux.
- `phoneglide doctor` reports every required/optional tool and exits
  non-zero only for missing MVP-required tools.
- A USB Android device and a wireless-debugging Android device can be
  discovered, mirrored, opened in app windows, and disconnected using only
  the documented API/CLI.
- An iOS 27+ device can be discovered and, when Developer Mode + DDI are
  present, opened in an `ios-mirror` session; missing requirements return
  actionable capability notes, never a silent failure.
- `uxplay` fallback starts and stops as a supervised session when installed.
- Linux Bluetooth bootstrap works on at least one Android phone hotspot; on
  hosts without BlueZ/NetworkManager it degrades to a clear unavailable
  message.
- The security checklist in [TESTING.md](TESTING.md#security-checklist)
  passes.

### Testing gate

Manual checklist rows for install/doctor, discovery (USB/Wi-Fi),
mirror open/close/reconnect, 3-app multi-window mode, files, clipboard, iOS
requirements, AirPlay fallback, and security in
[TESTING.md](TESTING.md). No milestone may ship with a regression in the
MVP checklist.

## Milestone 1 — Hardening the MVP

Make the existing paths dependable across real devices and host platforms
before adding new connection or device types.

### Scope

- **Device matrix:** explicitly test and document vivo OriginOS, Xiaomi
  HyperOS/custom Android 17, Samsung, Pixel/AOSP, and iPhone 12 mini on both
  iOS 27+ and pre-27; record OEM toggles (USB debugging, USB debugging
  security settings, install via USB, background popups).
- **Reconnect and lifecycle:** detect USB unplug/replug, Wi-Fi roam, ADB
  unauthorized/offline transitions, and scrcpy process exit; reconcile
  session state without leaking orphan processes; exponential backoff for
  reconnect polls; clean daemon shutdown on SIGINT/SIGTERM.
- **Multi-device:** concurrent discovery, sessions, and operations for
  several devices; per-device locking; stable IDs; clear per-device errors;
  no global state collisions (e.g. session titles and temp ports).
- **Packaging:** Linux (tarball + distro package/AppImage candidate),
  Windows (zip + signed installer candidate), macOS (universal binary +
  notarized `.app`/DMG candidate) with a bundled UI asset and runtime-tool
  discovery. External tools remain separate dependencies with clear install
  instructions and `doctor` diagnostics.
- **Virtual camera/audio:** evaluate host virtual camera (Linux v4l2loopback,
  Windows virtual camera, macOS Camera Extension) and virtual audio devices
  for using the phone as a webcam/mic; ship only if driver integration is
  stable and clearly opt-in. Otherwise document OS-level alternatives.
- **Clipboard and files:** clipboard sync as an explicit action (not a silent
  background loop); size limits, binary safety, atomic upload, progress and
  cancellation for large files; file support extended to iOS AFC where
  `pymobiledevice3`/libimobiledevice is available.
- **App metadata:** resolve app icons and human labels through ADB package
  manager metadata (cached, invalidated on package changes); fall back to
  package name when labels/icons are unavailable.
- **Logs and doctor:** structured daemon logs with rotation, redaction, and
  a diagnostic bundle (`doctor`) covering tools/versions, platform privileges,
  network interfaces, port/token state, and recent session exit codes.
  Logs must never include clipboard, notification, or file contents.

### Definition of done

- A 30-minute soak with plug/unplug, Wi-Fi toggle, and killing scrcpy
  externally leaves no orphan child processes and reaches correct state.
- Three devices (one USB, one wireless, one iOS) are managed concurrently
  without cross-device errors.
- Build artifacts exist for Linux, Windows, and macOS and run `doctor` and
  `serve` on clean machines with documented tool prerequisites.
- Icons and labels appear for installed third-party apps on the Android test
  devices; missing metadata degrades to package names.
- Files up to the documented limit upload/download reliably with progress and
  cancellation; failed uploads leave no partial file in the destination.
- `doctor` output is sufficient for a contributor to diagnose a missing tool,
  permission issue, or port conflict without reading source code.

### Testing gate

Full [TESTING.md](TESTING.md) regression matrix on vivo X200T and the Xiaomi
11T Pro ("pixel"), iOS requirement/failure matrix on iPhone 12 mini, plus the
new Windows and macOS smoke checklist. Packaging artifacts are installed and
tested on clean VMs/users, not only the build machine.

## Milestone 2 — Universal connections

Make getting a device onto the LAN/host painless while being honest about
network topologies where direct connections are impossible.

### Scope

- **QR pairing:** generate a QR (with `qrencode` if available, otherwise
  render in the web UI) that carries the daemon's endpoint, pairing port/code
  or one-time token, and protocol version. Scanner support can start with
  Android Wireless Debugging's built-in QR scanner and later the companion
  app.
- **mDNS discovery:** browse `_adb-tls-connect._tcp`, `_adb-tls-pairing._tcp`,
  and future companion service types; deduplicate services against ADB
  endpoints; show service name, address, and freshness; handle multiple
  interfaces and `.local`/IPv6 addresses.
- **Wi-Fi hotspot:** guide and verify the phone-hotspot topology (host joins
  phone hotspot or phone joins host hotspot), discover the phone gateway
  address, and connect with the correct port. Distinguish Android 10 and
  older port 5555 behavior from Android 11+ wireless-debugging ports.
- **Bluetooth PAN:** keep Linux BlueZ + NetworkManager path; add macOS
  (CoreBluetooth/Network framework or documented OS tethering) and Windows
  (documented OS Bluetooth PAN/`netsh`/WinRT where feasible) adapters where
  they can be implemented without privileged drivers. Bluetooth is a
  bootstrap to get an IP connection, not a screen transport.
- **Stored endpoints:** persist the last known wireless ADB endpoint per
  device (address, port, transport, last seen) and attempt reconnect with
  backoff; never store pairing private keys; allow forget/prune. **Shipped in
  1.1.2:** saved endpoints reconnect at startup, on Refresh, and on a 15-second
  background retry; stale Android wireless-debugging ports are refreshed from
  mDNS on the same host; remembered offline endpoints are listed in the UI.
  Explicit Forget and persisted iOS wireless device records are now included
  with the Windows pairing/refresh fixes. **Still open:** per-device last-seen
  UI metadata and richer iOS unpairing.
- **Android mirror quality updates:** Auto/Adaptive keeps full native size on
  USB and Wi-Fi (no `--max-size` cap), so wireless windows scale like USB;
  explicit profiles restart active Android scrcpy windows with the updated
  `--max-size`/`--video-bit-rate`/`--max-fps` arguments. Quality is selectable
  from the hero bar, active session cards, Apps panel toolbar, and Features.
  **Shipped in 1.1.2.**
- **Android 11+ wireless debugging quirks:** pairing port differs from
  connect port; ports change after reboot/toggling; "Wireless debugging"
  must stay enabled; mDNS may be blocked on some networks; keep explicit
  pairing and connect flows separate.
- **IPv6:** parse `[addr]:port` endpoints end to end (CLI, API, ADB), pass
  bracketed addresses correctly, handle link-local scope IDs, and test
  dual-stack hosts.
- **Corporate Wi-Fi / AP isolation:** detect obvious failure modes (client
  isolation, mDNS blocked, different subnets) and explain them in `doctor`
  and connection errors. Offer USB, phone hotspot, or USB-C Ethernet
  (where supported) as workarounds instead of suggesting insecure network
  changes.
- **USB-C Ethernet:** support Android devices exposing Ethernet/RNDIS over
  USB-C adapters or tethering; discover the new interface/address, connect
  ADB, and surface it as transport `usb`/`wifi` with an explanatory detail.

### Definition of done

- Wireless debugging pairing succeeds repeatedly after rebooting the phone
  and after the port changes, using either UI, CLI, or QR bootstrap.
- Discovery shows mDNS services and deduplicates correctly on a dual-stack
  host; IPv6 loopback and LAN endpoints connect.
- Hotspot and Bluetooth PAN bootstrap produce a working ADB connection on
  Linux; unsupported hosts report a precise reason and manual fallback.
- Stored endpoints reconnect automatically when the device reappears, and
  "forget endpoint" removes them.
- Diagnostics identify AP isolation and mDNS-blocked networks with actionable
  guidance and do not claim a connection exists when only mDNS was seen.

### Testing gate

Connection matrix in [TESTING.md](TESTING.md#connection-matrix): wired USB,
same-LAN Wi-Fi, Android 11+ wireless debugging, phone hotspot, host hotspot,
Bluetooth PAN, IPv6 (if network available), and an isolated/guest Wi-Fi
negative test. Repeat pairing/connect after phone reboot and Wi-Fi toggle.

## Milestone 3 — iOS breadth and honest limits

Broaden iOS support without overstating what Apple's platform permits.

### Scope

- **iOS 27+ CoreDevice path:** `pymobiledevice3` discovery, Developer Mode
  detection, Developer Disk Image status and auto-mount guidance, `serve-web`
  mirroring/control over USB as the reliable path; Wi-Fi CoreDevice labeled
  experimental with clear warnings and fallback to USB. Never bundle or
  redistribute Apple Developer Disk Images; surface mount errors and require
  the user to supply/mount them through Apple's tooling/`pymobiledevice3`.
- **Older iOS AirPlay path:** UxPlay passive mirroring/audio, documented
  limitations (no touch/keyboard injection, DRM/HDCP content black or
  refused, AirPlay receiver discovery/credentials), clean start/stop, and
  requirement checks.
- **WebDriverAgent fallback:** optional experimental path for UI automation
  on devices where WDA signing is available; requires user-provided signed
  WDA, tolerates disconnects, and is never required for base mirroring.
  Clearly marked as not App Store/consumer-friendly and subject to Apple
  signing expiry.
- **Files/photos/backup:** read-only and transfer paths via libimobiledevice/
  `pymobiledevice3` (AFC, `idevicebackup2`), including explicit "backup now"
  with local destination selection, progress, cancellation, and clear
  encryption/passphrase handling (never store the backup password in logs or
  plaintext config). Photo import via AFC where accessible; otherwise
  document OS/photo-app limitations.
- **Multi-display / foldables:** detect added displays/rotation on Android
  (and iOS where exposed), expose display selection and per-display windows
  for virtual displays; handle foldable posture/resize events without
  crashing sessions.
- **Camera/mic restrictions:** document Android camera/mic redirection
  limits (permissions, foreground requirements, OEM blocks, virtual camera
  availability) and iOS restrictions (no general third-party camera/mic
  capture from a desktop host; CoreDevice/WDA scope; camera not available via
  mirror APIs). Offer OS-level Continuity/Camera alternatives rather than
  claiming unsupported capture.
- **Banking/DRM apps:** detect and explain black/secure windows
  (`FLAG_SECURE`, DRM, protected surfaces); never attempt bypass. UI should
  show "protected content not capturable" instead of retrying or degrading.
- **No notification/SMS/iMessage mirroring on iOS:** this is a hard platform
  boundary, not a backlog item. Third-party iOS apps cannot enumerate or
  read Notification Center notifications, SMS/iMessage databases, or
  Messages content; there is no public API equivalent to Android's
  NotificationListenerService. On-device Shortcuts/Share extensions can
  share a specific item only with explicit user action, not mirror a stream.
  Do not build or market hidden workarounds.

### Definition of done

- On iPhone 12 mini with iOS 27+, USB `ios-mirror` works with a documented
  step-by-step setup; each failure mode (untrusted, Developer Mode off, DDI
  missing, wrong iOS, `pymobiledevice3` missing, port in use) yields a
  specific message and remediation.
- On pre-27 iOS, AirPlay fallback starts/stops reliably and states its
  passive/no-DRM limitations in UI and docs.
- File/backup operations have explicit destinations, progress, cancellation,
  and cleanup of partial artifacts.
- `FLAG_SECURE`/DRM content handling is tested and documented without
  bypass attempts.
- Documentation states clearly that notification/SMS/iMessage mirroring is
  not supported on iOS and why.

### Testing gate

iOS matrix in [TESTING.md](TESTING.md#ios-27-coredevice-mirror): upgraded and
non-upgraded paths, failure injection for each requirement, AirPlay
DRM/control checks, backup/restore spot check, and a banking/DRM app capture
test on Android (and any testable iOS secure content).

## Milestone 4 — Companion apps

Companion apps remove the need for USB debugging and developer tooling for
ordinary users, while keeping the same daemon API. Detailed design is in
[COMPANION_APPS.md](COMPANION_APPS.md).

### End state

"Install the app, grant the permissions it asks for, scan the pairing code,
and it works like magic" — within the limits of each OS. The phone app is a
driver/agent, not a cloud service. The desktop daemon still controls
sessions and exposes one API.

### Scope

- **Android companion (Kotlin + Jetpack Compose):** first delivery.
  Onboarding and permission wizard; QR/BLE/NFC pairing; local encrypted
  transport (TLS 1.3 with mTLS and TOFU, or Noise); foreground service for
  active screen/input sessions; `MediaProjection` per-session consent;
  optional `AccessibilityService` input (with explicit disclosure and Play
  policy risk), `NotificationListenerService` (opt-in, filtered, no content
  logs), Share extension/target, SAF/DocumentProvider and MediaStore for
  files/photos, local file transfer, WebRTC/H.264/Opus media with scrcpy/ADB
  fallback for advanced app-window/virtual-display features. Optional
  Shizuku for users who already granted it, never required.
- **iOS companion (SwiftUI):** second delivery via TestFlight before any
  App Store submission. No background daemon, no notification access, no
  system-wide input injection, no clipboard background sync.
  `ReplayKit` Broadcast Upload Extension for user-initiated screen
  broadcast; Share Extension and document picker/Photos for explicit file
  sharing; local network permission handling; foreground-only session with
  visible indicator; Shortcuts/App Intents for explicit actions. Features
  that require entitlements Apple will not grant are not promised.
- **Shared protocol and security:** versioned messages (`device.info`,
  `screen.start/stop`, `input`, `clipboard`, `files`, `notifications`,
  `share`), per-feature consent, pairing code + QR/BLE/NFC, TOFU, key
  rotation, unpair, and a kill switch that immediately stops capture/input.
- **Migration path:** introduce a companion driver alongside ADB and
  CoreDevice drivers behind the same device/session API; capabilities decide
  which UI actions appear. ADB remains the power-user/developer fallback and
  handles Android virtual-display app windows the companion cannot.

### Phased delivery

1. **Android companion alpha:** pairing, `device.info`, screen mirror,
   input, clipboard, foreground-service lifecycle; internal testing.
2. **Android companion beta:** files via SAF, notifications opt-in, share
   target, local transfer, kill switch; Play internal/closed testing.
3. **iOS companion TestFlight:** pairing, foreground mirror/broadcast,
   basic input where a supported API exists (otherwise explicitly
   view-only), files/photos/share; TestFlight feedback.
4. **Public packaging:** signed Android release and documented iOS
   TestFlight/App Store status; no claims for features not shipped.

### Definition of done

- Android companion pairs with the daemon over LAN, survives rotation and
  app backgrounding per foreground-service rules, and stops capture/input
  immediately from notification/kill switch.
- Android companion works without ADB/USB debugging for its supported
  capabilities; ADB path remains available and documented.
- iOS companion passes TestFlight review with honest scope: user-initiated
  broadcast and explicit file/share flows only, no notification mirroring or
  background daemon.
- Same API requests work against ADB, CoreDevice, and companion drivers with
  capability-based differences; no UI-only hacks.
- Security review and tests cover pairing spoofing, replay, unpair, revoked
  consent, and log redaction.

### Testing gate

Companion section of [TESTING.md](TESTING.md#companion-app-test-checklist)
on both Android test devices and iPhone 12 mini, plus Play policy review
notes and TestFlight review notes recorded in the release checklist.

## Milestone 5 — Platform and automation

Turn PhoneGlide from a local web UI + CLI into an automation-friendly
platform.

### Scope

- **Windows and macOS hosts:** first-class daemon builds and packaging,
  platform adapters for discovery/connections (ADB/usbmuxd tool discovery,
  firewall prompts, localhost binding), tray/background daemon behavior,
  signing/notarization.
- **UI shell:** evaluate Tauri (small footprint, native webview) or another
  webview shell for native windows, tray, file pickers, notifications, and
  deep links. Keep the browser UI as a fallback and keep the daemon API
  authoritative; do not fork UI logic.
- **CLI, SDK, MCP:** stable CLI commands for devices/sessions/apps/files/
  connections; a typed client/SDK (Go package and a language-neutral OpenAPI
  description); an MCP server exposing safe, consent-aware tools (discovery,
  session start/stop, file listing, app launch) to agent clients, defaulting
  to localhost/token and never exposing content logs.
- **Multi-device dashboard:** grid/overview of devices and sessions, session
  grouping, quick actions, per-device capability badges, reconnect/error
  status, and accessible controls.
- **Plugins:** documented plugin boundary for drivers/connectors (discovery,
  connection bootstrap, optional file providers) with capability
  declarations, permission scopes, versioning, and process isolation where
  feasible. Plugins may not bypass non-goals (no root/jailbreak/DRM).
- **Remote access (optional, non-goal by default):** only considered as an
  explicit user-configured feature using end-to-end encryption and no
  default cloud dependency; core product remains local.

### Definition of done

- Daemon runs as a signed/notarized app or service on Windows and macOS with
  the same API behavior and doctor checks as Linux.
- Tauri (or chosen shell) opens native mirror/session windows and passes
  packaging tests on all three hosts; browser fallback remains supported.
- CLI and OpenAPI match the daemon contract; SDK/MCP tests run against a
  fake driver and real devices.
- Dashboard handles multiple devices/sessions without UI stalls; plugin
  loading is permissioned, versioned, and fails safely.
- No plugin or automation feature can read clipboard/notification/file
  bodies from logs or bypass consent.

### Testing gate

Cross-platform smoke suite on clean Linux/Windows/macOS VMs, CLI/SDK/MCP
contract tests in `make test`, and the full regression matrix on at least
one device per transport on each host. Manual accessibility and multi-device
dashboard checks.

## Risks and non-goals

### Cross-cutting risks

- **Platform and store policy:** Android background limits, Accessibility
  and MediaProjection policy, iOS background/extension limits and App Review
  can restrict what companion apps may ship. Mitigation: keep ADB/CoreDevice
  developer paths, ship honest capability flags, and treat policy review as
  a gate.
- **OEM behavior:** vivo/Xiaomi battery management, USB debugging toggles,
  and secure windows vary by OS version and region. Mitigation: device
  matrix, explicit diagnostics, and no silent retries that hide failures.
- **External tool drift:** scrcpy, adb, pymobiledevice3, and uxplay change
  flags and supported OS versions. Mitigation: version checks, pinned
  minimums, graceful degradation, and tests with `doctor` output.
- **Network topology:** AP isolation, mDNS blocking, and changing wireless
  debugging ports are normal. Mitigation: USB/hotspot fallback and clear
  explanations instead of promising Wi-Fi always works.
- **Security:** a localhost token is not a substitute for OS user security;
  companion endpoints expand the attack surface. Mitigation: localhost
  binding by default, pairing code/TOFU, mTLS, per-feature consent, kill
  switch, no content logging, and dependency review.
- **Legal/licensing:** external tools and Apple Developer Disk Images have
  their own terms. Do not redistribute them; document user installation.

### Non-goals

- No jailbreak, root exploit, bootloader unlock, or security bypass.
- No DRM/HDCP bypass, protected-content capture, or banking-app workarounds.
- No cloud account or cloud relay required for core functionality.
- No App Store piracy or sideloading of paid apps; no Apple ID credential
  handling.
- No redistribution of Apple Developer Disk Images, scrcpy binaries, or
  vendor software; no bundling of proprietary tools without license review.
- No notification/SMS/iMessage mirroring on iOS; no hidden private-API
  workarounds for Apple services.
- No promise of background iOS daemon behavior, system-wide input injection
  on iOS, or always-on microphone/camera capture.
