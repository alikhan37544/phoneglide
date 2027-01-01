# PhoneGlide audit action plan

Tracked from the 54-agent audit and the 1.1.2 release work. Check an item only
when the code + tests are in place. Sections are ordered by risk.

## P0 — trust, security, and lifecycle (1.1.2 focus)

### Done in 1.1.2
- [x] Stop logging tokenized URLs; use one-time bootstrap tickets for `--open`
      (`cmd/phoneglide/main.go`, `internal/server/server.go`, `web/app.js`).
- [x] Support fragment token handoff and strip it from browser history
      (`web/app.js`, `web/ios-viewer.js`).
- [x] Restrict query-string token auth to safe `GET`/`HEAD` and WebSocket
      reads; require header auth for mutations (`internal/server/server.go`).
- [x] Reject cross-origin mutating API requests via `Origin`/`Host` check
      (`internal/server/server.go`).
- [x] Add security headers and CSP middleware (`internal/server/server.go`,
      `desktop/tauri.conf.json`).
- [x] Wrap `Server.Handler()` with auth; add JSON 404 fallback for unknown
      `/api/*` routes (`internal/server/server.go`).
- [x] Enforce loopback `serve` binding by default; require explicit
      `--allow-remote`; bind with `net.Listen` before logging/opening
      (`cmd/phoneglide/main.go`).
- [x] Wire graceful desktop shutdown request (`POST /api/shutdown`) and wait
      before force-kill (`desktop/src/main.rs`, `internal/server/server.go`,
      `cmd/phoneglide/main.go`).
- [x] Restrict desktop `PHONEGLIDE_URL` to loopback origins; remove unused
      Tauri IPC permissions; gate release cwd daemon search
      (`desktop/src/main.rs`, `desktop/capabilities/default.json`).
- [x] Harden token/settings file creation and permissions; validate
      `PHONEGLIDE_TOKEN` minimum length (`internal/config/config.go`,
      `internal/settings/settings.go`).
- [x] Make tool overrides executable-aware instead of trusting nonexistent
      paths (`internal/tools/tools.go`).
- [x] Fix tokenized download preflight/JSON errors, upload size 413, and
      screenshot PNG validation (`internal/server/server.go`,
      `internal/android/android.go`).
- [x] Atomic session launch reservation; process-group termination and
      `WaitDelay`; re-check closed state; preserve startup error; return error
      instead of 201 for failed starts (`internal/core/session.go`,
      `internal/core/proc_unix.go`, `internal/core/proc_windows.go`,
      `internal/server/server.go`).
- [x] Fix limited output buffer short-write bug and download missing-file
      preflight (`internal/android/android.go`).
- [x] Gate iOS `control`, iOS apps by `ios_coredevice`, and Android app
      windows by `apps` (`internal/server/ios_stream.go`,
      `internal/core/core.go`, `internal/core/session.go`).
- [x] AirPlay fallback capability + UI reachable when UxPlay is installed;
      fix unknown iOS version parsing; fix macOS `remote browse`; refresh
      wireless cache for Enable Wi-Fi (`internal/ios/ios.go`,
      `internal/core/core.go`, `internal/core/session.go`).

### Still open
- [ ] Challenge/HMAC daemon identity check before CLI/desktop send the token
      (blocks a local port-squatter token capture).
- [ ] Remove long-lived token from browser argv on `--open` entirely (bootstrap
      ticket is short-lived but still appears in the launcher argv briefly).
- [ ] Symlink-aware canonical path checks for Android shared storage.
- [ ] Atomic upload staging + remote rename and overwrite confirmation.
- [ ] Process-group crash reconciliation across daemon restarts.
- [ ] iOS Developer Mode / DDI / pymobiledevice3 version probes.
- [ ] VNC/viewer concurrency caps and single-frame buffer reuse in streaming.

## P1 — reliability, UX, and polish

### Done in 1.1.2
- [x] Android mirror quality changes restart active scrcpy sessions with new
      `--max-size`, `--video-bit-rate`, `--max-fps`; unchanged quality reuses
      the existing window (`internal/core/session.go`, `internal/core/core.go`).
- [x] Remembered wireless endpoints auto-reconnect on startup, Refresh, and a
      15-second background retry; stale wireless-debugging ports resolve via
      current mDNS services on the same host and a direct mDNS fallback
      (`internal/core/core.go`, `internal/connect/mdns.go`, `cmd/phoneglide/main.go`).
- [x] Saved/remembered endpoints exposed in `/api/state` and UI; offline saved
      devices shown in sidebar and Direct connect form; explicit Forget action
      and persisted iPhone Wi-Fi records (`internal/model/model.go`,
      `internal/connect/remembered.go`, `web/app.js`).
- [x] Frontend request timeouts via `AbortController`; poll/refresh race guard;
      mirror-quality request sequence guard (`web/app.js`).
- [x] Async pairing/connect/features completions no longer close an unrelated
      modal; partial wireless pair success handled (`web/app.js`).
- [x] Android app launch checks returned session error state before toasting
      success (`web/app.js`).
- [x] Features selects get accessible names, modal labels; mobile overlay close
      button has accessible name; iframe removes redundant `allowfullscreen`.
- [x] Basic CSS audit fixes: calm modal-close overlap, ended-session opacity,
      contrast token fixes, Sticker z-index ordering, skip-link theming,
      remembered list styling, narrow-layout content ordering, modal width
      containment.
- [x] Doctor reports `ideviceinfo`, `qrencode`, `ifuse`, and exits non-zero
      when required Android tools (`adb`/`scrcpy`) are missing.

### Done — automatic dependency setup
- [x] Startup prompt plus one-click automatic per-user installation of `adb`,
      `scrcpy` 5.x, and `pymobiledevice3` with download progress, checksum
      verification, managed-tool resolution, and retry (`internal/deps/`,
      `internal/tools/tools.go`, `web/app.js`, `docs/API.md`).

### Still open
- [ ] Proper APG tab semantics/keyboard behavior in Add-device modal.
- [ ] Focus preservation in Refresh/apps/files/device panel re-renders.
- [ ] Restore dialog focus isolation (skip link/toasts inert) and palette
      result live announcements.
- [ ] Sticker Book iOS viewer palette; viewer DPR-3 true 1:1, zoom math,
      multi-touch pointer tracking, stuck-key cleanup, reconnect Retry.
- [ ] Real WOFF2 fonts; static asset ETag/304/gzip/brotli caching.
- [ ] Cache mDNS/Detail/Orientation polling; avoid per-poll subprocesses.
- [ ] Clipboard/screenshot actions in UI; drag-and-drop upload with progress
      and cancel; upload partial-failure summary.
- [ ] Translate remaining raw backend errors into actionable copy.
- [ ] CSS consolidation: retire superseded `theme-apple.css` rules; unify
      typography/spacing/z-index tokens; remove dead/duplicate rules.

## P2 — release quality and product depth

### Done in 1.1.2
- [x] Version bump to 1.1.2 and release notes/docs refresh.
- [x] Updated roadmap with shipped reconnect/quality work.
- [x] Linux/macOS/Windows package documentation version strings updated.
- [x] CI continues to run Go tests, vet, race, and JS syntax checks.

### Still open
- [ ] Release signing/notarization (macOS Developer ID, Windows Authenticode)
      and signed checksums/attestations.
- [ ] Tag-derived single-source version validation in release workflow.
- [ ] CI matrix for Windows/macOS compile/tests, Rust `cargo test/clippy/fmt`,
      packaging smoke tests, Playwright UI smoke, accessibility/contrast checks.
- [ ] Pin GitHub Actions to commit SHAs, update from EOL Go 1.23, add
      `govulncheck`, `cargo audit`, dependency/license notices in every package.
- [ ] Fix Windows installer/uninstall process handling, Linux custom `PREFIX`
      integration, icon sizes, tarball ownership/reproducibility, macOS README
      bundling and Gatekeeper instructions.
- [ ] `docs/ARCHITECTURE.md` / `docs/API.md` / `docs/TESTING.md` full refresh
      (clipboard is iOS 27+ only, Files Android-only, default native iOS
      viewer, new security/reconnect endpoints and env vars).
- [ ] Companion apps/no-ADB onboarding, automation/MCP, app-window workspaces,
      notification mirroring, auto-update, analytics-free crash diagnostics.
