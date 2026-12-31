# PhoneGlide 1.1.2 — Install & Connection Guide

PhoneGlide is a local-first desktop companion for Android and iPhone. The
desktop app starts its own local daemon on `127.0.0.1:17665`; nothing leaves
your computer and no account is required.

## 1. Download

Pick the package for your computer from the GitHub Releases page:

| Platform | Recommended download | Portable alternative |
| --- | --- | --- |
| Linux (Debian/Ubuntu/Fedora/Arch, x86_64) | `PhoneGlide-1.1.2-linux-amd64.deb` | `PhoneGlide-1.1.2-linux-amd64.tar.gz` |
| Windows 10/11 (x64) | `PhoneGlide-1.1.2-windows-amd64-setup.exe` | `PhoneGlide-1.1.2-windows-amd64.zip` |
| macOS 11+ (Apple Silicon + Intel) | `PhoneGlide-1.1.2-macos-universal.dmg` | `PhoneGlide-1.1.2-macos-universal.zip` |

Each release also includes `SHA256SUMS.txt` so you can verify downloads:

```sh
# Linux
sha256sum -c SHA256SUMS.txt --ignore-missing
# macOS
shasum -a 256 -c SHA256SUMS.txt --ignore-missing
# Windows PowerShell
Get-FileHash .\PhoneGlide-1.1.2-windows-amd64-setup.exe -Algorithm SHA256
```

---

## 2. Install PhoneGlide

### Linux

PhoneGlide uses the native GTK 3 + WebKitGTK 4.1 desktop shell. The `.deb`
targets Ubuntu 24.04+ / Debian 13+ (the first releases with WebKitGTK 4.1).

**Debian / Ubuntu (recommended):**

```sh
sudo apt install ./PhoneGlide-1.1.2-linux-amd64.deb
# or: sudo dpkg -i PhoneGlide-1.1.2-linux-amd64.deb && sudo apt -f install
```

This installs `/usr/bin/phoneglide`, `/usr/bin/phoneglide-desktop`, the
**PhoneGlide** application-menu entry, and the icon.

**Portable tarball (any distro with WebKitGTK 4.1):**

```sh
tar -xzf PhoneGlide-1.1.2-linux-amd64.tar.gz
cd PhoneGlide-1.1.2-linux-amd64
./install.sh
```

`install.sh` is user-local (no root): it installs into `~/.local/bin`,
`~/.local/share/applications`, and `~/.local/share/icons`. Launch **PhoneGlide**
from your app launcher, or run `~/.local/bin/phoneglide-desktop`.
Remove with `./install.sh --uninstall`.

Runtime libraries if you use the tarball on a minimal system:

- **Ubuntu/Debian:** `libwebkit2gtk-4.1-0 libgtk-3-0 libayatana-appindicator3-1`
- **Fedora:** `webkit2gtk4.1 gtk3 libappindicator-gtk3`
- **Arch:** `webkit2gtk-4.1 gtk3 libappindicator-gtk3`

If your distro only ships WebKitGTK 4.0, use the browser UI instead:
`phoneglide serve --open` (the daemon and web UI are included in the package).

**Uninstall (deb):** `sudo apt remove phoneglide`.

### Windows

1. Run `PhoneGlide-1.1.2-windows-amd64-setup.exe`.
2. The installer is per-user (`%LOCALAPPDATA%\Programs\PhoneGlide`), needs no
   administrator rights, and creates Start Menu and Desktop shortcuts.
3. If SmartScreen shows a warning for a new unsigned release, choose
   **More info → Run anyway**.
4. Launch **PhoneGlide** from the Start Menu.

**Portable zip:** extract `PhoneGlide-1.1.2-windows-amd64.zip` and run
`PhoneGlide Desktop.exe`. Keep `phoneglide.exe` in the same folder; the app starts it
as the local daemon.

Windows 10/11 includes Microsoft Edge WebView2; if the app reports it missing,
install the WebView2 Runtime from Microsoft.

### macOS

1. Open `PhoneGlide-1.1.2-macos-universal.dmg`.
2. Drag **PhoneGlide** into **Applications**.
3. First launch: this build is ad-hoc signed, not notarized with an Apple
   Developer ID. On macOS 15+, if Gatekeeper blocks the first open, go to
   **System Settings → Privacy & Security** and choose **Open Anyway** for
   PhoneGlide. On older macOS versions, right-click **PhoneGlide** in
   Applications and choose **Open**. Advanced users can also run:
   `xattr -dr com.apple.quarantine /Applications/PhoneGlide.app`.
4. The zip contains the same universal `PhoneGlide.app` (Apple Silicon + Intel).

**Uninstall:** drag PhoneGlide from Applications to the Trash. Config lives in
`~/Library/Application Support/phoneglide`.

---

## 3. Install the phone-side host tools

PhoneGlide is the desktop app; it uses well-known open-source phone tools on
your `PATH`. Install the ones for the phones you use.

| Tool | Used for | Linux | Windows | macOS |
| --- | --- | --- | --- | --- |
| `adb` | Android discovery, wireless pairing, files | `sudo apt install adb` / `sudo pacman -S android-tools` | `winget install Google.PlatformTools` | `brew install android-platform-tools` |
| `scrcpy` 5.x | Android mirror, app windows, desktop mode | `sudo apt install scrcpy` / `sudo pacman -S scrcpy` | `winget install Genymobile.scrcpy` | `brew install scrcpy` |
| `pymobiledevice3` | iPhone iOS 27+ mirror, control, apps, clipboard | `uv tool install pymobiledevice3` or `pipx install pymobiledevice3` | `py -m pip install pymobiledevice3` | `pip3 install pymobiledevice3` |
| `usbmuxd`, `libimobiledevice` | iPhone USB discovery / fallback | `sudo apt install usbmuxd libimobiledevice-utils` | Apple Mobile Device Support / iTunes drivers | `brew install usbmuxd libimobiledevice` |
| `uxplay` (optional) | Passive AirPlay mirror for older iPhones | distro package / build from source | optional | `brew install uxplay` |
| `bluetoothctl`, `nmcli` (optional) | Bluetooth PAN bootstrap | BlueZ + NetworkManager | — | — |

Verify inside PhoneGlide: **System status** in the sidebar shows which tools
were found. From a terminal you can also run `phoneglide doctor`.

> Android mirroring needs **scrcpy 5.x** (for `--new-display`, `--flex-display`,
> and `--start-app`). App windows and desktop mode need Android 10+; audio
> forwarding needs Android 11+.

---

## 4. Connect an Android phone

### Option A — USB (best performance, first-time setup)

1. On the phone, open **Settings → About phone** and tap **Build number** 7
   times to unlock Developer options.
2. Open **Settings → System → Developer options** and enable **USB debugging**.
   On Xiaomi/HyperOS also enable **Install via USB** and **USB debugging
   (Security settings)** if those toggles exist.
3. Plug the phone into the computer with a data-capable USB cable.
4. Accept **Allow USB debugging?** on the phone (check *Always allow from this
   computer*).
5. Open PhoneGlide and press **Refresh** if needed. The phone appears in the
   sidebar with a **USB** badge.
6. Press **Mirror** to open a native scrcpy window. **Desktop** opens an Android
   desktop-mode virtual display; **Apps** opens the app drawer where each app
   can be launched in its own window.

### Option B — Switch a wired Android phone to Wi-Fi

Use this when the phone is already connected by USB and you want to unplug it.

1. Select the phone in PhoneGlide.
2. Open **Details** (or **Add device → Enable Wi-Fi**).
3. Press **Switch to Wi-Fi**. PhoneGlide finds the phone's Wi-Fi IP, runs
   `adb tcpip 5555`, connects to `<phone-ip>:5555`, and saves the endpoint.
4. Unplug the USB cable. The phone stays connected over the same Wi-Fi network
   or phone hotspot. If it is not shown, press **Refresh**.

Both devices must be on the same network. If you are out and about, join the
phone's hotspot first, then use **Switch to Wi-Fi** while still plugged in (or
**Add device → Direct connect** with the gateway address shown in the form).

### Option C — Pair Android wirelessly from scratch

1. Put the phone on the same Wi-Fi network (or hotspot) as the computer.
2. On the phone: **Developer options → Wireless debugging → Pair device with
   pairing code**. Keep this screen open; it shows an IP address, a pairing
   port, and a 6-digit code.
3. In PhoneGlide press **Pair wireless** (or **Add device → Pair with code**).
4. Enter the IP address, pairing port, and 6-digit code. PhoneGlide runs
   `adb pair`, discovers the matching wireless-debugging connect port via
   mDNS, and connects automatically.
5. The phone appears with a **Wi-Fi** badge and can be mirrored, used for app
   windows, files, and more.

If mDNS is blocked on your network, use **Add device → Direct connect** with
the IP and connect port shown under **Wireless debugging** (for example
`192.168.1.8:43965`).

### Option D — Phone hotspot / tethering / Bluetooth

- **Phone hotspot:** join the phone's Wi-Fi hotspot on the computer, then use
  **Add device → Pair with code** or **Direct connect**. The form lists likely
  phone addresses (Android hotspot `192.168.43.1`, USB tethering
  `192.168.42.129`, iPhone hotspot `172.20.10.1`, Windows mobile hotspot
  `192.168.137.1`, and the current gateway). For Android wireless debugging,
  use the port shown on the phone's Wireless debugging screen.
- **USB tethering:** connect the phone by USB, enable USB tethering, then use
  the suggested `192.168.42.129:5555` address after enabling `adb tcpip 5555`
  over USB (**Switch to Wi-Fi**).
- **Bluetooth (Linux only):** open **Bluetooth**, pair the phone, enable
  Bluetooth tethering on the phone, and press **Connect ADB**. PhoneGlide joins
  the Bluetooth PAN and tries ADB on port 5555.

### Android tips & troubleshooting

- **Unauthorized:** unlock the phone and accept the RSA prompt; then press
  **Refresh**.
- **Mirror is watch-only:** check **Features → Remote control** is on.
- **Xiaomi/HyperOS or vivo:** allow USB debugging security settings; some
  builds also require signing in to a Xiaomi account for USB install/control
  toggles.
- **Wireless port changes:** wireless debugging ports change after a reboot.
  Re-pair, or use **Switch to Wi-Fi** over USB (port 5555 is saved for
  automatic reconnect).
- **Quality / slow network:** choose **Adaptive**, **High FPS**, **Balanced**,
  **Sharp**, or **Data saver** above the Mirror button. Data saver is
  `720 px / 800 kbps / 30 fps`; Adaptive uses a lighter `1280 px / 4 Mbps`
  stream on Wi-Fi and full size on USB.

---

## 5. Connect an iPhone

PhoneGlide's rich iPhone features use Apple's CoreDevice services on
**iOS 27+** through `pymobiledevice3`. Older iPhones can use the optional
passive AirPlay fallback (UxPlay) — no remote control.

### Prerequisites on the iPhone

1. Update the iPhone to **iOS 27 or later**.
2. Enable **Developer Mode**: **Settings → Privacy & Security → Developer
   Mode**, then restart and confirm when asked.
3. Connect by USB and tap **Trust This Computer** on the iPhone.
4. Mount a matching Developer Disk Image from the computer (once per iOS
   update):

   ```sh
   pymobiledevice3 mounter auto-mount
   ```

   If the iPhone is already paired for wireless RemotePairing and you want to
   mount over Wi-Fi, add `--remotepairing-host <iphone-ip>:49152 --udid <udid>`
   or simply keep USB connected for the first setup.

### Option A — USB (fastest, recommended)

1. Plug in the trusted iPhone and open PhoneGlide.
2. The iPhone appears in the sidebar with a **USB** badge, iOS version, and
   capabilities.
3. Press **Mirror** to open the built-in iPhone viewer inside PhoneGlide.
   - **Fit** scales the phone screen to fill the viewer (including HiDPI).
   - **− / +** zoom out/in (up to 400%).
   - **1:1** shows one phone pixel per display pixel (scrollable).
   - **Rotate** turns the view 90° if auto-rotation looks wrong; cycle back to
     the phone's orientation to resume auto-rotation.
   - **Home**, right-click for Home, click to tap, drag to swipe, and type to
     send keyboard input.
4. **Apps** lists installed apps; launching one opens it on the iPhone and
   shows it in the mirror. iOS allows only one foreground mirror per iPhone;
   Android is the platform with true parallel app windows.

### Option B — Switch the iPhone to Wi-Fi (one-time USB setup)

1. Keep the iPhone connected by USB, on the same Wi-Fi network (or phone
   hotspot) as the computer.
2. In PhoneGlide open **Details → Enable iPhone Wi-Fi**, or **Add device →
   Enable Wi-Fi → Enable iPhone Wi-Fi**.
3. PhoneGlide enables Wi-Fi connections and performs promptless RemotePairing
   over the trusted USB cable. No prompts appear on the iPhone.
4. Unplug the cable. The iPhone stays available over Wi-Fi / hotspot with the
   same name and capabilities. While the cable is plugged in, PhoneGlide shows
   the faster USB entry and hides the duplicate wireless entry.
5. To use it later on another network, join the same Wi-Fi/hotspot; PhoneGlide
   discovers the paired iPhone over Bonjour/RemotePairing.

If the iPhone is not discovered on a new network, make sure both devices are
on the same subnet, the computer firewall allows mDNS/Bonjour, and press
**Refresh**. Re-run **Enable iPhone Wi-Fi** over USB if you reset network
settings or unpair the phone.

### iPhone mirror settings

- **Quality / bandwidth:** the viewer toolbar has **Adaptive**, **High FPS**,
  **Balanced**, **Sharp**, and **Data saver**. Adaptive keeps the requested
  resolution and adapts JPEG quality; Data saver is `640 px / 10 fps` for weak
  links/hotspots.
- **Decoder:** **Features → iPhone mirror decoder** offers **Native** (default;
  server-side decode, works in every browser), **Browser HEVC (WebCodecs)**, or
  **Auto** (HEVC on macOS, Native elsewhere).
- **Clipboard:** iOS 27+ CoreDevice clipboard sync is available from the device
  tools when enabled in **Features**.

### iPhone troubleshooting

- **No iPhone in the sidebar (USB):** make sure `usbmuxd` is running, the cable
  is data-capable, the phone is unlocked, and **Trust This Computer** was
  accepted. Run `pymobiledevice3 usbmux list` to check.
- **"Developer Disk Image" / CoreDevice errors:** run
  `pymobiledevice3 mounter auto-mount` and confirm Developer Mode is on.
- **Mirror window is black / will not start:** close other iPhone mirror
  sessions, replug USB, and check **System status** shows `pymobiledevice3`.
  Only one mirror stream can run per iPhone at a time.
- **Wi-Fi iPhone missing after unplugging:** the one-time RemotePairing setup
  must be completed over USB on the same network first; see Option B.
- **Wrong orientation or rotated input:** use **Rotate** in the viewer toolbar;
  input mapping follows the rotated view.
- **Older iPhone (iOS < 27):** install `uxplay` and use the AirPlay fallback
  from PhoneGlide (passive screen mirroring, no remote control). DRM video
  stays black by design.

---

## 6. First-run tour

- **Sidebar:** connected phones, **Pair wireless**, **Add device**,
  **Bluetooth**, **Refresh**, **Features**, theme switcher (**Auto / Light /
  Dark / Aurora / Ember / Sticker**), and **System status**.
- **Device page:** Mirror, Desktop (Android), Apps, Files, Details, connection
  info / Disconnect, and mirror quality controls for Android.
- **In-app workspace:** **Apps**, **Files**, **Details**, and the iPhone viewer
  open inside the main window. Each overlay has a **Window** button if you
  prefer a separate window.
- **Features:** every capability can be switched off (`mirror`, `control`,
  `multi_window`, `virtual_display`, `apps`, `files`, `clipboard`, `audio`,
  `screenshots`, `wireless`, `bluetooth`, `ios_coredevice`, `airplay`).
- **System tray:** closing the window hides PhoneGlide to the tray while
  sessions keep running. Use **Quit PhoneGlide** from the tray/menu to stop the
  app and its local daemon.
- **Files & config:** `~/.config/phoneglide/` on Linux,
  `%APPDATA%\phoneglide` on Windows, `~/Library/Application Support/phoneglide`
  on macOS. The API token is in `token` (mode 0600) and settings in
  `settings.json`.

## 7. Privacy & security

- The daemon binds only to `127.0.0.1:17665` and requires a per-user token.
- PhoneGlide does not include telemetry, analytics, accounts, or cloud relay.
- `adb`, `scrcpy`, `pymobiledevice3`, UxPlay, and Apple Developer Disk Images
  remain external tools under their own licenses and are not redistributed.

## 8. Verify your install

```sh
phoneglide version     # should print 1.1.2
phoneglide doctor      # checks adb, scrcpy, pymobiledevice3, usbmuxd, etc.
phoneglide devices     # lists connected Android and iPhone devices
```

Then open PhoneGlide, confirm **System status** is healthy, and connect a phone
using the steps above.

## 9. Getting help

- Issues and feature requests:
  <https://github.com/alikhan37544/phoneglide/issues>
- Release notes and checksums:
  <https://github.com/alikhan37544/phoneglide/releases>
