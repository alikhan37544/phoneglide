# Packaging

Release packaging scripts and templates for PhoneGlide. The GitHub Actions
workflow in `.github/workflows/release.yml` builds all artifacts on native
runners; the scripts here can also be run locally on the matching OS.

| Path | Purpose |
| --- | --- |
| `linux/install.sh` | User-local installer used inside the portable tarball |
| `linux/build-tarball.sh` | Builds `PhoneGlide-<version>-linux-amd64.tar.gz` |
| `linux/build-deb.sh` | Builds `PhoneGlide-<version>-linux-amd64.deb` |
| `linux/phoneglide.desktop` | Desktop entry template (`@EXEC@` placeholder) |
| `windows/PhoneGlide.nsi` | NSIS per-user installer script |
| `windows/README.txt` | Readme bundled in the Windows zip/installer |
| `macos/Info.plist` | `PhoneGlide.app` bundle metadata |
| `macos/build-app.sh` | Builds `PhoneGlide.app`, zip, and DMG on macOS |
| `macos/README.txt` | Readme bundled in the macOS zip |

## Local Linux build

```sh
make build
cd desktop && cargo build --release && cd ..
mkdir -p build dist
cp desktop/target/release/phoneglide-desktop build/phoneglide-desktop
cp bin/phoneglide build/phoneglide
cp desktop/icons/icon-1024.png build/phoneglide.png
bash packaging/linux/build-tarball.sh 1.0.0 build/phoneglide-desktop build/phoneglide build/phoneglide.png dist
bash packaging/linux/build-deb.sh 1.0.0 build/phoneglide-desktop build/phoneglide build/phoneglide.png dist
```

## Release process

1. Update the version in `internal/core/core.go`, `desktop/Cargo.toml`,
   `desktop/Cargo.lock`, `desktop/tauri.conf.json`, `Makefile`,
   `packaging/linux/README.txt`, `packaging/windows/README.txt`,
   `packaging/macos/README.txt`, and `RELEASE_NOTES.md`.
2. Run `go test ./...`, `node --check web/app.js`,
   `node --check web/ios-viewer.js`, and `cargo test` in `desktop/`.
3. Commit, tag `vX.Y.Z`, and push the tag. The Release workflow builds Linux,
   Windows, and macOS artifacts, writes `SHA256SUMS.txt`, and publishes the
   GitHub Release from `RELEASE_NOTES.md`.
