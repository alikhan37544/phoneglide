package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alikhan37544/phoneglide/internal/android"
	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/ios"
	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/settings"
)

func androidDevice() model.Device {
	return model.Device{
		ID: "android:192.168.1.8:43965", Driver: model.DriverAndroid, Serial: "192.168.1.8:43965", Name: "vivo X200T", Transport: model.TransportWiFi,
		Capabilities: model.Capabilities{Mirror: true, Control: true, MultiWindow: true, VirtualDisplay: true, Audio: true},
	}
}

func contains(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestBuildAndroidArgsMirror(t *testing.T) {
	req := model.SessionRequest{Kind: model.KindMirror, Options: model.SessionOptions{NoAudio: true, TurnScreenOff: true, StayAwake: true, AlwaysOnTop: true, MaxSize: 1024, BitRate: "8M"}}
	args, err := buildAndroidArgs(androidDevice(), req, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-s", "192.168.1.8:43965", "--render-fit=letterbox", "--no-audio", "--turn-screen-off", "--stay-awake", "--always-on-top", "--max-size=1024", "--video-bit-rate=8M", "--max-fps=60"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	if contains(args, "--new-display") {
		t.Errorf("mirror must not create a virtual display: %v", args)
	}
}

func TestBuildAndroidArgsApp(t *testing.T) {
	req := model.SessionRequest{Kind: model.KindApp, Package: "org.mozilla.firefox", Width: 1920, Height: 1080, DPI: 240}
	args, err := buildAndroidArgs(androidDevice(), req, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--render-fit=letterbox", "--new-display=1920x1080/240", "--flex-display", "--start-app=org.mozilla.firefox", "--keep-active", "--no-vd-system-decorations"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	for _, unwanted := range []string{"--capture-orientation=@", "--capture-orientation"} {
		if contains(args, unwanted) {
			t.Errorf("unexpected %q in app args: %v", unwanted, args)
		}
	}
	// Orientation-locked apps use a fixed virtual display (no flex) so they
	// rotate once and scale/letterbox instead of fighting the window shape.
	fixedArgs, err := buildAndroidArgsWithFlex(androidDevice(), req, "auto", false)
	if err != nil {
		t.Fatal(err)
	}
	if contains(fixedArgs, "--flex-display") {
		t.Errorf("fixed-orientation app must not use flex display: %v", fixedArgs)
	}
	for _, want := range []string{"--render-fit=letterbox", "--new-display=1920x1080/240", "--start-app=org.mozilla.firefox", "--keep-active", "--no-vd-system-decorations"} {
		if !contains(fixedArgs, want) {
			t.Errorf("fixed app missing %q in %v", want, fixedArgs)
		}
	}
	// clamp and validate
	if _, err := buildAndroidArgs(androidDevice(), model.SessionRequest{Kind: model.KindApp, Package: "bad package"}, "auto"); err == nil {
		t.Fatal("expected invalid package error")
	}
	dev := androidDevice()
	dev.Capabilities.MultiWindow = false
	if _, err := buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "auto"); err == nil {
		t.Fatal("expected multi-window capability error")
	}
}

func TestBuildAndroidArgsQualityProfiles(t *testing.T) {
	dev := androidDevice()
	args, err := buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror}, "data_saver")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--max-size=720", "--video-bit-rate=800K", "--max-fps=30"} {
		if !contains(args, want) {
			t.Errorf("data_saver missing %q in %v", want, args)
		}
	}
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror}, "high_fps")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--max-size=1600", "--video-bit-rate=12M", "--max-fps=120"} {
		if !contains(args, want) {
			t.Errorf("high_fps missing %q in %v", want, args)
		}
	}
	usb := dev
	usb.Transport = model.TransportUSB
	args, err = buildAndroidArgs(usb, model.SessionRequest{Kind: model.KindMirror}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if contains(args, "--max-size=1280") || contains(args, "--max-fps=60") == false {
		t.Errorf("auto USB args unexpected: %v", args)
	}
	wifi := dev
	wifi.Transport = model.TransportWiFi
	args, err = buildAndroidArgs(wifi, model.SessionRequest{Kind: model.KindMirror}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--max-size") || strings.HasPrefix(a, "--video-bit-rate") {
			t.Errorf("auto Wi-Fi must stay full-size like USB, got %q in %v", a, args)
		}
	}
	if !contains(args, "--max-fps=60") {
		t.Errorf("auto Wi-Fi missing --max-fps=60: %v", args)
	}
	// Flex app windows must not cap their virtual display size, otherwise they
	// cannot match arbitrary window shapes/sizes.
	appArgs, err := buildAndroidArgsWithFlex(dev, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "data_saver", true)
	if err != nil {
		t.Fatal(err)
	}
	if contains(appArgs, "--max-size=720") || !contains(appArgs, "--video-bit-rate=800K") || !contains(appArgs, "--max-fps=30") {
		t.Errorf("flex app quality args unexpected: %v", appArgs)
	}
	// Fixed-orientation app windows keep the stream cap but still scale.
	fixedArgs, err := buildAndroidArgsWithFlex(dev, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "data_saver", false)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(fixedArgs, "--max-size=720") {
		t.Errorf("fixed app profile cap missing: %v", fixedArgs)
	}
}

func TestBuildAndroidArgsDesktop(t *testing.T) {
	args, err := buildAndroidArgs(androidDevice(), model.SessionRequest{Kind: model.KindDesktop}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--render-fit=letterbox", "--new-display=1600x1000/160", "--flex-display", "--keep-active"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	for _, unwanted := range []string{"--capture-orientation=@", "--capture-orientation"} {
		if contains(args, unwanted) {
			t.Errorf("unexpected %q in desktop args: %v", unwanted, args)
		}
	}
	if contains(args, "--no-vd-system-decorations") {
		t.Errorf("desktop mode should keep system decorations: %v", args)
	}
}

func TestValidateAddress(t *testing.T) {
	good := map[string]string{"192.168.1.8:43965": "192.168.1.8:43965", "192.168.1.8": "192.168.1.8:5555", "phone.local:5555": "phone.local:5555"}
	for in, want := range good {
		got, err := validateAddress(in)
		if err != nil || got != want {
			t.Errorf("validateAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-s", "host name", "host:0", "host:99999", "host/evil", "host:abc"} {
		if _, err := validateAddress(bad); err == nil {
			t.Errorf("validateAddress(%q) should fail", bad)
		}
	}
}

func TestIOSVersionDetection(t *testing.T) {
	if !iosSupportsCoreDevice("iOS 27.3.1") || iosSupportsCoreDevice("iOS 18.7") || iosSupportsCoreDevice("") {
		t.Fatal("iOS version support mismatch")
	}
}

type fakeConnectRunner struct {
	mdns string
}

func (f *fakeConnectRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if len(args) >= 2 && args[0] == "mdns" {
		return []byte(f.mdns), nil
	}
	if len(args) >= 2 && args[0] == "connect" {
		if args[1] == "192.168.1.50:41305" {
			return []byte("failed to connect to '192.168.1.50:41305'"), errors.New("exit status 1")
		}
		if args[1] == "192.168.1.50:45678" {
			return []byte("connected to 192.168.1.50:45678"), nil
		}
		return []byte("failed"), errors.New("exit status 1")
	}
	return nil, nil
}

func TestReconnectSavedResolvesStalePortViaMDNS(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	c := &Core{
		android:     android.New("", ""),
		ios:         ios.New("", "", "", ""),
		androidConn: connect.Android{ADB: "adb", Runner: &fakeConnectRunner{mdns: "List of discovered mdns services\nadb-phone-abc _adb-tls-connect._tcp 192.168.1.50:45678\n"}},
		saved:       connect.SavedEndpoints{Path: filepath.Join(dir, "endpoints.json")},
		settings:    settings.NewStore(settingsPath),
		sessions:    map[string]*sessionEntry{},
		launching:   map[string]bool{},
	}
	if err := c.addSaved("192.168.1.50:41305"); err != nil {
		t.Fatal(err)
	}
	c.ReconnectSaved(context.Background())
	got := c.savedList()
	if len(got) != 1 || got[0] != "192.168.1.50:45678" {
		t.Fatalf("saved endpoints after reconnect = %v, want updated mDNS port", got)
	}
}

func TestAndroidQualityChangeRestartsActiveSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-scrcpy.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &Core{
		android:   android.New("", script),
		settings:  settings.NewStore(filepath.Join(dir, "settings.json")),
		sessions:  map[string]*sessionEntry{},
		launching: map[string]bool{},
	}
	dev := androidDevice()
	dev.Transport = model.TransportUSB
	req := model.SessionRequest{DeviceID: dev.ID, Kind: model.KindMirror}
	first, err := c.startAndroidSession(context.Background(), req, dev)
	if err != nil {
		t.Fatal(err)
	}
	quality := "data_saver"
	if _, err := c.UpdateSettingsAll(nil, nil, &quality); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sessions := c.ListSessions()
	if len(sessions) != 1 {
		t.Fatalf("sessions after quality restart = %d (%+v), want 1", len(sessions), sessions)
	}
	if sessions[0].Quality != "data_saver" {
		t.Fatalf("quality = %q, want data_saver", sessions[0].Quality)
	}
	if sessions[0].ID == first.ID {
		t.Fatalf("expected a restarted session id, still %q", first.ID)
	}
	if sessions[0].State != model.SessionRunning {
		t.Fatalf("state = %q, want running", sessions[0].State)
	}
}
