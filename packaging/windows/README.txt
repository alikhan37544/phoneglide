PhoneGlide 1.2.0 - Windows
==========================

Install
-------
Run PhoneGlide-1.2.0-windows-amd64-setup.exe. It installs per-user to

    %LOCALAPPDATA%\Programs\PhoneGlide

and adds Start Menu and Desktop shortcuts. No administrator rights are needed.
Setup stops any running PhoneGlide Desktop/phoneglide process first and checks
for the Microsoft Edge WebView2 Runtime, offering to install it if missing.

Installed files:
  PhoneGlide Desktop.exe   native desktop app
  phoneglide.exe           local daemon + CLI
  README.txt               this file
  LICENSE.txt              MIT license
  Uninstall.exe            uninstaller

Usage
-----
Launch PhoneGlide from the Start Menu or Desktop shortcut. The desktop app
starts its own local daemon on 127.0.0.1:17665 and opens the UI.

CLI full path:

    %LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe

Examples (PowerShell or cmd):

    "%LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe" version
    "%LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe" doctor
    "%LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe" devices
    "%LOCALAPPDATA%\Programs\PhoneGlide\phoneglide.exe" serve --open

Setup registers App Paths for phoneglide.exe and PhoneGlide Desktop.exe under
HKCU\Software\Microsoft\Windows\CurrentVersion\App Paths so shell launches can
find them. It does not modify your PATH. To use `phoneglide` from any terminal,
add %LOCALAPPDATA%\Programs\PhoneGlide to your user PATH or call the full path
above.

Portable use
------------
Extract the zip and run PhoneGlide Desktop.exe. Keep phoneglide.exe,
README.txt, and LICENSE.txt in the same folder: the desktop app starts
phoneglide.exe automatically as the local daemon. The portable zip does not
register shortcuts, App Paths, or an uninstaller.

Requirements
------------
- Windows 10/11 x64 with Microsoft Edge WebView2 Runtime. Windows 10/11 usually
  includes it. If it is missing, setup offers to download and run Microsoft's
  WebView2 Evergreen Bootstrapper. If automatic installation fails or is
  skipped, install it from:
    https://developer.microsoft.com/microsoft-edge/webview2/
  You can also place MicrosoftEdgeWebView2Setup.exe next to the PhoneGlide
  setup .exe to use a local bootstrapper copy offline.
- Android: adb and scrcpy 5.x. On first launch PhoneGlide prompts to install
  missing dependencies automatically into %APPDATA%\phoneglide\tools (no
  administrator rights required). You can also install them manually:
    winget install Google.PlatformTools
    winget install Genymobile.scrcpy
- iPhone (iOS 27+): pymobiledevice3 (included in the automatic dependency
  install), plus Apple Mobile Device Support / usbmuxd if you use USB.
  For wireless iPhone setup, USB is needed once to pair RemotePairing.

Data and config paths
---------------------
PhoneGlide stores per-user data under:

    %APPDATA%\phoneglide
      token                      local API token
      settings.json              feature settings
      remembered_devices.json    remembered devices
      adb_endpoints.json         saved Android wireless endpoints
      android_app_labels.json    cached Android app labels
      tools\                     downloaded tools (adb, scrcpy, uv,
                                 pymobiledevice3, ...)

If PHONEGLIDE_CONFIG_DIR is set, PhoneGlide uses that directory instead.
The local daemon listens only on 127.0.0.1:17665; nothing is sent to a cloud
service.

Upgrade
-------
Run the newer setup .exe over the existing install. Setup stops running
PhoneGlide Desktop and phoneglide processes first: it asks the local daemon to
shut down gracefully via POST /api/shutdown (using %APPDATA%\phoneglide\token),
then falls back to taskkill for any remaining processes. Settings and data in
%APPDATA%\phoneglide are kept.

Uninstall
---------
Use Settings -> Apps -> PhoneGlide -> Uninstall, or run:

    %LOCALAPPDATA%\Programs\PhoneGlide\Uninstall.exe

The uninstaller stops running PhoneGlide processes, removes app files,
shortcuts, App Paths, and uninstall registry entries, and retries locked
removals before reporting leftovers.

During interactive uninstall, the "Remove PhoneGlide data?" page lets you
choose whether to also delete your data and downloaded tools. By default app
data in %APPDATA%\phoneglide (including tools\) is kept.

Silent uninstall flags:
  Uninstall.exe /S
      Silent uninstall; keeps %APPDATA%\phoneglide (safe default).
  Uninstall.exe /S /DELETEUSERDATA
      Silent uninstall and also removes %APPDATA%\phoneglide (settings,
      remembered devices, token, and downloaded tools).
  Uninstall.exe /DELETEUSERDATA
      Interactive uninstall with the data-removal checkbox pre-checked.
  Uninstall.exe /KEEPUSERDATA
      Interactive uninstall with the data-removal checkbox unchecked
      (overrides /DELETEUSERDATA if both are supplied).

The Windows "Apps & features" QuietUninstallString is:

    "%LOCALAPPDATA%\Programs\PhoneGlide\Uninstall.exe" /S

so quiet uninstalls keep data unless you run /S /DELETEUSERDATA yourself.

Full connection setup (Android + iPhone, wired and wireless):
  https://github.com/alikhan37544/phoneglide/blob/main/docs/INSTALL.md

License
-------
PhoneGlide is MIT licensed. See LICENSE.txt.
