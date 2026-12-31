package core

import (
	"testing"

	"github.com/alikhan37544/phoneglide/internal/model"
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
	for _, want := range []string{"-s", "192.168.1.8:43965", "--no-audio", "--turn-screen-off", "--stay-awake", "--always-on-top", "--max-size=1024", "--video-bit-rate=8M", "--max-fps=60"} {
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
	for _, want := range []string{"--new-display=1920x1080/240", "--flex-display", "--start-app=org.mozilla.firefox", "--keep-active", "--no-vd-system-decorations"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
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
}

func TestBuildAndroidArgsDesktop(t *testing.T) {
	args, err := buildAndroidArgs(androidDevice(), model.SessionRequest{Kind: model.KindDesktop}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--new-display=1600x1000/160", "--flex-display", "--keep-active"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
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
