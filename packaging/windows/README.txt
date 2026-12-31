PhoneGlide 1.0.0 — Windows
==========================

Install
-------
Run PhoneGlide-1.0.0-windows-amd64-setup.exe. It installs per-user to
%LOCALAPPDATA%\Programs\PhoneGlide and adds Start Menu and Desktop shortcuts.
No administrator rights are required.

Portable use
------------
Extract the zip and run PhoneGlide Desktop.exe. Keep phoneglide.exe in the same
folder: the desktop app starts it automatically as the local daemon (and the
phoneglide.exe CLI stays available for doctor/devices commands).

Requirements
------------
- Windows 10/11 with Microsoft Edge WebView2 Runtime (preinstalled on Windows
  10/11; install from https://developer.microsoft.com/microsoft-edge/webview2/
  if missing).
- Android: adb and scrcpy 5.x on PATH. Install with:
    winget install Google.PlatformTools
    winget install Genymobile.scrcpy
- iPhone (iOS 27+): pymobiledevice3 on PATH (install Python 3.11+ then
  `pip install pymobiledevice3`), plus Apple Mobile Device Support / usbmuxd.
  For wireless iPhone setup, USB is needed once to pair RemotePairing.

The app starts its own local daemon on 127.0.0.1:17665 and stores config/token
under %APPDATA%\phoneglide. Nothing is sent to a cloud service.

Full connection setup (Android + iPhone, wired and wireless):
  https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md
