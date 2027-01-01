PhoneGlide 1.2.0 — macOS (universal: Apple Silicon + Intel)
==========================================================

Install
-------
1. Open PhoneGlide-1.2.0-macos-universal.dmg.
2. Drag PhoneGlide into Applications.
3. The first launch: if macOS says the app cannot be opened because the
   developer cannot be verified, right-click (Control-click) PhoneGlide in
   Applications and choose Open, then confirm Open. This build is ad-hoc
   signed, not notarized with an Apple Developer ID.
4. The zip contains the same PhoneGlide.app if you prefer not to use the DMG.

Uninstall
---------
Drag PhoneGlide from Applications to the Trash. Settings, paired devices, and
downloaded tools stay under ~/Library/Application Support/phoneglide; remove
that folder manually if you also want to delete your data.

Requirements
------------
- macOS 11 or newer.
- Android: adb and scrcpy 5.x on PATH (`brew install android-platform-tools scrcpy`).
- iPhone (iOS 27+): pymobiledevice3 on PATH (`brew install python` then
  `pip3 install pymobiledevice3`); libimobiledevice/usbmuxd
  (`brew install libimobiledevice usbmuxd`) for discovery.
- The app starts its own local daemon on 127.0.0.1:17665 and stores config/token
  under ~/Library/Application Support/phoneglide. Nothing leaves your Mac.

Full connection setup (Android + iPhone, wired and wireless):
  https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md
