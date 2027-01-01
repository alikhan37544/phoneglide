// Package model contains the wire types shared by the daemon, CLI, and UI.
package model

import "time"

const (
	DriverAndroid = "android"
	DriverIOS     = "ios"

	TransportUSB       = "usb"
	TransportWiFi      = "wifi"
	TransportBluetooth = "bluetooth"
	TransportUnknown   = "unknown"

	StateOnline       = "online"
	StateOffline      = "offline"
	StateUnauthorized = "unauthorized"
	StatePairing      = "pairing"
	StateError        = "error"

	KindMirror    = "mirror"
	KindApp       = "app"
	KindDesktop   = "desktop"
	KindIOSMirror = "ios-mirror" // pymobiledevice3 serve-web (browser HEVC WebCodecs)
	KindIOSNative = "ios-native" // pymobiledevice3 serve-vnc + PhoneGlide native viewer (server-side decode)
	KindAirPlay   = "airplay"

	SessionStarting = "starting"
	SessionRunning  = "running"
	SessionExited   = "exited"
	SessionError    = "error"
)

type Capabilities struct {
	Mirror         bool     `json:"mirror"`
	Control        bool     `json:"control"`
	MultiWindow    bool     `json:"multi_window"`
	VirtualDisplay bool     `json:"virtual_display"`
	Apps           bool     `json:"apps"`
	Files          bool     `json:"files"`
	Clipboard      bool     `json:"clipboard"`
	Audio          bool     `json:"audio"`
	Wireless       bool     `json:"wireless"`
	Bluetooth      bool     `json:"bluetooth"`
	Screenshot     bool     `json:"screenshot"`
	AirPlay        bool     `json:"airplay,omitempty"`
	CoreDevice     bool     `json:"coredevice,omitempty"`
	Notes          []string `json:"notes,omitempty"`
}

type Device struct {
	ID           string       `json:"id"`
	Driver       string       `json:"driver"`
	Name         string       `json:"name"`
	Model        string       `json:"model"`
	OS           string       `json:"os"`
	Serial       string       `json:"serial"`
	Transport    string       `json:"transport"`
	Address      string       `json:"address,omitempty"`
	State        string       `json:"state"`
	Battery      int          `json:"battery"`
	Capabilities Capabilities `json:"capabilities"`
}

type DeviceDetail struct {
	Device
	Detail map[string]string `json:"detail,omitempty"`
}

type App struct {
	Package string `json:"package"`
	Label   string `json:"label"`
	System  bool   `json:"system"`
}

type FileEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified,omitempty"`
}

type Session struct {
	ID        string     `json:"id"`
	DeviceID  string     `json:"device_id"`
	Driver    string     `json:"driver"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Package   string     `json:"package,omitempty"`
	State     string     `json:"state"`
	PID       int        `json:"pid"`
	URL       string     `json:"url,omitempty"`
	Port      int        `json:"port,omitempty"`
	Quality   string     `json:"quality,omitempty"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// SessionOptions mirrors the optional scrcpy/session preferences sent by clients.
type SessionOptions struct {
	NoAudio       bool   `json:"no_audio"`
	TurnScreenOff bool   `json:"turn_screen_off"`
	StayAwake     bool   `json:"stay_awake"`
	AlwaysOnTop   bool   `json:"always_on_top"`
	MaxSize       int    `json:"max_size"`
	BitRate       string `json:"bit_rate"`
	MaxFPS        int    `json:"max_fps"`
	Fullscreen    bool   `json:"fullscreen"`
	// Decoder overrides the iOS mirror pipeline for this session:
	// "native" (works everywhere), "webcodecs" (browser HEVC), or "auto".
	Decoder string `json:"decoder,omitempty"`
}

type SessionRequest struct {
	DeviceID string         `json:"device_id"`
	Kind     string         `json:"kind"`
	Package  string         `json:"package,omitempty"`
	Title    string         `json:"title,omitempty"`
	Width    int            `json:"width,omitempty"`
	Height   int            `json:"height,omitempty"`
	DPI      int            `json:"dpi,omitempty"`
	Options  SessionOptions `json:"options,omitempty"`
}

type MDNSService struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Address string `json:"address"`
}

type Discovery struct {
	MDNS      []MDNSService `json:"mdns"`
	MDNSError string        `json:"mdns_error,omitempty"`
}

type Tools struct {
	ADB           bool   `json:"adb"`
	Scrcpy        bool   `json:"scrcpy"`
	PyMobile      bool   `json:"pymobiledevice3"`
	UxPlay        bool   `json:"uxplay"`
	BluetoothCtl  bool   `json:"bluetoothctl"`
	NMCLI         bool   `json:"nmcli"`
	Usbmuxd       bool   `json:"usbmuxd"`
	DeviceID      bool   `json:"idevice_id"`
	DeviceInfo    bool   `json:"ideviceinfo"`
	QREncode      bool   `json:"qrencode"`
	IFuse         bool   `json:"ifuse"`
	Platform      string `json:"platform"`
	ScrcpyVersion string `json:"scrcpy_version,omitempty"`
}

type State struct {
	Devices        []Device           `json:"devices"`
	Sessions       []Session          `json:"sessions"`
	Platform       string             `json:"platform"`
	Version        string             `json:"version"`
	Tools          Tools              `json:"tools"`
	Discovery      Discovery          `json:"discovery"`
	SavedEndpoints []string           `json:"saved_endpoints,omitempty"`
	Remembered     []RememberedDevice `json:"remembered_devices,omitempty"`
	Dependencies   Dependencies       `json:"dependencies"`
}

// Dependency describes one host tool managed by PhoneGlide's automatic
// per-user dependency installer.
type Dependency struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required"`
	Installed   bool   `json:"installed"`
	Managed     bool   `json:"managed,omitempty"`
	Version     string `json:"version,omitempty"`
	Path        string `json:"path,omitempty"`
	State       string `json:"state"`
	Progress    int    `json:"progress,omitempty"`
	Message     string `json:"message,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Dependencies is the live status of host tool provisioning.
type Dependencies struct {
	ManagedDir string       `json:"managed_dir,omitempty"`
	Installing bool         `json:"installing"`
	Ready      bool         `json:"ready"`
	Items      []Dependency `json:"items"`
}

// RememberedDevice is a persisted paired/connected device shown even when it
// is currently offline. Pairing secrets stay in adb/usbmuxd/pymobiledevice3.
type RememberedDevice struct {
	Driver   string `json:"driver"` // android | ios
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Serial   string `json:"serial,omitempty"`
	Host     string `json:"host,omitempty"`
	Address  string `json:"address,omitempty"`
	LastSeen string `json:"last_seen,omitempty"`
}
