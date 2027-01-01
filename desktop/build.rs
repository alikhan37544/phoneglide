/// Windows application manifest embedded by tauri-build.
///
/// PhoneGlide opts into Per-Monitor V2 DPI awareness explicitly so Tauri's
/// window scale factors, monitor work areas, and WebView2 match native Windows
/// multi-monitor behavior even if tauri-build's default manifest changes.
const WINDOWS_APP_MANIFEST: &str = r#"<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="dev.phoneglide.app" version="1.1.2.0" processorArchitecture="*"/>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1f676c76-80e1-4239-95bb-83d0f6d0da78}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
      <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
    </windowsSettings>
  </application>
</assembly>
"#;

fn main() {
    // Register the app's own commands so Tauri 2 generates ACL permissions
    // (allow-open-panel, allow-open-viewer, allow-daemon-info, allow-quit-app,
    // allow-retry-setup) that the capability files grant to local/remote pages.
    let attributes = tauri_build::Attributes::new()
        .app_manifest(tauri_build::AppManifest::new().commands(&[
            "open_panel",
            "open_viewer",
            "daemon_info",
            "quit_app",
            "retry_setup",
        ]))
        .windows_attributes(
            tauri_build::WindowsAttributes::new().app_manifest(WINDOWS_APP_MANIFEST),
        );

    tauri_build::try_build(attributes).expect("failed to run tauri-build");
}
