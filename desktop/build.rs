fn main() {
    // Register the app's own commands so Tauri 2 generates ACL permissions
    // (allow-open-panel, allow-open-viewer, allow-daemon-info, allow-quit-app)
    // that the capability file grants to local and remote daemon windows.
    tauri_build::try_build(
        tauri_build::Attributes::new().app_manifest(
            tauri_build::AppManifest::new().commands(&[
                "open_panel",
                "open_viewer",
                "daemon_info",
                "quit_app",
            ]),
        ),
    )
    .expect("failed to run tauri-build");
}
