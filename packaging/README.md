# Packaging

Release packaging scripts and templates for PhoneGlide. The GitHub Actions
workflow in `.github/workflows/release.yml` builds all artifacts on native
runners; the scripts here can also be run locally on the matching OS.

| Path | Purpose |
| --- | --- |
| `check-version.sh` | Verifies every release version location agrees (and tag if `v*`) |
| `verify-release-artifacts.sh` | Verifies expected release files and writes/checks `SHA256SUMS.txt` |
| `linux/install.sh` | User-local installer used inside the portable tarball |
| `linux/build-tarball.sh` | Builds `PhoneGlide-<version>-linux-amd64.tar.gz` |
| `linux/build-deb.sh` | Builds `PhoneGlide-<version>-linux-amd64.deb` |
| `linux/phoneglide.desktop` | Desktop entry template (`@EXEC@` placeholder) |
| `windows/PhoneGlide.nsi` | NSIS per-user installer script |
| `windows/LICENSE.txt` | MIT license bundled in the Windows zip/installer |
| `windows/README.txt` | Readme bundled in the Windows zip/installer |
| `windows/stop-phoneglide.ps1` | Graceful HTTP shutdown + `taskkill` fallback used by setup/uninstall |
| `windows/install-webview2.ps1` | Downloads/runs the WebView2 Evergreen Bootstrapper if missing |
| `windows/sign-windows.ps1` | Optional Authenticode signing helper (gated on secrets in CI) |
| `macos/Info.plist` | `PhoneGlide.app` bundle metadata |
| `macos/build-app.sh` | Builds `PhoneGlide.app`, zip, and DMG on macOS |
| `macos/README.txt` | Readme bundled in the macOS zip |

## Build prerequisites

Building PhoneGlide from source requires:

- **Go 1.23 or newer** for the daemon/CLI (`make build`, `go test ./...`).
- **Rust 1.77+ and Cargo** to build the native Tauri desktop shell (`make desktop`).
- The platform desktop libraries listed in [desktop/README.md](../desktop/README.md).
- Node.js is only needed for optional UI syntax checks (`node --check web/*.js`).

Prebuilt installers do not require Go or Rust; these are build-time tools only.

## Local Linux build

```sh
make build
cd desktop && cargo build --release --locked && cd ..
mkdir -p build dist
cp desktop/target/release/phoneglide-desktop build/phoneglide-desktop
cp bin/phoneglide build/phoneglide
cp desktop/icons/icon-1024.png build/phoneglide.png
bash packaging/linux/build-tarball.sh 1.2.0 build/phoneglide-desktop build/phoneglide build/phoneglide.png dist
bash packaging/linux/build-deb.sh 1.2.0 build/phoneglide-desktop build/phoneglide build/phoneglide.png dist
```

## Local Windows build

Stage the files needed by `PhoneGlide.nsi` in one directory, then run
`makensis` from that directory:

```powershell
New-Item -ItemType Directory -Force -Path build, dist | Out-Null
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w" -o build/phoneglide.exe ./cmd/phoneglide
Push-Location desktop; cargo build --release --locked; Pop-Location
Copy-Item "desktop/target/release/phoneglide-desktop.exe" "build/PhoneGlide Desktop.exe"
Copy-Item "packaging/windows/README.txt" "build/README.txt"
Copy-Item "packaging/windows/LICENSE.txt" "build/LICENSE.txt"
Copy-Item "desktop/icons/icon.ico" "build/icon.ico"
Copy-Item "packaging/windows/PhoneGlide.nsi" "build/PhoneGlide.nsi"
Copy-Item "packaging/windows/stop-phoneglide.ps1" "build/stop-phoneglide.ps1"
Copy-Item "packaging/windows/install-webview2.ps1" "build/install-webview2.ps1"
Push-Location build
makensis "/DVERSION=1.2.0" "/DOUTFILE=..\dist\PhoneGlide-1.2.0-windows-amd64-setup.exe" PhoneGlide.nsi
Pop-Location
```

The installer is per-user (`%LOCALAPPDATA%\Programs\PhoneGlide`), stops running
PhoneGlide processes before overwriting files, checks/offers to install the
WebView2 Runtime, and writes Uninstall/App Paths metadata for the current user.

### NSIS installer behavior and data flags

- Process shutdown: setup and uninstaller extract
  `windows/stop-phoneglide.ps1`, call `POST /api/shutdown` with the token from
  `%APPDATA%\phoneglide\token` (or `PHONEGLIDE_CONFIG_DIR`/`PHONEGLIDE_TOKEN`),
  wait for exit, then use `taskkill` as a fallback for `PhoneGlide Desktop.exe`,
  `phoneglide-desktop.exe`, and `phoneglide.exe`.
- Deletion retries: uninstaller retries file/directory removal up to 10 times
  (12 for the data tree), reports failures, and sets exit code 1 if anything
  remains.
- WebView2: setup checks the EdgeUpdate client registry keys. If missing, the
  interactive installer offers to download/run Microsoft's Evergreen
  Bootstrapper (or uses `MicrosoftEdgeWebView2Setup.exe` next to the setup
  `.exe` if present). If installation fails or is skipped, setup shows the
  official WebView2 download URL and continues. Silent setup attempts the
  bootstrapper and returns exit code 2 if WebView2 is still missing.
- Uninstaller data page: interactive uninstall shows a checkbox "Also remove
  my PhoneGlide data and downloaded tools" (unchecked by default; removes
  `%APPDATA%\phoneglide`, including `tools\`, when checked).
- Silent flags:
  - `Uninstall.exe /S` keeps `%APPDATA%\phoneglide`.
  - `Uninstall.exe /S /DELETEUSERDATA` removes `%APPDATA%\phoneglide` too.
  - `Uninstall.exe /DELETEUSERDATA` pre-checks the interactive checkbox.
  - `Uninstall.exe /KEEPUSERDATA` forces the checkbox off (and overrides
    `/DELETEUSERDATA` if both are passed).
  - `QuietUninstallString` is `"%LOCALAPPDATA%\Programs\PhoneGlide\Uninstall.exe" /S`.
- Registry metadata includes `InstallLocation`, `EstimatedSize` (from
  `${GetSize}`), `QuietUninstallString`, `DisplayIcon`, `URLInfoAbout`,
  `HelpLink`, `URLUpdateInfo`, plus `VIProductVersion`/`VIAddVersionKey`
  metadata on the setup executable.
- CLI registration: App Paths keys for `phoneglide.exe` and
  `PhoneGlide Desktop.exe` under HKCU (no PATH modification), removed on
  uninstall. Documented full CLI path:
  `%LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe`.

## Local macOS build

```sh
bash packaging/macos/build-app.sh 1.2.0 build/PhoneGlide build/phoneglide-daemon desktop/icons/icon.icns dist
```

## Release process

1. Update the version in `internal/core/core.go`, `desktop/Cargo.toml`,
   `desktop/Cargo.lock` (`phoneglide-desktop` package), `desktop/tauri.conf.json`,
   `Makefile`, `packaging/windows/PhoneGlide.nsi`,
   `packaging/linux/README.txt`, `packaging/windows/README.txt`,
   `packaging/macos/README.txt`, `docs/INSTALL.md`, `README.md`, and
   `RELEASE_NOTES.md`.
2. Verify version consistency:
   `bash packaging/check-version.sh 1.2.0` (auto-detects the version if omitted;
   fails if `GITHUB_REF_NAME` is a `v*` tag that does not match).
3. Run `go vet ./...`, `go test ./...` (CI uses `CGO_ENABLED=0`),
   `node --check web/app.js`, `node --check web/ios-viewer.js`, and
   `cd desktop && cargo test --locked`; build the desktop shell with
   `cargo build --release --locked`.
4. Commit, tag `vX.Y.Z`, and push the tag. The Release workflow builds Linux,
   Windows, and macOS artifacts with `CGO_ENABLED=0` and `--locked`, checks
   expected artifacts with `packaging/verify-release-artifacts.sh`, writes
   `SHA256SUMS.txt`, and publishes the GitHub Release from `RELEASE_NOTES.md`.

### Optional Windows Authenticode signing

The Windows release job signs staged binaries and the final installer when
these repository secrets exist (if unset, signing steps are skipped):

- `WINDOWS_CERTIFICATE` — base64-encoded PFX code-signing certificate.
- `WINDOWS_CERTIFICATE_PASSWORD` — PFX password (may be empty).
- Optional `WINDOWS_TIMESTAMP_URL` — RFC 3161 timestamp URL, defaults to
  `http://timestamp.digicert.com`.

`packaging/windows/sign-windows.ps1` locates `signtool.exe` from the Windows
SDK and signs `build/PhoneGlide Desktop.exe`, `build/phoneglide.exe`, and the
generated `PhoneGlide-<version>-windows-amd64-setup.exe`. Checksums are
generated after signing in the final release job.
