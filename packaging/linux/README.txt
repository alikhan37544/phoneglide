PhoneGlide 1.2.0 — Linux portable bundle
=========================================

Quick install (user-local, no root):

    ./install.sh

This installs:
  ~/.local/bin/phoneglide            daemon + CLI
  ~/.local/bin/phoneglide-desktop    native desktop app
  ~/.local/share/applications/phoneglide.desktop
  ~/.local/share/icons/hicolor/512x512/apps/phoneglide.png

Launch "PhoneGlide" from your application launcher, or run:
  ~/.local/bin/phoneglide-desktop

Uninstall:
  ./install.sh --uninstall

Settings and downloaded tools are kept under ~/.config/phoneglide (including
~/.config/phoneglide/tools) after uninstalling; remove that folder manually if
you also want to delete your data.

Runtime requirements (Linux):
  - A desktop session with GTK 3 and WebKitGTK 4.1
    Debian/Ubuntu 24.04+: libwebkit2gtk-4.1-0, libgtk-3-0, libayatana-appindicator3-1
    Fedora: webkit2gtk4.1, gtk3, libappindicator-gtk3
    Arch: webkit2gtk-4.1, gtk3, libappindicator-gtk3
  - Android: adb and scrcpy 5.x on PATH (scrcpy is used for mirroring)
  - iPhone (iOS 27+): pymobiledevice3 on PATH; usbmuxd/libimobiledevice for discovery

The app starts its own local daemon on 127.0.0.1:17665 and stores config/token
under ~/.config/phoneglide/. Nothing is sent to a cloud service.

For connection setup (Android + iPhone, wired and wireless) see:
  https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md
