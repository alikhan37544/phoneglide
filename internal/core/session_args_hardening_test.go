package core

import (
	"strings"
	"testing"

	"github.com/alikhan37544/phoneglide/internal/model"
)

func argsContainPrefix(args []string, prefix string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return true
		}
	}
	return false
}

func argAfter(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func TestHardeningAndroidArgsMaxSizeAndFlex(t *testing.T) {
	dev := androidDevice()
	dev.Capabilities.Audio = false

	// Main-display mirror is never flex, so --max-size caps apply and clamp.
	mirror := model.SessionRequest{Kind: model.KindMirror, Options: model.SessionOptions{MaxSize: 100}}
	args, err := buildAndroidArgs(dev, mirror, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--max-size=256") || !contains(args, "--max-fps=60") {
		t.Fatalf("low max-size clamp args = %v", args)
	}
	if contains(args, "--flex-display") {
		t.Fatalf("mirror must not use flex display: %v", args)
	}
	mirror.Options.MaxSize = 99999
	args, err = buildAndroidArgs(dev, mirror, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--max-size=7680") {
		t.Fatalf("high max-size clamp args = %v", args)
	}

	// Quality profile supplies max-size when the caller did not request one.
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror}, "balanced")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--max-size=1280") || !contains(args, "--video-bit-rate=4M") || !contains(args, "--max-fps=60") {
		t.Fatalf("balanced mirror args = %v", args)
	}

	// Flex virtual displays must not emit --max-size (even from options), while
	// fixed virtual displays still honor the explicit option or profile.
	appReq := model.SessionRequest{Kind: model.KindApp, Package: "com.example.app", Options: model.SessionOptions{MaxSize: 1024}}
	flexArgs, err := buildAndroidArgsWithFlex(dev, appReq, "balanced", true)
	if err != nil {
		t.Fatal(err)
	}
	if argsContainPrefix(flexArgs, "--max-size") || !contains(flexArgs, "--flex-display") {
		t.Fatalf("flex app args = %v", flexArgs)
	}
	fixedArgs, err := buildAndroidArgsWithFlex(dev, appReq, "balanced", false)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(fixedArgs, "--max-size=1024") || contains(fixedArgs, "--flex-display") {
		t.Fatalf("fixed app args = %v", fixedArgs)
	}
	appReq.Options.MaxSize = 0
	fixedArgs, err = buildAndroidArgsWithFlex(dev, appReq, "balanced", false)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(fixedArgs, "--max-size=1280") {
		t.Fatalf("fixed app profile max-size args = %v", fixedArgs)
	}

	desktopReq := model.SessionRequest{Kind: model.KindDesktop, Options: model.SessionOptions{MaxSize: 900}}
	flexArgs, err = buildAndroidArgsWithFlex(dev, desktopReq, "auto", true)
	if err != nil {
		t.Fatal(err)
	}
	if argsContainPrefix(flexArgs, "--max-size") || !contains(flexArgs, "--flex-display") {
		t.Fatalf("flex desktop args = %v", flexArgs)
	}
	fixedArgs, err = buildAndroidArgsWithFlex(dev, desktopReq, "auto", false)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(fixedArgs, "--max-size=900") {
		t.Fatalf("fixed desktop max-size args = %v", fixedArgs)
	}
}

func TestHardeningAndroidArgsClampsTitlesAndOptions(t *testing.T) {
	dev := androidDevice()
	dev.Name = "Pixel & Co"

	echo := model.SessionRequest{Kind: model.KindMirror, Options: model.SessionOptions{
		NoAudio: true, AlwaysOnTop: true, Fullscreen: true, TurnScreenOff: true, StayAwake: true,
		BitRate: " 8M ", MaxFPS: 999,
	}}
	args, err := buildAndroidArgs(dev, echo, "auto")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--render-fit=letterbox", "--no-audio", "--always-on-top", "-f", "--turn-screen-off", "--stay-awake", "--video-bit-rate=8M", "--max-fps=240"} {
		if !contains(args, want) {
			t.Errorf("missing %q in %v", want, args)
		}
	}
	if got := argAfter(args, "--window-title"); got != "PhoneGlide — Pixel & Co" {
		t.Errorf("window title = %q in %v", got, args)
	}
	// Stable ordering/argument shape: serial is always the value after -s.
	if len(args) < 2 || args[0] != "-s" || args[1] != dev.Serial {
		t.Fatalf("serial args malformed: %v", args)
	}
	// Titles already prefixed are not double-prefixed.
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror, Title: "PhoneGlide Custom"}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if got := argAfter(args, "--window-title"); got != "PhoneGlide Custom" {
		t.Fatalf("prefixed title = %q in %v", got, args)
	}
	// Default app title uses package when no title is supplied.
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if got := argAfter(args, "--window-title"); got != "PhoneGlide — com.example.app" {
		t.Fatalf("app title = %q in %v", got, args)
	}

	// FPS <= 0 falls back to the profile default (120 for high_fps).
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror, Options: model.SessionOptions{MaxFPS: -1}}, "high_fps")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--max-fps=120") {
		t.Fatalf("negative fps fallback args = %v", args)
	}
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindMirror, Options: model.SessionOptions{MaxFPS: 1}}, "high_fps")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--max-fps=1") {
		t.Fatalf("min fps args = %v", args)
	}

	// App/desktop display dimensions clamp and default.
	appReq := model.SessionRequest{Kind: model.KindApp, Package: "com.example.app", Width: 10, Height: 99999, DPI: 1}
	args, err = buildAndroidArgs(dev, appReq, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--new-display=320x7680/72") {
		t.Fatalf("clamped app display args = %v", args)
	}
	appReq = model.SessionRequest{Kind: model.KindApp, Package: "com.example.app", Width: 1, Height: 1, DPI: 99999}
	args, err = buildAndroidArgs(dev, appReq, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--new-display=320x320/640") {
		t.Fatalf("second clamped app display args = %v", args)
	}
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--new-display=1280x900/160") {
		t.Fatalf("default app display args = %v", args)
	}
	args, err = buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindDesktop}, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "--new-display=1600x1000/160") {
		t.Fatalf("default desktop display args = %v", args)
	}
}

func TestHardeningAndroidArgsCapabilityAndKindErrors(t *testing.T) {
	dev := androidDevice()
	noMirror := dev
	noMirror.Capabilities.Mirror = false
	if _, err := buildAndroidArgs(noMirror, model.SessionRequest{Kind: model.KindMirror}, "auto"); err == nil {
		t.Fatal("device without mirror capability should fail")
	}
	noMulti := dev
	noMulti.Capabilities.MultiWindow = false
	if _, err := buildAndroidArgs(noMulti, model.SessionRequest{Kind: model.KindApp, Package: "com.example.app"}, "auto"); err == nil {
		t.Fatal("app mode without multi-window should fail")
	}
	noVD := dev
	noVD.Capabilities.VirtualDisplay = false
	if _, err := buildAndroidArgs(noVD, model.SessionRequest{Kind: model.KindDesktop}, "auto"); err == nil {
		t.Fatal("desktop mode without virtual display should fail")
	}
	for _, pkg := range []string{"", "bad package", "com..example", "-com.example", "com.example;rm -rf /", "a"} {
		if _, err := buildAndroidArgs(dev, model.SessionRequest{Kind: model.KindApp, Package: pkg}, "auto"); err == nil {
			t.Errorf("invalid package %q should fail", pkg)
		}
	}
	for _, kind := range []string{model.KindIOSMirror, model.KindAirPlay, model.KindIOSNative, "bogus"} {
		if _, err := buildAndroidArgs(dev, model.SessionRequest{Kind: kind}, "auto"); err == nil {
			t.Errorf("kind %q should be rejected on Android", kind)
		}
	}
}
