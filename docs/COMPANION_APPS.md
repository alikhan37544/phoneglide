# PhoneGlide companion apps — technical design

> **Status:** design document for Milestone 4 in [ROADMAP.md](ROADMAP.md).
> Neither companion app exists yet. This document is the contract between the
> daemon, the Android app (Kotlin + Jetpack Compose), and the iOS app
> (SwiftUI). It deliberately separates what each platform allows from what
> would be convenient.

The companion apps let an ordinary user use PhoneGlide without enabling USB
debugging or installing developer tools. They are **agents on the phone and
local peers of the daemon**, not cloud services. The daemon remains the only
thing the desktop UI/CLI talks to, and the existing HTTP API stays the public
contract.

## Goals and non-goals

**Goals**

- One-tap onboarding: install, grant the permissions needed for the features
  you want, scan a pairing code, and use the device.
- Same daemon REST/SSE API for ADB, CoreDevice, and companion-backed devices;
  differences are expressed as capability flags, not separate APIs.
- Local-only encrypted transport, explicit per-feature consent, instant kill
  switch, and no content logging.
- Honest capability reporting. If Android or iOS does not allow a feature
  (for example iOS notification access or background screen capture), the
  capability is `false` and the UI explains why.

**Non-goals**

- No cloud relay, account, or telemetry by default.
- No root/jailbreak, no DRM/protected-content bypass, no private API abuse.
- No iOS background daemon, system-wide input injection, notification/SMS/
  iMessage reading, or background clipboard sync.
- No App Store piracy or signing-service distribution of Apple entitlements.

## Architecture

```text
┌──────────────────────────────────────────────────────────────────────┐
│ Desktop host                                                         │
│                                                                      │
│  Browser UI / CLI / future SDK                                       │
│        │ localhost HTTP + token (existing API.md contract)           │
│        ▼                                                             │
│  ┌──────────────────────── phoneglide daemon ─────────────────────┐  │
│  │ state cache · session manager · auth · capability resolver    │  │
│  │                                                                │  │
│  │  Driver registry                                               │  │
│  │  ├─ android (ADB + scrcpy)        existing MVP path            │  │
│  │  ├─ ios (usbmuxd + CoreDevice/AirPlay) existing MVP path       │  │
│  │  ├─ android-companion (new)  ──┐                              │  │
│  │  └─ ios-companion (new)      ──┤ local encrypted transport    │  │
│  └────────────────────────────────┼──────────────────────────────┘  │
│                                   │ TLS 1.3 mTLS (control)          │
│                                   │ WebRTC or QUIC/SRTP (media)     │
└───────────────────────────────────┼──────────────────────────────────┘
                                    │ LAN (mDNS discovery, direct IP)
                ┌───────────────────┴───────────────────┐
                ▼                                       ▼
     ┌──────────────────────┐              ┌──────────────────────┐
     │ Android companion    │              │ iOS companion        │
     │ Kotlin + Compose     │              │ SwiftUI              │
     │                      │              │                      │
     │ Foreground service   │              │ Foreground app       │
     │ MediaProjection      │              │ ReplayKit Broadcast  │
     │ Accessibility (opt)  │              │   Upload Extension   │
     │ NotificationListener │              │ Share Extension      │
     │ Share target         │              │ DocumentPicker /     │
     │ SAF / MediaStore     │              │   Photos             │
     │ WebRTC encoder       │              │ WebRTC encoder       │
     └──────────┬───────────┘              └──────────┬───────────┘
                │ optional fallback via adb/scrcpy     │ optional WDA
                ▼                                      ▼ (experimental)
        android virtual displays              no virtual displays
        (app windows/desktop)                 (iOS has no equivalent)
```

Media never flows through the daemon if it can be avoided: the daemon brokers
signalling and control, while the browser UI (or a native viewer) receives the
WebRTC stream directly from the phone over the LAN, subject to the same
token/consent controls. When direct media is not possible, a relay mode can
forward through the daemon later, but it is not part of the first delivery.

## Transport protocol between daemon and companion

### Discovery and endpoint

- Companion advertises `_phoneglide._tcp.local` via mDNS (TXT: `proto=1`,
  `driver=android-companion|ios-companion`, `device=<stable-id>`,
  `certfp=<sha256-prefix>`, `caps=<comma-list>`). mDNS is convenience only;
  QR pairing works with a direct `host:port` and IPv4/IPv6 literal.
- Default control port is ephemeral and included in the QR/pairing payload.
  A stored endpoint is used for reconnects after the user has paired.
- Every connection is direct LAN or USB-tethered LAN. The daemon refuses
  companion connections from non-private/non-link-local addresses unless the
  user explicitly allows an address.

### Pairing

Out-of-band bootstrap prevents a random LAN peer from pairing:

1. Daemon displays a QR code (and a short typeable fallback) containing:
   `v=1`, daemon endpoint (`host`, `port`, IPv4/IPv6), daemon certificate
   fingerprint (SHA-256), one-time pairing secret/code, and expiry (for
   example 2 minutes).
2. Phone scans QR (Android: CameraX/ML Kit or system scanner; iOS:
   `AVCaptureMetadataOutput`/VisionKit) or the user types the code. Optional
   transports for the same payload: BLE advertisement (small payload only;
   GATT write/notify for larger), NFC HCE/NDEF tag on Android, or manual IP +
   code.
3. Both sides derive a short authentication string from the pairing secret
   and the TLS handshake transcript. If the code was shown on screen, the
   user confirms they match.
4. TLS 1.3 handshake with fresh self-signed certificates generated on first
   launch and stored in platform keystores (Android Keystore; iOS Keychain
   with `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`). The pairing
   code authenticates the peer's certificate fingerprint (TOFU after explicit
   confirmation). After pairing, the daemon stores the phone's public cert
   fingerprint and a per-device shared pairing record; the phone stores the
   daemon fingerprint and a device token.
5. Pairing completes with a `paired` message containing the daemon-assigned
   `device_id` (for example `android-companion:<stable-id>`). The daemon
   accepts requests only from cert fingerprints in its pairing store; the
   phone accepts only its paired daemon fingerprint(s).

Pairing payloads are single-use and expire. Re-pairing replaces the old
record; unpair sends `unpair` and both sides delete keys/tokens. A lost-phone
"revoke" action on the desktop revokes the fingerprint server-side and asks
the phone to wipe its pairing on next contact.

### Framing and channels

- **Control channel:** TLS 1.3 over TCP, length-prefixed JSON frames:
  `uint32 length | uint8 flags | JSON UTF-8` (max 1 MiB control frame).
  JSON is chosen for v1 debuggability; a binary/CBOR encoding can be added
  under a negotiated `encoding` capability without breaking v1.
- **Media:** WebRTC (H.264/VP8 video, Opus audio) negotiated over the control
  channel, with DTLS-SRTP. The companion is the offerer or answerer as
  negotiated; the daemon does not terminate media in v1, it passes signalling
  to the UI viewer. If WebRTC is unavailable, Android can fall back to the
  existing scrcpy/ADB path; iOS has no equivalent fallback beyond ReplayKit
  broadcast.
- **Frames:** every control message has `id` (request id), `type`, `ts`
  (Unix ms), and `payload`; responses carry `reply_to`, `ok`, and either
  `result` or `error {code, message, retryable}`. Events use `type` starting
  with `event.` and no `reply_to`. Unknown message types get
  `error.code = "unsupported"`; protocol mismatch is rejected at `hello`.
- **Heartbeat:** ping/pong every 10 s; three missed pongs closes the control
  channel and stops media sessions.

### Message catalog (v1)

| Message | Direction | Payload | Notes |
|---|---|---|---|
| `hello` | both | `proto`, `app_version`, `platform`, `device_name`, `stable_id`, `cert_fp`, `capabilities[]` | Capabilities are advisories; daemon validates against grants. |
| `pair.confirm` | both | `pair_id`, `sas`, `token` | Only on pairing; TLS transcript bound. |
| `pair.revoke` | both | `reason` | Deletes pairing material on both sides. |
| `device.info` | daemon → phone (request) / phone → daemon | `name`, `model`, `os_version`, `battery`, `storage`, `screen {width,height,density,rotation}`, `permissions {feature: granted/denied/not_applicable}`, `capabilities` | Never includes contacts, messages, or notification content. |
| `screen.start` | daemon → phone | `mode`: `mirror` \| `broadcast`, `audio`: bool, `max_fps`, `max_size`, `consent_token?` | Android shows the system MediaProjection/foreground prompt on first/each session per OS rules; iOS requires the user to start broadcast from Control Center unless foreground capture is supported and permitted. |
| `screen.stop` | daemon → phone | `session_id`, `reason` | Idempotent; phone also stops on user kill switch. |
| `screen.state` | phone → daemon (event) | `session_id`, `state`: `starting\|running\|stopped\|error`, `error?` | Drives existing `Session` state. |
| `input` | daemon → phone | `session_id`, `kind`: `tap\|swipe\|key\|text\|scroll\|button`, coordinates/keys/text, `display_id?` | Android only via consented AccessibilityService (or Shizuku if already enabled); iOS may support limited in-app input only where a supported API exists, otherwise capability false and UI is view-only. Text is never logged. |
| `clipboard.get` | both | `request_id` | Phone returns clipboard only while foreground/explicitly permitted; Android 10+ background clipboard read is restricted, iOS foreground only. |
| `clipboard.set` | both | `text`, `mime` | User-triggered action; content is carried in memory only, never logged. |
| `files.list` | daemon → phone | `path` (provider URI or SAF document id), `cursor`, `limit` | Returns display name, size, mtime, mime, `is_dir`, `can_write`; no raw filesystem paths outside provider. |
| `files.read` | daemon → phone | `uri`, `offset`, `length` | Binary chunks on a separate binary frame/channel to avoid base64 bloat. |
| `files.write` | daemon → phone | `uri`/`parent`, `name`, `mime`, `length` | Phone asks user via SAF create-document where required; progress and cancellation events. |
| `files.delete` | daemon → phone | `uri` | Best-effort; SAF deletions may require user confirmation; no recursive delete without explicit flag. |
| `notifications.subscribe` | daemon → phone | `filter {packages?, importance_min?}`, `ttl_seconds` | **Android only.** Explicit per-session opt-in; system consent via NotificationListenerService. |
| `notifications.event` | phone → daemon | `package`, `app_label`, `title?`, `text?`, `posted_at`, `id` | Redacted by default (`title/text` only if user chooses "show content"); daemon stores no content in logs. iOS responds `not_applicable`. |
| `share.offer` | phone → daemon | `kind`: `text\|file\|image\|link`, `mime`, `size?`, `expires_at`, `transfer_id` | Triggered from Android share sheet / iOS Share Extension; the daemon surfaces a UI prompt to accept/reject. |
| `share.transfer` | both | `transfer_id`, `offset`, `bytes` (binary) | Local encrypted transfer into a user-chosen desktop folder; never auto-imported. |
| `event.foreground` | phone → daemon | `active`, `activity` | Helps UI explain why capture/file access paused. |
| `kill` | both | `scope`: `all\|screen\|input\|files\|notifications` | Immediate stop of capture + input + revocation of active session consent on the phone. |

Push notification content is never proxied on iOS: the phone returns
`error.code = "not_applicable"` with an explanation, and the daemon advertises
`notifications: false` for iOS companion devices.

### Consent, capabilities, and sessions

- Each daemon-driver device advertises capabilities computed as the
  intersection of: protocol support, companion-reported OS permission state,
  and the user's per-feature grant in the phone app.
- Grants are explicit toggles in the companion app (screen, input, clipboard,
  files, notifications on Android, share receiving). OS-level permissions are
  requested just-in-time with rationale; denial simply removes the capability.
- Starting a screen session requires a fresh session consent where the OS
  requires it (Android MediaProjection prompt; iOS broadcast picker/Control
  Center). The daemon stores only the grant state, never captured content.
- The phone UI always shows an ongoing/foreground indicator while screen,
  input, or notification listening is active, with a Stop button and a
  notification kill control on Android.

### Mapping to existing daemon API and sessions

- Existing resources stay: `/api/devices`, `/api/sessions`,
  `/api/devices/{id}/apps`, `/files`, `/clipboard`, `/api/connect`.
- New driver names: `android-companion` and `ios-companion`. Device IDs are
  `android-companion:<stable-id>` and `ios-companion:<stable-id>` (an additive
  extension of the current `android:<serial>` / `ios:<udid>` shape; API docs
  will be updated when implemented).
- `POST /api/sessions` maps as before:
  - `kind: "mirror"` → `screen.start` with `mode: "mirror"`, session state
    driven by `screen.state`.
  - `kind: "app"` / `kind: "desktop"` → **not supported** by companion driver
    in v1; capabilities `multi_window=false`; UI offers ADB fallback if
    available. Android virtual displays need shell/adb privileges scrcpy uses.
  - `kind: "ios-mirror"` → companion `screen.start` or existing CoreDevice
    path, selected by capability/preference.
  - `kind: "airplay"` remains the CoreDevice/uxplay path.
- `GET/PUT/DELETE /files` map to `files.*` with provider-relative paths encoded
  in the API path; path validation happens on the phone against its SAF
  grants and again on the daemon.
- Clipboard, notifications, and share add endpoints only when implemented
  (`GET /api/devices/{id}/notifications` as a live/opted-in stream or SSE,
  `/api/share` for pending offers). Until then, companion devices advertise
  those capabilities only once the API is live; no UI dead ends.

## Android companion app

### Components

- **App module (Kotlin, Jetpack Compose):** onboarding, permission wizard,
  pairing (QR scanner via CameraX + ML Kit or system code scanner, manual
  code, optional BLE/NFC), device status, active-session banner, kill switch,
  grants, logs (redacted, user-shareable diagnostics).
- **`CompanionService` (foreground service):** owns the TLS control
  connection, WebRTC peer, screen capture, input dispatch, and file transfers
  while a session is active. Foreground service types declared for the APIs
  used: `mediaProjection` (screen capture), `connectedDevice` (local device
  link), and `dataSync` only during active transfer; on Android 14+ the
  manifest declares types and the user-visible notification explains what is
  running. No hidden background daemon: when no session is active the service
  stops, and reconnect uses a user-visible foreground/started state where
  allowed.
- **`ScreenCaptureService`/MediaProjection:** uses `MediaProjectionManager`
  per-session consent and a `VirtualDisplay` + `MediaCodec` H.264 encoder
  feeding WebRTC. Capture stops on consent revocation, screen lock policy,
  kill switch, or service destruction. Audio capture uses `AudioPlaybackCapture`
  where permitted and `RECORD_AUDIO` for mic only when explicitly granted.
- **Input injection:** an optional `AccessibilityService` receives pointer/key
  gestures mapped from `input` messages with coordinate transform for
  rotation/display size. It only performs gestures for the paired daemon while
  a visible session is active; it does not read screen content or window text.
  If Accessibility is not granted, mirroring remains view-only. **Shizuku** is
  optional for users who already run it (shell-level input/inspection) and is
  never required or silently installed.
- **Notification access:** optional `NotificationListenerService`, disabled by
  default; when the user enables both the OS listener and the app grant, it
  forwards only the agreed fields (package + optional title/text), filtered by
  allow/deny lists. It must not store notification history on disk. Android
  may still show OS-level disclosure for notification access.
- **Share target:** `ACTION_SEND`/`ACTION_SEND_MULTIPLE` activity plus
  `share.offer` to the daemon; the phone then streams the selected URI content
  over `share.transfer` after desktop acceptance. Content is read from the
  receiving URI with temporary grant, not copied to app storage.
- **Files:** SAF (`ACTION_OPEN_DOCUMENT_TREE`, `CreateDocument`) and
  MediaStore/Photo Picker. Persistable URI permissions are limited to the
  user-selected tree; no broad `MANAGE_EXTERNAL_STORAGE` requirement. The app
  exposes provider-style directory listings to the daemon, with writes going
  through SAF confirmation when the OS requires it.
- **Local packaging:** signed release AAB/APK, reproducible build, no
  proprietary blobs beyond standard AndroidX/WebRTC dependencies; license
  notices included.

### Permissions (requested only when a feature is used)

| Feature | Android permissions / consent |
|---|---|
| Local network connection | `INTERNET`, `ACCESS_NETWORK_STATE` (no location needed unless scanning Wi-Fi/BLE-specific flows; prefer NSD/mDNS) |
| Pairing via camera | `CAMERA` (QR scan only; runtime) |
| Screen mirror | `MediaProjection` system prompt per session + foreground service `mediaProjection` |
| Audio capture | `RECORD_AUDIO` (runtime, only if audio enabled); playback capture follows Android version/policy |
| Input control | `AccessibilityService` enabled in system settings (explicit, revocable) |
| Shizuku (optional) | Shizuku app + its own permission; not an Android manifest permission |
| Notifications | `NotificationListenerService` access in system settings (explicit) + in-app opt-in |
| Files | SAF/Photo Picker URIs; no storage broad permission; write grants per document/tree |
| Share receiving | no dangerous permission; URI grants from the sending app |
| Keep connection while active | `FOREGROUND_SERVICE` + typed foreground service permissions, `POST_NOTIFICATIONS` for the ongoing indicator (Android 13+) |

### Play policy and platform limitations (honest risks)

- **AccessibilityService:** Google Play restricts accessibility use to
  disability/accessibility purposes or clearly disclosed core functionality;
  remote input injection can be scrutinized or rejected, and Android shows
  prominent warnings. Plan: make it optional, document the exact use, never
  read screen content, provide an in-app explanation, and be prepared to ship
  view-only on Play with a separate direct-distribution/sideload build for
  power users if policy requires. Do not use accessibility to evade OS
  consent dialogs or capture secure windows.
- **MediaProjection:** consent is per capture session on modern Android; the
  app cannot silently start capture after reboot. The "one tap" onboarding
  can pre-grant app permissions, but the OS projection prompt (or a user tap
  in the persistent notification) remains. Secure windows (`FLAG_SECURE`,
  DRM) capture black; PhoneGlide must display that as protected content, not
  retry or circumvent.
- **Foreground/background:** background microphone/camera/screen capture is
  restricted. The service must show an ongoing notification, obey Android 12+
  foreground-service start restrictions (started from a visible UI action or
  allowed reason), and stop capture when the user revokes consent or swipes
  the service away where the OS allows.
- **NotificationListenerService:** grants broad notification visibility; the
  app must minimize fields, avoid persistence, and disclose clearly. Android
  may exclude ongoing/secure notifications; this is not equivalent to reading
  SMS databases.
- **Shizuku:** optional power-user path; requires user installing Shizuku and
  enabling wireless debugging/ADB, so it does not replace the "no developer
  tools" story. It can provide shell-like capabilities without root but is not
  guaranteed across OEMs.
- **OEM background killing (vivo/Xiaomi):** battery optimization can kill
  long sessions. Guide users to allow unrestricted battery for PhoneGlide,
  but treat dropped connections as expected and support reconnect.

## iOS companion app

### Components and extensions (SwiftUI)

- **Main app (foreground):** onboarding, pairing (QR via camera, manual code,
  optional BLE/NFC if entitlement/policy allows), permission explanations,
  device info, active-session view with a prominent Stop button, grant
  toggles, diagnostics. It is never a background daemon; when the app is
  suspended, network sessions stop except for active system broadcasts or
  other OS-permitted background modes.
- **ReplayKit Broadcast Upload Extension:** user starts broadcast from Control
  Center/System Broadcast picker (`RPSystemBroadcastPickerView` in-app can
  prompt it). The extension receives sample buffers/audio and encodes H.264/
  Opus for WebRTC to the paired daemon. The user can stop from the broadcast
  indicator at any time; the extension does not persist frames or audio.
  Broadcast extensions have tight memory/CPU limits, so expect lower frame
  rates and test on iPhone 12 mini.
- **Share Extension:** receives a URL/text/image/file via `NSItemProvider`
  when the user shares from another app; validates size/type, asks the user
  to confirm sending to the paired desktop, and streams the item while the
  extension's limited time allows. Large transfers should hand off to the
  containing app (deep link/background URLSession where supported) or clearly
  report that the user must keep the app/extension active.
- **Files/Photos:** `UIDocumentPickerViewController` (open/export in place),
  `PHPickerViewController`/PhotoKit for user-selected photos; no blanket
  access to the Photos library or filesystem. Files live in the app's
  container or user-selected security-scoped URLs; transfers use local
  network with explicit user action.
- **Local network permission:** iOS 14+ requires `NSLocalNetworkUsageDescription`
  and Bonjour service types (`NSBonjourServices`) for mDNS; the user must
  grant local network access. Denial is a hard failure for LAN mode; USB/Lightning
  tethering paths are not a general workaround for third-party apps.
- **Clipboard:** foreground-only, user-triggered. Reading `UIPasteboard` can
  trigger the system paste banner; background clipboard access is not
  available. Do not poll.
- **Input:** iOS provides no general third-party system-wide touch/key
  injection API. CoreDevice developer services and WebDriverAgent are
  developer-only paths (see ROADMAP Milestone 3), not companion-app features.
  The iOS companion is therefore **view-only for mirroring** unless Apple
  publicly exposes a supported mechanism; capability reports `control:false`.
- **No background daemon:** iOS suspends apps shortly after backgrounding.
  Persistent background sync, background file watching, or always-on capture
  are not possible. Sessions require the app/broadcast extension to be active
  and visible; reconnect happens when the user returns to the app or starts a
  broadcast.

### Explicit limitations (do not market around them)

- **No notification access:** third-party iOS apps cannot read Notification
  Center, SMS, or iMessage content. The companion cannot mirror
  notifications; the daemon reports `notifications:false`. A user-initiated
  Share/Shortcut of a single item is the only supported explicit share path.
- **No background daemon / always-on screen:** broadcasts and captures are
  user-initiated and visibly indicated; the app cannot auto-start capture.
- **No system-wide input injection:** no AccessibilityService equivalent;
  remote control on iOS remains tied to developer services (CoreDevice on
  iOS 27+ with Developer Mode/DDI, or experimental WDA) and never ships as a
  consumer companion capability.
- **No protected-content capture:** DRM video, banking apps, and secure views
  may be black/blocked by the OS; there is no bypass.
- **File access is user-mediated:** SAF-equivalent document pickers and
  Photos selection, no arbitrary filesystem browsing.

### App Store / TestFlight considerations

- Deliver iOS companion through **TestFlight first**; internal testing, then
  external review. App Review may reject or restrict: background modes,
  ReplayKit broadcast usage descriptions, local network justification, and any
  implication of remote control. Keep scope and App Review notes explicit:
  local screen sharing the user starts, explicit file sharing, no notification
  reading, no background daemon.
- `NSLocalNetworkUsageDescription`, `NSBonjourServices`, `NSCameraUsageDescription`
  (QR pairing), `NSPhotoLibraryUsageDescription` (only if Photos selection
  needs it; PHPicker may not), and broadcast extension microphone usage
  strings must be accurate and minimal.
- No private APIs, no enterprise-only entitlements, no dynamic code or
  sideloading. Any feature needing an unavailable entitlement is removed, not
  hidden behind review tricks.
- App Store distribution of the daemon is separate (macOS notarization);
  PhoneGlide iOS app must not claim to bypass App Store payments or install
  other apps.

## Security model

- **Pairing:** single-use code/QR with short TTL, bound to TLS transcript;
  BLE/NFC use the same payload and SAS confirmation. No default PIN, no
  unauthenticated pairing window left open.
- **Transport:** TLS 1.3 with mutual certificates after pairing; certificate
  fingerprints pinned in platform keystores and daemon pairing store.
  WebRTC media uses DTLS-SRTP. No plaintext fallback; if TLS cannot be
  established, the connection fails closed.
- **TOFU:** explicit first-pair confirmation only; subsequent fingerprint
  changes require user re-confirmation and warn about possible MITM/device
  replacement. No silent re-pair.
- **Authorization:** every request checks the paired device identity and the
  per-feature grant; grants can be revoked on phone or desktop and take effect
  immediately for new requests and active sessions (screen/input stop on
  revocation).
- **Per-feature consent:** screen, input, clipboard, files, notifications
  (Android), and share each have separate toggles and OS-level prompts where
  required. Default state for every optional capability is off.
- **Kill switch:** phone notification action and in-app Stop immediately stop
  capture/input, stop media, close the control session, and leave a local
  audit event. Desktop Quit/`POST /api/sessions/{id}` stops the session and
  tells the phone to stop capture.
- **No content logging:** logs may contain message types, sizes, timings,
  device IDs, and error codes, never clipboard text, notification title/text,
  file contents/names where sensitive, input text, or captured frames.
  Diagnostics bundles redact identifiers and require explicit user export.
- **Secret storage:** certificates/keys in Android Keystore / iOS Keychain;
  pairing tokens hashed at rest where applicable; no private keys copied into
  PhoneGlide config. Pairing material never leaves the local network.
- **Least privilege:** request OS permissions just-in-time; don't request
  `MANAGE_EXTERNAL_STORAGE`, background location, or SMS/logs permissions.
  Shizuku and Accessibility are opt-in and degradable.
- **Updates/protocol:** version negotiation and capability intersection;
  reject downgrade to unauthenticated protocol; document key rotation and
  unpair procedures.

## Migration path: one API, multiple drivers

The daemon should not grow a parallel API for companions. Concretely:

1. **Driver interface** (internal Go): `ListDevices`, `DeviceInfo`, `Apps`,
   `StartSession/StopSession`, `Files`, `Clipboard`, `Notifications (optional)`,
   plus capability reporting. ADB and iOS drivers are refactored behind this
   interface without changing HTTP handlers.
2. **New drivers** `android-companion` and `ios-companion` implement the same
   interface over the local encrypted protocol and translate `screen.start` /
   `input` / `files` into driver calls. Session kinds map as described above;
   unsupported kinds return an explicit capability error, not a generic 500.
3. **API compatibility:** existing endpoints and response shapes stay;
   additive fields (`transport: "companion"` or similar, capabilities,
   diagnostics) only. Device IDs follow the documented namespaced form; once
   implemented, update [API.md](API.md) with the new ID prefixes and share/
   notification endpoints. Token auth, localhost binding, and redaction
   guarantees remain identical.
4. **UI adaptation:** UI renders from `capabilities` and device `transport`
   rather than hard-coding `driver === "android"`. When a device is reachable
   both via ADB and companion, prefer companion for consumer features and
   offer an explicit "Use ADB features" switch for multi-window/virtual
   displays and scrcpy fallback. Never merge two devices under one ID
   silently; show the link if identities match.
5. **Fallback chain:** Android: companion → ADB/scrcpy for unsupported
   features or when companion is not installed; iOS: companion (foreground/
   broadcast) → CoreDevice (`ios-mirror`, iOS 27+ developer path) → AirPlay
   (passive) as appropriate to user setup. Fallbacks are explicit and
   capability-labeled.
6. **Feature flags and rollout:** ship companion drivers behind config flags
   (`PHONEGLIDE_COMPANION=1` or settings), keep protocol versioned, and test
   with a fake companion in `make test` before hardware gates.

## Delivery phases and testing gates

| Phase | Deliverable | Gate |
|---|---|---|
| 4a | Android companion: pairing, `device.info`, screen mirror + input (optional), foreground/kill switch | Pairing replay/TOFU tests; mirror/input/kill on vivo X200T and Xiaomi 11T Pro; Play policy notes; logs contain no content |
| 4b | Android companion: files via SAF, clipboard, notifications opt-in, share, local transfer | [TESTING.md](TESTING.md#companion-app-test-checklist) Android rows; permission denial/degradation; large transfer/cancel; Play internal testing |
| 4c | iOS companion TestFlight: pairing, ReplayKit broadcast, files/photos/share, local network permission; view-only mirror | iPhone 12 mini iOS 27+; broadcast start/stop/background/kill; denied local network; TestFlight review notes |
| 4d | Public packaging + docs: signed Android release, App Store/TestFlight status, updated API docs | Security review; migration test ADB/CoreDevice/companion with same API calls; clean-machine setup |

## Open questions to resolve before implementation

- Whether Play will accept optional Accessibility input injection; if not,
  decide the direct-distribution build story and keep Play build view-only.
- WebRTC library choice on Android (official `libwebrtc` vs. maintained
  wrapper) and iOS (Google WebRTC binary vs. system/Network.framework
  alternatives) with license/size review.
- Whether iOS can offer any supported input path in-app; default assumption
  is no, with developer-only CoreDevice/WDA paths kept out of the consumer app.
- Media relay through daemon for topologies where direct LAN WebRTC fails
  (kept opt-in, local-only; not v1).
- USB transport for companions (Android AOA/ADB tunnel, iOS usbmuxd tunnel)
  if local Wi-Fi is blocked; evaluate after LAN delivery.
