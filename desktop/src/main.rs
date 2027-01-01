#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

//! PhoneGlide native desktop shell (Tauri 2).
//!
//! On startup the shell makes sure the local PhoneGlide daemon is reachable,
//! reads the per-user API token, and loads the daemon's web UI into a native
//! window with the token injected. The web UI can then ask the shell to open
//! additional native workspace/viewer windows via Tauri commands.

use std::collections::HashMap;
use std::env;
use std::fs::{self, OpenOptions};
use std::io::{self, BufRead, BufReader, Read, Seek, SeekFrom, Write};
use std::net::{SocketAddr, TcpStream, ToSocketAddrs};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::Mutex;
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use tauri::menu::{MenuBuilder, MenuItemBuilder};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{
    AppHandle, Manager, Monitor, PhysicalPosition, PhysicalSize, State, WebviewUrl,
    WebviewWindow, WebviewWindowBuilder,
};

const DEFAULT_ADDR: &str = "127.0.0.1:17665";
const DEFAULT_BASE_URL: &str = "http://127.0.0.1:17665";
const STARTUP_TIMEOUT: Duration = Duration::from_secs(8);
/// The daemon gives HTTP shutdown up to 5s and then tears down active sessions.
/// Wait longer than that budget before escalating to a process-tree kill.
const DAEMON_SHUTDOWN_GRACE: Duration = Duration::from_secs(10);
const HEALTH_CONNECT_TIMEOUT: Duration = Duration::from_millis(800);
const HEALTH_IO_TIMEOUT: Duration = Duration::from_millis(1000);
const HEALTH_MAX_BYTES: usize = 64 * 1024;
const DAEMON_APP_ID: &str = "phoneglide";
const DESKTOP_VERSION: &str = env!("CARGO_PKG_VERSION");
const DAEMON_LOG_MAX_BYTES: u64 = 1024 * 1024;
const DAEMON_LOG_ROTATIONS: u8 = 3;
const DAEMON_LOG_TAIL_BYTES: u64 = 16 * 1024;
const DAEMON_LOG_TAIL_LINES: usize = 24;
const MAX_WINDOW_STATE_BYTES: u64 = 128 * 1024;
const MAX_DEVICE_LEN: usize = 256;
const MAX_URL_LEN: usize = 4096;
const MAX_TITLE_LEN: usize = 160;

static VIEWER_COUNTER: AtomicU64 = AtomicU64::new(1);
static TRAY_READY: AtomicBool = AtomicBool::new(false);
static LAST_WINDOW_SAVE_MS: AtomicU64 = AtomicU64::new(0);
static LOG_LOCK: Mutex<()> = Mutex::new(());
static WINDOW_STATE_LOCK: Mutex<()> = Mutex::new(());

#[derive(Clone)]
struct RuntimeState {
    base_url: String,
    token: String,
    error: Option<String>,
}

struct AppState {
    runtime: Mutex<RuntimeState>,
    /// Child process of the daemon, only set when this desktop app spawned it.
    daemon: Mutex<Option<Child>>,
}

impl AppState {
    fn runtime(&self) -> RuntimeState {
        let guard = match self.runtime.lock() {
            Ok(guard) => guard,
            Err(poisoned) => poisoned.into_inner(),
        };
        guard.clone()
    }

    fn set_runtime(&self, base_url: String, token: String, error: Option<String>) {
        let mut guard = match self.runtime.lock() {
            Ok(guard) => guard,
            Err(poisoned) => poisoned.into_inner(),
        };
        guard.base_url = base_url;
        guard.token = token;
        guard.error = error;
    }
}

struct BootResult {
    base_url: String,
    token: Option<String>,
    child: Option<Child>,
    error: Option<String>,
}

#[derive(Clone, Serialize)]
struct DaemonInfo {
    base_url: String,
    token: String,
    platform: String,
}

// ---------------------------------------------------------------------------
// Small encoding / validation helpers (pure, unit-testable)
// ---------------------------------------------------------------------------

/// Percent-encode a query-string component (RFC 3986 unreserved characters
/// are left as-is). Avoids an extra crate dependency.
fn pct_encode(input: &str) -> String {
    const HEX: &[u8; 16] = b"0123456789ABCDEF";
    let mut out = String::with_capacity(input.len());
    for &b in input.as_bytes() {
        if b.is_ascii_alphanumeric() || matches!(b, b'-' | b'_' | b'.' | b'~') {
            out.push(b as char);
        } else {
            out.push('%');
            out.push(HEX[(b >> 4) as usize] as char);
            out.push(HEX[(b & 0x0f) as usize] as char);
        }
    }
    out
}

fn fnv1a64(bytes: &[u8]) -> u64 {
    let mut hash: u64 = 0xcbf29ce484222325;
    for &b in bytes {
        hash ^= u64::from(b);
        hash = hash.wrapping_mul(0x100000001b3);
    }
    hash
}

fn validate_text_field(label: &str, value: &str, max_chars: usize) -> Result<(), String> {
    if value.chars().count() > max_chars {
        return Err(format!(
            "{label} is too long (maximum {max_chars} characters)"
        ));
    }
    if value.chars().any(|c| c.is_control()) {
        return Err(format!(
            "{label} must not contain control characters or line breaks"
        ));
    }
    Ok(())
}

/// Returns `(title_suffix, width, height, needs_device)` for a panel.
fn panel_spec(panel: &str) -> Option<(&'static str, f64, f64, bool)> {
    match panel {
        "apps" => Some(("Apps", 960.0, 700.0, true)),
        "files" => Some(("Files", 960.0, 700.0, true)),
        "device" => Some(("Device", 960.0, 700.0, true)),
        "pair" => Some(("Pair device", 520.0, 620.0, false)),
        "bluetooth" => Some(("Bluetooth", 520.0, 620.0, false)),
        _ => None,
    }
}

/// Only loopback HTTP URLs with an explicit port are allowed for viewer windows.
/// This matches the URL exposed by `pymobiledevice3 ... serve-web`.
fn validate_viewer_url(raw: &str) -> Result<String, String> {
    let url = raw.trim();
    if url.is_empty() {
        return Err("viewer URL is empty".to_string());
    }
    if url.len() > MAX_URL_LEN {
        return Err(format!(
            "viewer URL is too long (maximum {MAX_URL_LEN} bytes)"
        ));
    }
    if url.chars().any(|c| c.is_control() || c.is_whitespace() || c == '\\') {
        return Err("viewer URL contains invalid characters".to_string());
    }

    let rest = url.strip_prefix("http://").ok_or_else(|| {
        "only http://127.0.0.1:<port>/... or http://localhost:<port>/... URLs are allowed"
            .to_string()
    })?;
    let authority = rest.split(['/', '?', '#']).next().unwrap_or("");
    if authority.is_empty() || authority.contains('@') || !authority.is_ascii() {
        return Err("viewer URL has an invalid authority".to_string());
    }
    let (host, port_text) = authority.rsplit_once(':').ok_or_else(|| {
        "viewer URL must include an explicit port (for example http://127.0.0.1:43210/)"
            .to_string()
    })?;
    if host != "127.0.0.1" && host != "localhost" {
        return Err(format!(
            "viewer URL host must be 127.0.0.1 or localhost, got {host:?}"
        ));
    }
    if port_text.is_empty() || !port_text.bytes().all(|b| b.is_ascii_digit()) {
        return Err("viewer URL port is invalid".to_string());
    }
    let port: u16 = port_text
        .parse()
        .map_err(|_| "viewer URL port is out of range".to_string())?;
    if port == 0 {
        return Err("viewer URL port must be between 1 and 65535".to_string());
    }
    Ok(url.to_string())
}

fn sanitize_title(title: Option<String>) -> String {
    let fallback = "PhoneGlide Viewer".to_string();
    match title {
        Some(raw) => {
            let cleaned: String = raw.chars().filter(|c| !c.is_control()).collect();
            let cleaned = cleaned.trim();
            if cleaned.is_empty() {
                fallback
            } else {
                cleaned.chars().take(MAX_TITLE_LEN).collect()
            }
        }
        None => fallback,
    }
}

fn panel_window_label(panel: &str, device: &str) -> String {
    format!("panel-{panel}-{:016x}", fnv1a64(device.as_bytes()))
}

// ---------------------------------------------------------------------------
// Daemon discovery, spawn and token resolution
// ---------------------------------------------------------------------------

/// Parse `http(s)://host:port/...` into a host and port for reachability probes.
fn parse_http_host_port(raw: &str) -> Option<(String, u16)> {
    let trimmed = raw.trim();
    let (rest, default_port) = if let Some(rest) = trimmed.strip_prefix("http://") {
        (rest, 80u16)
    } else if let Some(rest) = trimmed.strip_prefix("https://") {
        (rest, 443u16)
    } else {
        return None;
    };
    let authority = rest.split(['/', '?', '#']).next()?;
    if authority.is_empty() || authority.contains('@') {
        return None;
    }
    if let Some(stripped) = authority.strip_prefix('[') {
        let (host, tail) = stripped.split_once(']')?;
        if let Some(port_text) = tail.strip_prefix(':') {
            let port: u16 = port_text.parse().ok()?;
            if port == 0 {
                return None;
            }
            return Some((format!("[{host}]"), port));
        }
        if tail.is_empty() {
            return Some((format!("[{host}]"), default_port));
        }
        return None;
    }
    match authority.rsplit_once(':') {
        Some((host, port_text)) => {
            let port: u16 = port_text.parse().ok()?;
            if host.is_empty() || port == 0 {
                return None;
            }
            Some((host.to_string(), port))
        }
        None => Some((authority.to_string(), default_port)),
    }
}

fn tcp_reachable(host: &str, port: u16, timeout: Duration) -> bool {
    let addrs: Vec<SocketAddr> = match (host, port).to_socket_addrs() {
        Ok(iter) => iter.collect(),
        Err(_) => return false,
    };
    for addr in addrs {
        if TcpStream::connect_timeout(&addr, timeout).is_ok() {
            return true;
        }
    }
    false
}

// ---------------------------------------------------------------------------
// Daemon health probe / identity verification
// ---------------------------------------------------------------------------

fn parse_http_response(raw: &[u8]) -> Result<(u16, String), String> {
    let text = String::from_utf8_lossy(raw);
    let (head, body) = if let Some(idx) = text.find("\r\n\r\n") {
        (&text[..idx], &text[idx + 4..])
    } else if let Some(idx) = text.find("\n\n") {
        (&text[..idx], &text[idx + 2..])
    } else {
        return Err("truncated HTTP response".to_string());
    };
    let status_line = head
        .lines()
        .next()
        .ok_or_else(|| "missing HTTP status line".to_string())?;
    let mut parts = status_line.split_whitespace();
    let protocol = parts.next().unwrap_or("");
    if !protocol.starts_with("HTTP/") {
        return Err("invalid HTTP status line".to_string());
    }
    let status = parts
        .next()
        .and_then(|value| value.parse::<u16>().ok())
        .ok_or_else(|| "invalid HTTP status code".to_string())?;
    Ok((status, body.trim().to_string()))
}

fn connect_loopback_http(base_url: &str) -> Result<TcpStream, String> {
    let Some((host, port)) = parse_http_host_port(base_url) else {
        return Err("invalid daemon base URL".to_string());
    };
    let host = host.trim_start_matches('[').trim_end_matches(']');
    let addrs: Vec<SocketAddr> = (host, port)
        .to_socket_addrs()
        .map_err(|err| format!("could not resolve {host}:{port}: {err}"))?
        .collect();
    for addr in addrs {
        if let Ok(stream) = TcpStream::connect_timeout(&addr, HEALTH_CONNECT_TIMEOUT) {
            return Ok(stream);
        }
    }
    Err(format!("could not connect to {host}:{port}"))
}

fn probe_health(base_url: &str, token: Option<&str>) -> Result<(u16, String), String> {
    let mut stream = connect_loopback_http(base_url)?;
    let _ = stream.set_read_timeout(Some(HEALTH_IO_TIMEOUT));
    let _ = stream.set_write_timeout(Some(HEALTH_IO_TIMEOUT));
    let authority = base_url
        .trim_end_matches('/')
        .strip_prefix("http://")
        .unwrap_or(base_url)
        .trim_end_matches('/');
    let mut request = format!(
        "GET /api/health HTTP/1.1\r\nHost: {authority}\r\nAccept: application/json\r\nConnection: close\r\n"
    );
    if let Some(token) = token {
        let clean = token.replace(['\r', '\n'], "");
        request.push_str(&format!("X-PhoneGlide-Token: {clean}\r\n"));
    }
    request.push_str("\r\n");
    stream
        .write_all(request.as_bytes())
        .map_err(|err| format!("could not send health probe: {err}"))?;
    let mut raw = Vec::new();
    let mut buf = [0u8; 2048];
    loop {
        match stream.read(&mut buf) {
            Ok(0) => break,
            Ok(n) => {
                raw.extend_from_slice(&buf[..n]);
                if raw.len() >= HEALTH_MAX_BYTES {
                    break;
                }
            }
            Err(err) => return Err(format!("could not read health probe response: {err}")),
        }
    }
    parse_http_response(&raw)
}

fn parse_semver3(raw: &str) -> Option<(u64, u64, u64)> {
    let core = raw
        .trim()
        .trim_start_matches('v')
        .split(['-', '+'])
        .next()?;
    let mut parts = core.split('.');
    let major = parts.next()?.parse::<u64>().ok()?;
    let minor = parts.next()?.parse::<u64>().ok()?;
    let patch = match parts.next() {
        Some(value) => value.parse::<u64>().ok()?,
        None => 0,
    };
    if parts.next().is_some() {
        return None;
    }
    Some((major, minor, patch))
}

fn daemon_version_compatible(daemon: &str, desktop: &str) -> bool {
    match (parse_semver3(daemon), parse_semver3(desktop)) {
        (Some(daemon), Some(desktop)) => {
            daemon.0 == desktop.0 && (daemon.1, daemon.2) >= (desktop.1, desktop.2)
        }
        _ => false,
    }
}

fn validate_health_body(body: &str, desktop_version: &str) -> Result<String, String> {
    let value: serde_json::Value = serde_json::from_str(body)
        .map_err(|err| format!("health response is not valid JSON ({err})"))?;
    if value.get("ok").and_then(|v| v.as_bool()) != Some(true) {
        return Err("health response does not report ok=true".to_string());
    }
    let app = value
        .get("app")
        .and_then(|v| v.as_str())
        .unwrap_or_default();
    if app != DAEMON_APP_ID {
        return Err(format!(
            "service identifies app={app:?}, expected {DAEMON_APP_ID:?} (not a PhoneGlide daemon)"
        ));
    }
    let version = value
        .get("version")
        .and_then(|v| v.as_str())
        .map(str::trim)
        .filter(|v| !v.is_empty())
        .ok_or_else(|| "health response is missing daemon version".to_string())?;
    if !daemon_version_compatible(version, desktop_version) {
        return Err(format!(
            "daemon version {version} is not compatible with desktop version {desktop_version}"
        ));
    }
    Ok(version.to_string())
}

fn verify_daemon_with_token(base_url: &str, token: &str) -> Result<String, String> {
    let (status, body) = probe_health(base_url, Some(token))?;
    match status {
        200 => validate_health_body(&body, DESKTOP_VERSION),
        401 => Err("the daemon rejected the API token".to_string()),
        404 => Err("the service does not expose /api/health".to_string()),
        other => Err(format!("unexpected health response HTTP {other}")),
    }
}

/// Verify an already-running daemon before trusting its port. Prefer an
/// unauthenticated health probe; if the daemon requires auth, load the token
/// only to retry the probe and verify the response before handing the token to
/// a webview.
fn verify_existing_daemon(base_url: &str) -> Result<String, String> {
    match probe_health(base_url, None) {
        Ok((200, body)) => {
            validate_health_body(&body, DESKTOP_VERSION)?;
            read_token()
        }
        Ok((401, _)) => {
            let token = read_token()?;
            verify_daemon_with_token(base_url, &token)?;
            Ok(token)
        }
        Ok((404, _)) => Err("the service does not expose /api/health".to_string()),
        Ok((other, _)) => Err(format!("unexpected health response HTTP {other}")),
        Err(err) => Err(format!("health probe failed: {err}")),
    }
}

// ---------------------------------------------------------------------------
// Daemon log forwarding / rotation
// ---------------------------------------------------------------------------

fn log_dir() -> PathBuf {
    #[cfg(target_os = "windows")]
    {
        if let Some(local) = env::var_os("LOCALAPPDATA") {
            if !local.is_empty() {
                return PathBuf::from(local).join("PhoneGlide").join("logs");
            }
        }
    }
    if let Some(dir) = config_dir() {
        return dir.join("logs");
    }
    env::temp_dir().join("phoneglide").join("logs")
}

fn daemon_log_path() -> PathBuf {
    log_dir().join("daemon.log")
}

fn rotated_log_path(path: &Path, index: u8) -> PathBuf {
    let mut name = path.as_os_str().to_os_string();
    name.push(format!(".{index}"));
    PathBuf::from(name)
}

fn rotate_daemon_log(path: &Path) {
    for index in (1..=DAEMON_LOG_ROTATIONS).rev() {
        let current = rotated_log_path(path, index);
        if index == DAEMON_LOG_ROTATIONS {
            let _ = fs::remove_file(&current);
        } else {
            let _ = fs::rename(&current, rotated_log_path(path, index + 1));
        }
    }
    let _ = fs::rename(path, rotated_log_path(path, 1));
}

fn append_daemon_log(line: &str) {
    let path = daemon_log_path();
    let _guard = match LOG_LOCK.lock() {
        Ok(guard) => guard,
        Err(poisoned) => poisoned.into_inner(),
    };
    if let Some(parent) = path.parent() {
        let _ = fs::create_dir_all(parent);
    }
    if let Ok(meta) = fs::metadata(&path) {
        if meta.len() >= DAEMON_LOG_MAX_BYTES {
            rotate_daemon_log(&path);
        }
    }
    if let Ok(mut file) = OpenOptions::new().create(true).append(true).open(&path) {
        let clean = line.replace(['\r', '\n'], " | ");
        let _ = writeln!(file, "{clean}");
    }
}

fn daemon_log_tail(max_lines: usize) -> Option<String> {
    let path = daemon_log_path();
    let meta = fs::metadata(&path).ok()?;
    if meta.len() == 0 {
        return None;
    }
    let start = meta.len().saturating_sub(DAEMON_LOG_TAIL_BYTES);
    let mut file = fs::File::open(&path).ok()?;
    file.seek(SeekFrom::Start(start)).ok()?;
    let mut raw = Vec::new();
    file.read_to_end(&mut raw).ok()?;
    let text = String::from_utf8_lossy(&raw);
    let lines: Vec<&str> = text.lines().collect();
    let start = lines.len().saturating_sub(max_lines);
    let tail = lines[start..].join("\n");
    if tail.trim().is_empty() {
        None
    } else {
        Some(tail)
    }
}

fn spawn_log_forwarder<R: Read + Send + 'static>(reader: R) {
    thread::spawn(move || {
        let mut reader = BufReader::new(reader);
        let mut buf = Vec::new();
        loop {
            buf.clear();
            match reader.read_until(b'\n', &mut buf) {
                Ok(0) => break,
                Ok(_) => {
                    let line = String::from_utf8_lossy(&buf);
                    append_daemon_log(line.trim_end_matches(['\r', '\n']));
                }
                Err(_) => break,
            }
        }
    });
}

fn finalize_boot_error(error: String) -> String {
    append_daemon_log(&format!("[desktop] setup failed: {error}"));
    match daemon_log_tail(DAEMON_LOG_TAIL_LINES) {
        Some(tail) => format!(
            "{error}\n\nRecent daemon log ({}):\n{tail}",
            daemon_log_path().display()
        ),
        None => error,
    }
}

// ---------------------------------------------------------------------------
// Window placement / persisted window state
// ---------------------------------------------------------------------------

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
struct SavedWindowState {
    x: i32,
    y: i32,
    width: u32,
    height: u32,
    #[serde(default)]
    maximized: bool,
}

type PhysicalRectTuple = (i32, i32, u32, u32);

/// Clamp a desired physical window rectangle to a monitor work area (excluding
/// taskbars/docks), enforcing a minimum size without pushing the window outside
/// the work area.
fn clamp_rect_to_work_area(
    desired: PhysicalRectTuple,
    work: PhysicalRectTuple,
    min_size: (u32, u32),
) -> PhysicalRectTuple {
    let work_w = work.2.max(1);
    let work_h = work.3.max(1);
    let min_w = min_size.0.min(work_w).max(1);
    let min_h = min_size.1.min(work_h).max(1);
    let width = desired.2.max(min_w).min(work_w);
    let height = desired.3.max(min_h).min(work_h);
    let max_x = work.0.saturating_add((work_w - width) as i32);
    let max_y = work.1.saturating_add((work_h - height) as i32);
    let x = desired.0.clamp(work.0, max_x);
    let y = desired.1.clamp(work.1, max_y);
    (x, y, width, height)
}

fn window_state_path() -> Option<PathBuf> {
    config_dir().map(|dir| dir.join("desktop-window-state.json"))
}

fn load_window_states() -> HashMap<String, SavedWindowState> {
    let Some(path) = window_state_path() else {
        return HashMap::new();
    };
    let Ok(meta) = fs::metadata(&path) else {
        return HashMap::new();
    };
    if meta.len() > MAX_WINDOW_STATE_BYTES {
        return HashMap::new();
    }
    let Ok(raw) = fs::read_to_string(&path) else {
        return HashMap::new();
    };
    serde_json::from_str::<HashMap<String, SavedWindowState>>(&raw).unwrap_or_default()
}

fn save_window_state_record(key: &str, state: SavedWindowState) {
    let Some(path) = window_state_path() else {
        return;
    };
    let _guard = match WINDOW_STATE_LOCK.lock() {
        Ok(guard) => guard,
        Err(poisoned) => poisoned.into_inner(),
    };
    let mut states = load_window_states();
    states.insert(key.to_string(), state);
    if let Some(parent) = path.parent() {
        let _ = fs::create_dir_all(parent);
    }
    if let Ok(raw) = serde_json::to_string_pretty(&states) {
        let _ = fs::write(&path, raw);
    }
}

fn capture_window_state(window: &WebviewWindow) -> Option<SavedWindowState> {
    if window.is_minimized().unwrap_or(false) {
        return None;
    }
    let position = window.outer_position().ok()?;
    let size = window.inner_size().ok()?;
    if size.width == 0 || size.height == 0 {
        return None;
    }
    Some(SavedWindowState {
        x: position.x,
        y: position.y,
        width: size.width,
        height: size.height,
        maximized: window.is_maximized().unwrap_or(false),
    })
}

fn save_window_state_for(window: &WebviewWindow, key: &str) {
    if let Some(state) = capture_window_state(window) {
        save_window_state_record(key, state);
    }
}

fn maybe_save_window_state_for(window: &WebviewWindow, key: &str) {
    let now_ms = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_millis() as u64)
        .unwrap_or(0);
    let last = LAST_WINDOW_SAVE_MS.load(Ordering::Relaxed);
    if now_ms.saturating_sub(last) < 500 {
        return;
    }
    LAST_WINDOW_SAVE_MS.store(now_ms, Ordering::Relaxed);
    save_window_state_for(window, key);
}

fn apply_window_placement(
    window: &WebviewWindow,
    state_key: &str,
    min_logical: (f64, f64),
    target_monitor: Option<&Monitor>,
) {
    let monitor = target_monitor
        .cloned()
        .or_else(|| window.current_monitor().ok().flatten())
        .or_else(|| window.app_handle().primary_monitor().ok().flatten());
    let Some(monitor) = monitor else {
        return;
    };
    let area = monitor.work_area();
    let work: PhysicalRectTuple = (
        area.position.x,
        area.position.y,
        area.size.width,
        area.size.height,
    );
    let scale = monitor.scale_factor();
    let scale = if scale.is_finite() && scale > 0.0 {
        scale
    } else {
        1.0
    };
    let min_px = (
        ((min_logical.0 * scale).round() as u32).max(1),
        ((min_logical.1 * scale).round() as u32).max(1),
    );

    if let Some(saved) = load_window_states().get(state_key).cloned() {
        if saved.width > 0 && saved.height > 0 {
            let (x, y, width, height) = clamp_rect_to_work_area(
                (saved.x, saved.y, saved.width, saved.height),
                work,
                min_px,
            );
            let _ = window.set_size(PhysicalSize::new(width, height));
            let _ = window.set_position(PhysicalPosition::new(x, y));
            if saved.maximized {
                let _ = window.set_maximized(true);
            }
            return;
        }
    }

    if let Ok(size) = window.inner_size() {
        let desired_w = size.width.max(1);
        let desired_h = size.height.max(1);
        let x = work
            .0
            .saturating_add(((work.2 as i64 - desired_w as i64) / 2) as i32);
        let y = work
            .1
            .saturating_add(((work.3 as i64 - desired_h as i64) / 2) as i32);
        let (x, y, width, height) = clamp_rect_to_work_area(
            (x, y, desired_w, desired_h),
            work,
            min_px,
        );
        let _ = window.set_size(PhysicalSize::new(width, height));
        let _ = window.set_position(PhysicalPosition::new(x, y));
    }
}

/// Accept only an HTTP loopback origin (optionally with a port), never
/// arbitrary hosts, HTTPS paths, or credentials.
fn validate_loopback_base_url(raw: &str) -> Option<String> {
    let trimmed = raw.trim().trim_end_matches('/');
    let rest = trimmed.strip_prefix("http://")?;
    if rest.contains('/') || rest.contains('?') || rest.contains('#') || rest.contains('@') {
        return None;
    }
    let (host, port_text) = if let Some(stripped) = rest.strip_prefix('[') {
        let (host, tail) = stripped.split_once(']')?;
        let port = tail.strip_prefix(':')?;
        (format!("[{host}]"), port)
    } else {
        let (host, port) = rest.rsplit_once(':')?;
        (host.to_string(), port)
    };
    if host != "127.0.0.1" && host != "localhost" && host != "[::1]" {
        return None;
    }
    let port: u16 = port_text.parse().ok()?;
    if port == 0 {
        return None;
    }
    Some(format!("http://{host}:{port}"))
}

/// Daemon executable names to look for, in order. macOS app bundles use
/// `phoneglide-daemon` because the bundle's main executable is `PhoneGlide`
/// and default APFS volumes are case-insensitive; plain `phoneglide` remains
/// as a fallback for Homebrew/CLI installs.
fn daemon_names() -> &'static [&'static str] {
    if cfg!(windows) {
        &["phoneglide.exe"]
    } else if cfg!(target_os = "macos") {
        &["phoneglide-daemon", "phoneglide"]
    } else {
        &["phoneglide"]
    }
}

fn daemon_file_name() -> &'static str {
    daemon_names()[0]
}

fn path_is_file(path: &Path) -> bool {
    path.is_file()
}

/// Locate the Go daemon binary in the documented order:
/// PHONEGLIDE_BIN, next to the desktop executable, PATH, then dev checkouts.
fn find_daemon_binary() -> Option<PathBuf> {
    let names = daemon_names();
    if let Ok(raw) = env::var("PHONEGLIDE_BIN") {
        let trimmed = raw.trim();
        if !trimmed.is_empty() {
            let candidate = PathBuf::from(trimmed);
            if candidate.is_dir() {
                return names
                    .iter()
                    .map(|name| candidate.join(name))
                    .find(|path| path_is_file(path));
            }
            return Some(candidate);
        }
    }

    // 1. Next to the current executable (sidecar layout).
    if let Ok(exe) = env::current_exe() {
        if let Some(dir) = exe.parent() {
            for name in names {
                let candidate = dir.join(name);
                if path_is_file(&candidate) {
                    return Some(candidate);
                }
            }
        }
    }

    // 2. On PATH.
    if let Some(path_var) = env::var_os("PATH") {
        for dir in env::split_paths(&path_var) {
            for name in names {
                let candidate = dir.join(name);
                if path_is_file(&candidate) {
                    return Some(candidate);
                }
            }
        }
    }

    // 3. Development checkout paths, relative to desktop/ (and to the
    //    Cargo target directory when launched with `cargo run`). Release
    //    builds never execute binaries from the current working directory.
    if cfg!(debug_assertions) {
        let mut candidates: Vec<PathBuf> = Vec::new();
        let manifest_dir = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
        let mut add_dev = |dir: PathBuf| {
            for name in names {
                candidates.push(dir.join("bin").join(name));
            }
        };
        add_dev(manifest_dir.clone());
        add_dev(manifest_dir.join(".."));
        add_dev(manifest_dir.join("..").join(".."));
        if let Ok(exe) = env::current_exe() {
            if let Some(dir) = exe.parent() {
                add_dev(dir.join("..").join(".."));
                add_dev(dir.join("..").join("..").join(".."));
            }
        }
        if let Ok(cwd) = env::current_dir() {
            add_dev(cwd.join(".."));
            add_dev(cwd.join("..").join(".."));
            add_dev(cwd);
        }
        if let Some(candidate) = candidates.into_iter().find(|candidate| path_is_file(candidate)) {
            return Some(candidate);
        }
    }
    // Also skip the desktop executable itself on case-insensitive macOS
    // volumes when looking up the daemon next to the app binary.
    None
}

fn spawn_daemon(binary: &Path) -> io::Result<Child> {
    let mut command = Command::new(binary);
    command
        .arg("serve")
        .arg("--addr")
        .arg(DEFAULT_ADDR)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());

    #[cfg(unix)]
    {
        use std::os::unix::process::CommandExt;
        // Own process group so terminal signals aimed at the desktop shell do
        // not race with explicit shutdown in ExitRequested.
        command.process_group(0);
    }
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        // CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP
        command.creation_flags(0x0800_0000 | 0x0000_0200);
    }

    let mut child = command.spawn()?;
    if let Some(stdout) = child.stdout.take() {
        spawn_log_forwarder(stdout);
    }
    if let Some(stderr) = child.stderr.take() {
        spawn_log_forwarder(stderr);
    }
    Ok(child)
}

fn wait_for_port(child: &mut Child) -> Result<(), String> {
    let start = Instant::now();
    loop {
        // Check the child before trusting the port: a fast-exiting child or a
        // foreign listener on the same port must not be reported as success.
        match child.try_wait() {
            Ok(Some(status)) => {
                return Err(format!(
                    "the daemon exited before listening on {DEFAULT_ADDR} ({status})"
                ));
            }
            Ok(None) => {}
            Err(err) => {
                return Err(format!("could not check daemon process status: {err}"));
            }
        }
        if tcp_reachable("127.0.0.1", 17665, Duration::from_millis(250)) {
            match child.try_wait() {
                Ok(Some(status)) => {
                    return Err(format!(
                        "the daemon exited while starting on {DEFAULT_ADDR} ({status})"
                    ));
                }
                Ok(None) => return Ok(()),
                Err(err) => {
                    return Err(format!("could not check daemon process status: {err}"));
                }
            }
        }
        if start.elapsed() >= STARTUP_TIMEOUT {
            return Err(format!(
                "the daemon did not start listening on {DEFAULT_ADDR} within {} seconds",
                STARTUP_TIMEOUT.as_secs()
            ));
        }
        thread::sleep(Duration::from_millis(100));
    }
}

fn config_dir() -> Option<PathBuf> {
    if let Ok(raw) = env::var("PHONEGLIDE_CONFIG_DIR") {
        let trimmed = raw.trim();
        if !trimmed.is_empty() {
            return Some(PathBuf::from(trimmed));
        }
    }

    #[cfg(target_os = "windows")]
    {
        if let Some(appdata) = env::var_os("APPDATA") {
            if !appdata.is_empty() {
                return Some(PathBuf::from(appdata).join("phoneglide"));
            }
        }
        if let Some(profile) = env::var_os("USERPROFILE") {
            if !profile.is_empty() {
                return Some(
                    PathBuf::from(profile)
                        .join("AppData")
                        .join("Roaming")
                        .join("phoneglide"),
                );
            }
        }
        None
    }

    #[cfg(target_os = "macos")]
    {
        env::var_os("HOME")
            .filter(|home| !home.is_empty())
            .map(|home| {
                PathBuf::from(home)
                    .join("Library")
                    .join("Application Support")
                    .join("phoneglide")
            })
    }

    #[cfg(all(unix, not(target_os = "macos")))]
    {
        if let Some(xdg) = env::var_os("XDG_CONFIG_HOME") {
            if !xdg.is_empty() {
                return Some(PathBuf::from(xdg).join("phoneglide"));
            }
        }
        env::var_os("HOME")
            .filter(|home| !home.is_empty())
            .map(|home| PathBuf::from(home).join(".config").join("phoneglide"))
    }
}

fn read_token() -> Result<String, String> {
    if let Ok(env_token) = env::var("PHONEGLIDE_TOKEN") {
        let trimmed = env_token.trim();
        if !trimmed.is_empty() {
            return Ok(trimmed.to_string());
        }
    }

    let Some(dir) = config_dir() else {
        return Err(
            "Could not determine the PhoneGlide config directory. Run `phoneglide serve` once to create the API token, or set PHONEGLIDE_TOKEN to the daemon's token."
                .to_string(),
        );
    };
    let token_path = dir.join("token");
    match fs::read_to_string(&token_path) {
        Ok(contents) => {
            let token = contents.trim();
            if token.is_empty() {
                Err(format!(
                    "PhoneGlide API token file at {} is empty. Run `phoneglide serve` once to regenerate it, or set PHONEGLIDE_TOKEN.",
                    token_path.display()
                ))
            } else {
                Ok(token.to_string())
            }
        }
        Err(err) if err.kind() == io::ErrorKind::NotFound => Err(format!(
            "PhoneGlide API token was not found at {} (and PHONEGLIDE_TOKEN is not set). Run `phoneglide serve` once to create the token, or set PHONEGLIDE_TOKEN to the daemon's token.",
            token_path.display()
        )),
        Err(err) => Err(format!(
            "Could not read the PhoneGlide API token at {}: {}. Run `phoneglide serve` once or set PHONEGLIDE_TOKEN.",
            token_path.display(),
            err
        )),
    }
}

fn kill_child_tree(child: &mut Child) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        let pid = child.id();
        let root = env::var_os("SystemRoot")
            .filter(|value| !value.is_empty())
            .map(PathBuf::from)
            .unwrap_or_else(|| PathBuf::from(r"C:\Windows"));
        let taskkill = root.join("System32").join("taskkill.exe");
        let _ = Command::new(&taskkill)
            .arg("/PID")
            .arg(pid.to_string())
            .arg("/T")
            .arg("/F")
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .creation_flags(0x0800_0000)
            .status();
    }
    let _ = child.kill();
    let _ = child.wait();
}

fn bootstrap() -> BootResult {
    let mut base_url = DEFAULT_BASE_URL.to_string();
    let mut token: Option<String> = None;
    let mut child_state: Option<Child> = None;
    let mut boot_error: Option<String> = None;

    // 1. PHONEGLIDE_URL wins when it is set, loopback-only, and reachable.
    if let Ok(raw) = env::var("PHONEGLIDE_URL") {
        if let Some(clean) = validate_loopback_base_url(&raw) {
            if let Some((host, port)) = parse_http_host_port(&clean) {
                if tcp_reachable(&host, port, Duration::from_millis(700)) {
                    match verify_existing_daemon(&clean) {
                        Ok(found_token) => {
                            base_url = clean;
                            token = Some(found_token);
                        }
                        Err(err) => {
                            boot_error = Some(format!(
                                "Refusing to use the service at {clean}: {err}. Stop that process or point PHONEGLIDE_URL at a compatible PhoneGlide daemon."
                            ));
                        }
                    }
                }
            }
        }
    }

    // 2. Otherwise verify/start the default daemon on 127.0.0.1:17665.
    if boot_error.is_none() && token.is_none() {
        if tcp_reachable("127.0.0.1", 17665, Duration::from_millis(500)) {
            match verify_existing_daemon(DEFAULT_BASE_URL) {
                Ok(found_token) => token = Some(found_token),
                Err(err) => {
                    boot_error = Some(format!(
                        "Refusing to use the service already listening on {DEFAULT_ADDR}: {err}. Stop the foreign process or choose another PHONEGLIDE_URL."
                    ));
                }
            }
        } else {
            match find_daemon_binary() {
                Some(binary) => match spawn_daemon(&binary) {
                    Ok(mut child) => match wait_for_port(&mut child) {
                        Ok(()) => match read_token() {
                            Ok(found_token) => {
                                match verify_daemon_with_token(DEFAULT_BASE_URL, &found_token) {
                                    Ok(_) => {
                                        token = Some(found_token);
                                        child_state = Some(child);
                                    }
                                    Err(err) => {
                                        kill_child_tree(&mut child);
                                        boot_error = Some(format!(
                                            "The daemon started from {} failed its health check on {DEFAULT_ADDR}: {}",
                                            binary.display(),
                                            err
                                        ));
                                    }
                                }
                            }
                            Err(err) => {
                                kill_child_tree(&mut child);
                                boot_error = Some(err);
                            }
                        },
                        Err(err) => {
                            kill_child_tree(&mut child);
                            boot_error = Some(format!(
                                "Failed to start the PhoneGlide daemon from {}: {}. Install the daemon or set PHONEGLIDE_BIN to its path.",
                                binary.display(),
                                err
                            ));
                        }
                    },
                    Err(err) => {
                        boot_error = Some(format!(
                            "Failed to launch the PhoneGlide daemon from {}: {}. Install the daemon or set PHONEGLIDE_BIN to its path.",
                            binary.display(),
                            err
                        ));
                    }
                },
                None => {
                    boot_error = Some(format!(
                        "Could not find the PhoneGlide daemon binary. Put `{0}` next to the PhoneGlide app, install it on PATH, or set PHONEGLIDE_BIN to its full path. Alternatively set PHONEGLIDE_URL to an already-running daemon.",
                        daemon_file_name()
                    ));
                }
            }
        }
    }

    if boot_error.is_none() && token.is_none() {
        boot_error = Some(format!(
            "The PhoneGlide daemon is not reachable on {DEFAULT_ADDR}. Run `phoneglide serve` or set PHONEGLIDE_URL."
        ));
    }

    if let Some(err) = boot_error.take() {
        boot_error = Some(finalize_boot_error(err));
    }

    BootResult {
        base_url,
        token,
        child: child_state,
        error: boot_error,
    }
}

fn request_daemon_shutdown(base_url: &str, token: &str) -> bool {
    let Some((host, port)) = parse_http_host_port(base_url) else {
        return false;
    };
    let host = host.trim_start_matches('[').trim_end_matches(']');
    let Ok(addrs) = (host, port).to_socket_addrs() else {
        return false;
    };
    let mut stream = None;
    for addr in addrs {
        if let Ok(connected) = TcpStream::connect_timeout(&addr, Duration::from_millis(500)) {
            stream = Some(connected);
            break;
        }
    }
    let Some(mut stream) = stream else {
        return false;
    };
    let _ = stream.set_read_timeout(Some(Duration::from_millis(800)));
    let _ = stream.set_write_timeout(Some(Duration::from_millis(800)));
    let authority = base_url
        .strip_prefix("http://")
        .unwrap_or(base_url)
        .trim_end_matches('/');
    let req = format!(
        "POST /api/shutdown HTTP/1.1\r\nHost: {authority}\r\nX-PhoneGlide-Token: {}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
        token.replace(['\r', '\n'], "")
    );
    if std::io::Write::write_all(&mut stream, req.as_bytes()).is_err() {
        return false;
    }
    let mut buf = [0u8; 32];
    match std::io::Read::read(&mut stream, &mut buf) {
        Ok(n) if n > 0 => String::from_utf8_lossy(&buf[..n]).starts_with("HTTP/1.1 200"),
        _ => false,
    }
}

fn stop_daemon(state: &AppState) {
    let runtime = state.runtime();
    let mut guard = match state.daemon.lock() {
        Ok(guard) => guard,
        Err(poisoned) => poisoned.into_inner(),
    };
    if let Some(mut child) = guard.take() {
        if !runtime.token.is_empty() {
            let _ = request_daemon_shutdown(&runtime.base_url, &runtime.token);
            let deadline = Instant::now() + DAEMON_SHUTDOWN_GRACE;
            while Instant::now() < deadline {
                match child.try_wait() {
                    Ok(Some(_)) => return,
                    Ok(None) => {}
                    Err(_) => break,
                }
                thread::sleep(Duration::from_millis(50));
            }
        }
        kill_child_tree(&mut child);
    }
}

// ---------------------------------------------------------------------------
// Window helpers and Tauri commands
// ---------------------------------------------------------------------------

fn create_or_focus_window(
    app: &AppHandle,
    label: &str,
    url: &str,
    title: &str,
    width: f64,
    height: f64,
    target_monitor: Option<&Monitor>,
) -> Result<(), String> {
    if let Some(window) = app.get_webview_window(label) {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
        return Ok(());
    }

    let parsed = url
        .parse()
        .map_err(|err| format!("invalid window URL: {err}"))?;
    let window = WebviewWindowBuilder::new(app, label, WebviewUrl::External(parsed))
        .title(title)
        .inner_size(width, height)
        .min_inner_size(420.0, 360.0)
        .build()
        .map_err(|err| format!("failed to open native window: {err}"))?;
    apply_window_placement(&window, label, (420.0, 360.0), target_monitor);
    Ok(())
}

fn build_panel_url(base_url: &str, token: &str, panel: &str, device: Option<&str>) -> String {
    let mut url = format!(
        "{}/?panel={}#token={}",
        base_url.trim_end_matches('/'),
        pct_encode(panel),
        pct_encode(token)
    );
    if let Some(device) = device {
        url = format!(
            "{}/?panel={}&device={}#token={}",
            base_url.trim_end_matches('/'),
            pct_encode(panel),
            pct_encode(device),
            pct_encode(token)
        );
    }
    url
}

#[tauri::command]
fn open_panel(
    app: AppHandle,
    source: WebviewWindow,
    state: State<'_, AppState>,
    panel: String,
    device: String,
) -> Result<(), String> {
    let runtime = state.runtime();
    if let Some(err) = &runtime.error {
        return Err(err.clone());
    }
    if runtime.token.is_empty() {
        return Err("PhoneGlide daemon is not ready".to_string());
    }

    let Some((panel_title, width, height, needs_device)) = panel_spec(&panel) else {
        return Err(format!(
            "invalid panel {panel:?}; expected one of apps, files, device, pair, bluetooth"
        ));
    };
    validate_text_field("device", &device, MAX_DEVICE_LEN)?;

    let effective_device = if needs_device {
        if device.trim().is_empty() {
            return Err(format!("device is required for panel {panel:?}"));
        }
        Some(device.as_str())
    } else {
        None
    };
    let device_key = effective_device.unwrap_or("");
    let label = panel_window_label(&panel, device_key);
    let url = build_panel_url(&runtime.base_url, &runtime.token, &panel, effective_device);
    let title = format!("{panel_title} · PhoneGlide");
    let target_monitor = source.current_monitor().ok().flatten();
    create_or_focus_window(
        &app,
        &label,
        &url,
        &title,
        width,
        height,
        target_monitor.as_ref(),
    )
}

#[tauri::command]
fn open_viewer(
    app: AppHandle,
    source: WebviewWindow,
    url: String,
    title: Option<String>,
) -> Result<(), String> {
    let clean_url = validate_viewer_url(&url)?;
    let clean_title = sanitize_title(title);
    let counter = VIEWER_COUNTER.fetch_add(1, Ordering::Relaxed);
    let label = format!("viewer-{counter}");
    let target_monitor = source.current_monitor().ok().flatten();
    create_or_focus_window(
        &app,
        &label,
        &clean_url,
        &clean_title,
        1000.0,
        760.0,
        target_monitor.as_ref(),
    )
}

#[tauri::command]
fn daemon_info(state: State<'_, AppState>) -> Result<DaemonInfo, String> {
    let runtime = state.runtime();
    if let Some(err) = &runtime.error {
        return Err(err.clone());
    }
    Ok(DaemonInfo {
        base_url: runtime.base_url,
        token: runtime.token,
        platform: env::consts::OS.to_string(),
    })
}

#[tauri::command]
fn retry_setup(app: AppHandle, state: State<'_, AppState>) -> Result<(), String> {
    stop_daemon(&state);
    let boot = bootstrap();
    let error = boot.error.clone();
    let base_url = boot.base_url.clone();
    let token = boot.token.clone().unwrap_or_default();
    {
        let mut guard = match state.daemon.lock() {
            Ok(guard) => guard,
            Err(poisoned) => poisoned.into_inner(),
        };
        *guard = boot.child;
    }
    state.set_runtime(base_url.clone(), token.clone(), error.clone());

    let Some(window) = app.get_webview_window("main") else {
        return Err("the main PhoneGlide window is not available".to_string());
    };
    if let Some(err) = error {
        let script = format!(
            "if (window.__PHONEGLIDE_SET_ERROR__) window.__PHONEGLIDE_SET_ERROR__({});",
            serde_json::to_string(&err).map_err(|e| e.to_string())?
        );
        let _ = window.eval(script);
        return Err(err);
    }
    let url = format!(
        "{}/#token={}",
        base_url.trim_end_matches('/'),
        pct_encode(&token)
    );
    let parsed = url
        .parse()
        .map_err(|err| format!("invalid daemon URL: {err}"))?;
    window
        .navigate(parsed)
        .map_err(|err| format!("failed to open PhoneGlide UI: {err}"))?;
    let _ = window.set_title("PhoneGlide");
    Ok(())
}

#[tauri::command]
fn quit_app(app: AppHandle, state: State<'_, AppState>) -> Result<(), String> {
    stop_daemon(&state);
    app.exit(0);
    Ok(())
}

fn show_main(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

fn focused_or_main_window(app: &AppHandle) -> Option<WebviewWindow> {
    for window in app.webview_windows().values() {
        if window.is_focused().unwrap_or(false) {
            return Some(window.clone());
        }
    }
    app.get_webview_window("main")
}

fn handle_menu_event(app: &AppHandle, event: tauri::menu::MenuEvent) {
    match event.id().as_ref() {
        "show" => show_main(app),
        "reload" => {
            if let Some(window) = focused_or_main_window(app) {
                let _ = window.eval("window.location.reload()");
            }
        }
        "fullscreen" => {
            if let Some(window) = focused_or_main_window(app) {
                let is_fullscreen = window.is_fullscreen().unwrap_or(false);
                let _ = window.set_fullscreen(!is_fullscreen);
            }
        }
        "quit" => {
            if let Some(state) = app.try_state::<AppState>() {
                stop_daemon(&state);
            }
            app.exit(0);
        }
        _ => {}
    }
}

fn state_key_for_label(app: &AppHandle, label: &str) -> String {
    if label == "main" {
        if let Some(state) = app.try_state::<AppState>() {
            if state.runtime().error.is_some() {
                return "setup".to_string();
            }
        }
    }
    label.to_string()
}

fn setup_native_chrome(
    app: &mut tauri::App,
    main_window: &tauri::WebviewWindow,
    state_key: &'static str,
) -> Result<(), Box<dyn std::error::Error>> {
    let show_item = MenuItemBuilder::with_id("show", "Show PhoneGlide")
        .accelerator("CmdOrCtrl+Shift+O")
        .build(app)?;
    let reload_item = MenuItemBuilder::with_id("reload", "Reload")
        .accelerator("CmdOrCtrl+R")
        .build(app)?;
    let fullscreen_item = MenuItemBuilder::with_id("fullscreen", "Toggle Fullscreen")
        .accelerator("F11")
        .build(app)?;
    let quit_item = MenuItemBuilder::with_id("quit", "Quit PhoneGlide")
        .accelerator("CmdOrCtrl+Q")
        .build(app)?;

    let app_menu = MenuBuilder::new(app)
        .item(&show_item)
        .item(&reload_item)
        .item(&fullscreen_item)
        .separator()
        .item(&quit_item)
        .build()?;
    app.set_menu(app_menu)?;

    let tray_show = MenuItemBuilder::with_id("show", "Show PhoneGlide").build(app)?;
    let tray_quit = MenuItemBuilder::with_id("quit", "Quit PhoneGlide").build(app)?;
    let tray_menu = MenuBuilder::new(app)
        .item(&tray_show)
        .separator()
        .item(&tray_quit)
        .build()?;
    let mut tray_builder = TrayIconBuilder::with_id("phoneglide-tray")
        .tooltip("PhoneGlide")
        .menu(&tray_menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| handle_menu_event(app, event))
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show_main(tray.app_handle());
            }
        });
    if let Some(icon) = app.default_window_icon() {
        tray_builder = tray_builder.icon(icon.clone());
    }
    match tray_builder.build(app) {
        Ok(_) => {
            TRAY_READY.store(true, Ordering::Relaxed);
        }
        Err(err) => {
            eprintln!("PhoneGlide tray icon unavailable on this desktop: {err}");
        }
    }

    if TRAY_READY.load(Ordering::Relaxed) {
        let window = main_window.clone();
        main_window.on_window_event(move |event| {
            if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                api.prevent_close();
                save_window_state_for(&window, state_key);
                let _ = window.hide();
            }
        });
    }
    Ok(())
}

fn setup(app: &mut tauri::App) -> Result<(), Box<dyn std::error::Error>> {
    let boot = bootstrap();
    let base_url = boot.base_url.clone();
    let token = boot.token.clone().unwrap_or_default();
    let error = boot.error.clone();

    app.manage(AppState {
        runtime: Mutex::new(RuntimeState {
            base_url: base_url.clone(),
            token: token.clone(),
            error: error.clone(),
        }),
        daemon: Mutex::new(boot.child),
    });

    let is_error = error.is_some();
    let main_window = if let Some(err) = error {
        eprintln!("PhoneGlide desktop setup failed: {err}");
        let init_script = format!(
            "window.__PHONEGLIDE_ERROR__ = {};",
            serde_json::to_string(&err)?
        );
        WebviewWindowBuilder::new(app, "main", WebviewUrl::App("error.html".into()))
            .title("PhoneGlide — Setup required")
            .inner_size(720.0, 560.0)
            .min_inner_size(520.0, 420.0)
            .initialization_script(&init_script)
            .build()?
    } else {
        let url = format!(
            "{}/#token={}",
            base_url.trim_end_matches('/'),
            pct_encode(&token)
        );
        let parsed = url.parse()?;
        WebviewWindowBuilder::new(app, "main", WebviewUrl::External(parsed))
            .title("PhoneGlide")
            .inner_size(1180.0, 800.0)
            .min_inner_size(760.0, 520.0)
            .build()?
    };
    let state_key = if is_error { "setup" } else { "main" };
    let min_size = if is_error {
        (520.0, 420.0)
    } else {
        (760.0, 520.0)
    };
    apply_window_placement(&main_window, state_key, min_size, None);
    setup_native_chrome(app, &main_window, state_key)?;
    Ok(())
}

fn main() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_main(app);
        }))
        .setup(setup)
        .invoke_handler(tauri::generate_handler![
            open_panel,
            open_viewer,
            daemon_info,
            quit_app,
            retry_setup
        ])
        .build(tauri::generate_context!())
        .expect("error while building PhoneGlide desktop shell");

    app.run(|app_handle, event| match event {
        tauri::RunEvent::ExitRequested { .. } => {
            if let Some(window) = app_handle.get_webview_window("main") {
                let key = state_key_for_label(app_handle, "main");
                save_window_state_for(&window, &key);
            }
            if let Some(state) = app_handle.try_state::<AppState>() {
                stop_daemon(&state);
            }
        }
        tauri::RunEvent::WindowEvent { label, event, .. } => {
            if matches!(
                event,
                tauri::WindowEvent::Moved(_) | tauri::WindowEvent::Resized(_)
            ) {
                if let Some(window) = app_handle.get_webview_window(&label) {
                    let key = state_key_for_label(app_handle, &label);
                    maybe_save_window_state_for(&window, &key);
                }
            }
        }
        _ => {}
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn percent_encoding_escapes_query_delimiters() {
        assert_eq!(pct_encode("abc-_.~"), "abc-_.~");
        assert_eq!(pct_encode("a b&c=d/e"), "a%20b%26c%3Dd%2Fe");
        assert_eq!(pct_encode("android:192.168.1.8:43965"), "android%3A192.168.1.8%3A43965");
        assert_eq!(pct_encode("é"), "%C3%A9");
    }

    #[test]
    fn panel_spec_covers_all_supported_panels() {
        for panel in ["apps", "files", "device", "pair", "bluetooth"] {
            assert!(panel_spec(panel).is_some(), "missing panel {panel}");
        }
        assert!(panel_spec("settings").is_none());
        let pair = panel_spec("pair").unwrap();
        assert_eq!((pair.1, pair.2, pair.3), (520.0, 620.0, false));
        let apps = panel_spec("apps").unwrap();
        assert_eq!((apps.1, apps.2, apps.3), (960.0, 700.0, true));
    }

    #[test]
    fn viewer_url_validation_only_allows_loopback_http() {
        assert!(validate_viewer_url("http://127.0.0.1:43210/").is_ok());
        assert!(validate_viewer_url("http://localhost:5555/index.html?token=x").is_ok());
        assert!(validate_viewer_url("http://127.0.0.1:1").is_ok());

        assert!(validate_viewer_url("https://127.0.0.1:43210/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1:0/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1:99999/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1:abc/").is_err());
        assert!(validate_viewer_url("http://example.com:43210/").is_err());
        assert!(validate_viewer_url("http://localhost.evil.com:43210/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1:1234@evil.com/").is_err());
        assert!(validate_viewer_url("http://127.0.0.1:1234/a\r\nb").is_err());
        assert!(validate_viewer_url("http://\\127.0.0.1:1234/").is_err());
        assert!(validate_viewer_url("file:///etc/passwd").is_err());
    }

    #[test]
    fn title_and_text_validation_are_bounded() {
        assert_eq!(sanitize_title(None), "PhoneGlide Viewer");
        assert_eq!(sanitize_title(Some("  My Phone\r\n ".into())), "My Phone");
        assert_eq!(sanitize_title(Some("".into())), "PhoneGlide Viewer");
        assert_eq!(sanitize_title(Some("x".repeat(500))).chars().count(), MAX_TITLE_LEN);

        assert!(validate_text_field("device", "android:abc", MAX_DEVICE_LEN).is_ok());
        assert!(validate_text_field("device", "android:abc\n", MAX_DEVICE_LEN).is_err());
        assert!(validate_text_field("device", &"x".repeat(MAX_DEVICE_LEN + 1), MAX_DEVICE_LEN).is_err());
    }

    #[test]
    fn panel_url_encodes_device_and_omits_it_when_absent() {
        let url = build_panel_url(
            "http://127.0.0.1:17665/",
            "tok+en",
            "apps",
            Some("android:192.168.1.8:43965"),
        );
        assert_eq!(
            url,
            "http://127.0.0.1:17665/?panel=apps&device=android%3A192.168.1.8%3A43965#token=tok%2Ben"
        );
        let pair_url = build_panel_url("http://127.0.0.1:17665", "abc", "pair", None);
        assert_eq!(pair_url, "http://127.0.0.1:17665/?panel=pair#token=abc");
        assert_eq!(
            validate_loopback_base_url("http://127.0.0.1:17665/").as_deref(),
            Some("http://127.0.0.1:17665")
        );
        assert_eq!(validate_loopback_base_url("https://example.com"), None);
        assert_eq!(validate_loopback_base_url("http://example.com:17665"), None);
        assert_eq!(validate_loopback_base_url("http://127.0.0.1:17665/path"), None);
    }

    #[test]
    fn panel_labels_are_stable_and_safe() {
        let a = panel_window_label("apps", "android:abc");
        let b = panel_window_label("apps", "android:abc");
        let c = panel_window_label("apps", "android:def");
        assert_eq!(a, b);
        assert_ne!(a, c);
        assert!(a.chars().all(|ch| ch.is_ascii_alphanumeric() || ch == '-'));
    }

    #[test]
    fn host_port_parser_handles_default_and_custom_urls() {
        assert_eq!(
            parse_http_host_port("http://127.0.0.1:17665/?token=x"),
            Some(("127.0.0.1".into(), 17665))
        );
        assert_eq!(
            parse_http_host_port("http://localhost:9000"),
            Some(("localhost".into(), 9000))
        );
        assert_eq!(
            parse_http_host_port("https://example.com/path"),
            Some(("example.com".into(), 443))
        );
        assert_eq!(parse_http_host_port("ftp://example.com"), None);
        assert_eq!(parse_http_host_port("http://user@host:1/"), None);
    }

    #[test]
    fn health_response_parsing_and_validation_reject_foreign_listeners() {
        let (status, body) = parse_http_response(
            b"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"ok\":true,\"app\":\"phoneglide\",\"version\":\"1.1.2\"}",
        )
        .unwrap();
        assert_eq!(status, 200);
        assert_eq!(validate_health_body(&body, "1.1.2").unwrap(), "1.1.2");

        let (status, _) = parse_http_response(
            b"HTTP/1.1 401 Unauthorized\r\nContent-Length: 0\r\n\r\n",
        )
        .unwrap();
        assert_eq!(status, 401);
        assert!(parse_http_response(b"garbage").is_err());

        assert!(validate_health_body(
            r#"{"ok":true,"app":"other","version":"1.1.2"}"#,
            "1.1.2"
        )
        .is_err());
        assert!(validate_health_body(r#"{"ok":true,"version":"1.1.2"}"#, "1.1.2").is_err());
        assert!(validate_health_body(r#"{"ok":false,"app":"phoneglide","version":"1.1.2"}"#, "1.1.2").is_err());
        assert!(validate_health_body(r#"{"ok":true,"app":"phoneglide","version":"1.1.1"}"#, "1.1.2").is_err());
        assert!(validate_health_body(
            r#"{"ok":true,"app":"phoneglide","version":"2.0.0"}"#,
            "1.1.2"
        )
        .is_err());
        assert!(validate_health_body(
            r#"{"ok":true,"app":"phoneglide","version":"1.1.9"}"#,
            "1.1.2"
        )
        .is_ok());
        assert!(validate_health_body(
            r#"{"ok":true,"app":"phoneglide","version":"1.2.0"}"#,
            "1.1.2"
        )
        .is_ok());
    }

    #[test]
    fn window_rect_is_clamped_to_work_area() {
        let work = (-1920, 40, 1920, 1040);
        let min = (760, 520);
        assert_eq!(
            clamp_rect_to_work_area((100, 100, 1180, 800), work, min),
            (-1180, 100, 1180, 800)
        );
        assert_eq!(
            clamp_rect_to_work_area((-2500, -100, 900, 600), work, min),
            (-1920, 40, 900, 600)
        );
        assert_eq!(
            clamp_rect_to_work_area((500, 500, 400, 300), work, min),
            (-760, 500, 760, 520)
        );
        assert_eq!(
            clamp_rect_to_work_area((0, 0, 4000, 3000), work, min),
            (-1920, 40, 1920, 1040)
        );
    }
}
