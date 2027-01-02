package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/ios"
	"github.com/alikhan37544/phoneglide/internal/model"
)

type ringBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *ringBuffer) Write(p []byte) (int, error) {
	const max = 16 * 1024
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.buf.Len()+len(p) > max {
		data := append(r.buf.Bytes(), p...)
		if len(data) > max {
			data = data[len(data)-max:]
		}
		r.buf.Reset()
		r.buf.Write(data)
	} else {
		r.buf.Write(p)
	}
	return len(p), nil
}

func (r *ringBuffer) LastLine() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	text := strings.TrimSpace(r.buf.String())
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			if len(line) > 500 {
				line = line[:500] + "…"
			}
			return line
		}
	}
	return ""
}

type sessionEntry struct {
	session model.Session
	req     model.SessionRequest
	dev     model.Device
	cancel  context.CancelFunc
	done    chan struct{}
	output  *ringBuffer
	cmd     *exec.Cmd
}

func newSessionID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("s-%d", time.Now().UnixNano())
	}
	return "s-" + hex.EncodeToString(buf)
}

func (c *Core) reserveLaunch(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.launching[key] {
		return errors.New("a session for this device is already starting")
	}
	c.launching[key] = true
	return nil
}

func (c *Core) releaseLaunch(key string) {
	c.mu.Lock()
	delete(c.launching, key)
	c.mu.Unlock()
}

func (c *Core) ListSessions() []model.Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]model.Session, 0, len(c.sessions))
	for _, e := range c.sessions {
		out = append(out, e.session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (c *Core) GetSession(id string) (model.Session, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.sessions[id]
	if !ok {
		return model.Session{}, false
	}
	return e.session, true
}

func (c *Core) updateSession(id string, fn func(*model.Session)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.sessions[id]; ok {
		fn(&e.session)
	}
}

func (c *Core) stopEntry(e *sessionEntry, wait time.Duration) bool {
	if e == nil {
		return true
	}
	e.cancel()
	select {
	case <-e.done:
		return true
	case <-time.After(wait):
		forceKillCommand(e.cmd)
		select {
		case <-e.done:
			return true
		case <-time.After(2 * time.Second):
			return false
		}
	}
}

func (c *Core) StopSession(id string) error {
	c.mu.Lock()
	e, ok := c.sessions[id]
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("session %q not found", id)
	}
	/* A session that has already exited/failed is dismissed (removed from the
	   list) by the next stop request; active sessions are stopped first and
	   remain visible as ended until dismissed. */
	if e.session.State == model.SessionExited || e.session.State == model.SessionError {
		delete(c.sessions, id)
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	if !c.stopEntry(e, 4*time.Second) {
		return errors.New("session did not stop in time")
	}
	return nil
}

const (
	maxSessionsTotal = 40
	maxEndedSessions = 10
)

func sessionIdentity(s model.Session) string {
	return s.DeviceID + "\x00" + s.Kind + "\x00" + s.Package
}

func (c *Core) pruneSessionsLocked() {
	activeKeys := map[string]bool{}
	for _, e := range c.sessions {
		if e.session.State == model.SessionStarting || e.session.State == model.SessionRunning {
			activeKeys[sessionIdentity(e.session)] = true
		}
	}
	ended := make([]*sessionEntry, 0)
	for _, e := range c.sessions {
		if e.session.State == model.SessionExited || e.session.State == model.SessionError {
			ended = append(ended, e)
		}
	}
	// Newest first so one ended entry per logical window is retained.
	sort.Slice(ended, func(i, j int) bool {
		ti, tj := ended[i].session.CreatedAt, ended[j].session.CreatedAt
		if ti.Equal(tj) {
			return ended[i].session.ID > ended[j].session.ID
		}
		return ti.After(tj)
	})
	seenEnded := map[string]bool{}
	for _, e := range ended {
		key := sessionIdentity(e.session)
		if activeKeys[key] || seenEnded[key] {
			delete(c.sessions, e.session.ID)
			continue
		}
		seenEnded[key] = true
	}
	remaining := make([]*sessionEntry, 0)
	for _, e := range c.sessions {
		if e.session.State == model.SessionExited || e.session.State == model.SessionError {
			remaining = append(remaining, e)
		}
	}
	sort.Slice(remaining, func(i, j int) bool {
		ti, tj := remaining[i].session.CreatedAt, remaining[j].session.CreatedAt
		if ti.Equal(tj) {
			return remaining[i].session.ID < remaining[j].session.ID
		}
		return ti.Before(tj)
	})
	for (len(remaining) > maxEndedSessions || len(c.sessions) > maxSessionsTotal) && len(remaining) > 0 {
		delete(c.sessions, remaining[0].session.ID)
		remaining = remaining[1:]
	}
}

// DismissEndedSessions removes every exited/error session from memory.
func (c *Core) DismissEndedSessions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	removed := 0
	for id, e := range c.sessions {
		if e.session.State == model.SessionExited || e.session.State == model.SessionError {
			delete(c.sessions, id)
			removed++
		}
	}
	return removed
}

func (c *Core) Close() {
	c.mu.Lock()
	c.closed = true
	entries := make([]*sessionEntry, 0, len(c.sessions))
	for _, e := range c.sessions {
		entries = append(entries, e)
	}
	c.mu.Unlock()
	if deps := c.dependencyManager(); deps != nil {
		deps.Close()
	}
	for _, e := range entries {
		e.cancel()
	}
	deadline := time.After(2 * time.Second)
	waitEntries := func() []*sessionEntry {
		var remaining []*sessionEntry
		for _, e := range entries {
			select {
			case <-e.done:
			default:
				remaining = append(remaining, e)
			}
		}
		return remaining
	}
	for {
		remaining := waitEntries()
		if len(remaining) == 0 {
			return
		}
		select {
		case <-deadline:
			entries = remaining
			goto force
		case <-time.After(50 * time.Millisecond):
		}
	}
force:
	for _, e := range entries {
		forceKillCommand(e.cmd)
	}
	killDeadline := time.After(2 * time.Second)
	for {
		remaining := waitEntries()
		if len(remaining) == 0 {
			return
		}
		select {
		case <-killDeadline:
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (c *Core) StartSession(ctx context.Context, req model.SessionRequest) (*model.Session, error) {
	if req.DeviceID == "" {
		return nil, errors.New("device_id is required")
	}
	dev, err := c.deviceByID(ctx, req.DeviceID)
	if err != nil {
		return nil, err
	}
	if dev.State != model.StateOnline {
		return nil, fmt.Errorf("device is %s; accept the debugging/trust prompt on the phone", dev.State)
	}
	if req.Kind == "" {
		req.Kind = model.KindMirror
	}
	f := c.features()
	if dev.Driver == model.DriverIOS && req.Kind == model.KindAirPlay {
		if !f.AirPlay {
			return nil, errors.New("AirPlay mirroring is disabled in Settings → Features")
		}
		if !dev.Capabilities.AirPlay {
			return nil, errors.New("AirPlay mirroring needs UxPlay installed on the host")
		}
	} else {
		iosMirrorKind := req.Kind == model.KindMirror || req.Kind == model.KindIOSMirror || req.Kind == model.KindIOSNative
		if !f.Mirror {
			return nil, errors.New("mirroring is disabled in Settings → Features")
		}
		if iosMirrorKind && dev.Driver == model.DriverIOS {
			coreDeviceReady := iosSupportsCoreDevice(dev.OS) && f.IOSCoreDevice && dev.Capabilities.CoreDevice
			if req.Kind == model.KindIOSMirror || req.Kind == model.KindIOSNative {
				if !coreDeviceReady {
					return nil, errors.New("iOS CoreDevice mirroring requires iOS 27+ and pymobiledevice3")
				}
				if req.Kind == model.KindIOSNative {
					req.Kind = model.KindIOSNative
				} else if c.resolveIOSDecoder(req.Options.Decoder) == "webcodecs" {
					req.Kind = model.KindIOSMirror
				} else {
					req.Kind = model.KindIOSNative
				}
			} else if coreDeviceReady {
				if c.resolveIOSDecoder(req.Options.Decoder) == "webcodecs" {
					req.Kind = model.KindIOSMirror
				} else {
					req.Kind = model.KindIOSNative
				}
			} else if f.AirPlay && dev.Capabilities.AirPlay {
				req.Kind = model.KindAirPlay
			} else {
				return nil, errors.New("iOS mirroring requires iOS 27+ with CoreDevice or the AirPlay fallback")
			}
		}
	}
	if !f.Audio || !dev.Capabilities.Audio {
		req.Options.NoAudio = true
	}
	switch dev.Driver {
	case model.DriverAndroid:
		return c.startAndroidSession(ctx, req, dev)
	case model.DriverIOS:
		return c.startIOSSession(req, dev)
	default:
		return nil, fmt.Errorf("unsupported driver %q", dev.Driver)
	}
}

func iosSupportsCoreDevice(osName string) bool {
	version := strings.TrimPrefix(osName, "iOS ")
	major, _ := ios.ParseVersion(version)
	return major >= 27
}

func clampInt(v, min, max, def int) int {
	if v == 0 {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func defaultTitle(dev model.Device, req model.SessionRequest) string {
	base := req.Title
	if base == "" {
		switch req.Kind {
		case model.KindApp:
			base = req.Package
		default:
			base = dev.Name
		}
	}
	if !strings.HasPrefix(base, "PhoneGlide") {
		base = "PhoneGlide — " + base
	}
	return base
}

// androidQualityArgs maps a mirror quality profile to scrcpy limits. Auto keeps
// the native resolution on every transport so Wi-Fi windows scale/fill exactly
// like USB; bandwidth/quality tradeoffs are explicit profiles.
func androidQualityArgs(dev model.Device, quality string) (maxSize int, bitRate string, maxFPS int) {
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "high_fps":
		return 1600, "12M", 120
	case "balanced":
		return 1280, "4M", 60
	case "sharp":
		return 1920, "12M", 60
	case "data_saver":
		return 720, "800K", 30
	default: // auto
		return 0, "", 60
	}
}

func buildAndroidArgs(dev model.Device, req model.SessionRequest, quality string) ([]string, error) {
	return buildAndroidArgsWithFlex(dev, req, quality, req.Kind != model.KindMirror)
}

// buildAndroidArgsWithFlex builds scrcpy arguments. flex enables a resizable
// virtual display that tracks the window (for apps that can reflow); pass
// false for orientation-locked apps so Android rotates once and scrcpy
// letterbox-scales the result instead of entering a rotation/resize loop when
// the window is maximized or reshaped.
func buildAndroidArgsWithFlex(dev model.Device, req model.SessionRequest, quality string, flex bool) ([]string, error) {
	if dev.Capabilities.Mirror == false {
		return nil, errors.New("device does not support mirroring in its current state")
	}
	title := defaultTitle(dev, req)
	args := []string{"-s", dev.Serial, "--window-title", title}
	// Keep Android video letterboxed and smoothly scaled whenever the window
	// is resized, maximized, or fullscreened. Scrcpy 5.x defaults flex displays
	// to "unscaled", which leaves content at 1:1 inside larger windows.
	args = append(args, "--render-fit=letterbox")
	opts := req.Options
	if opts.AlwaysOnTop {
		args = append(args, "--always-on-top")
	}
	if opts.NoAudio {
		args = append(args, "--no-audio")
	}
	if opts.Fullscreen {
		args = append(args, "-f")
	}
	profileSize, profileBitRate, profileFPS := androidQualityArgs(dev, quality)
	// For flex displays the virtual display must be able to match the window
	// in any shape, so --max-size must not cap its dimensions. Bitrate and FPS
	// quality limits still apply.
	if !flex {
		maxSize := opts.MaxSize
		if maxSize <= 0 {
			maxSize = profileSize
		}
		if maxSize > 0 {
			args = append(args, fmt.Sprintf("--max-size=%d", clampInt(maxSize, 256, 7680, 0)))
		}
	}
	br := strings.TrimSpace(opts.BitRate)
	if br == "" {
		br = profileBitRate
	}
	if br != "" && len(br) <= 12 {
		args = append(args, "--video-bit-rate="+br)
	}
	fps := opts.MaxFPS
	if fps <= 0 {
		fps = profileFPS
	}
	if fps > 0 {
		args = append(args, fmt.Sprintf("--max-fps=%d", clampInt(fps, 1, 240, 0)))
	}
	switch req.Kind {
	case model.KindMirror:
		if opts.TurnScreenOff {
			args = append(args, "--turn-screen-off")
		}
		if opts.StayAwake {
			args = append(args, "--stay-awake")
		}
		return args, nil
	case model.KindApp:
		if !dev.Capabilities.MultiWindow {
			return nil, errors.New("multi-window app mode needs Android 10+ virtual display support")
		}
		if !ValidPackage(req.Package) {
			return nil, errors.New("a valid Android package name is required")
		}
		w := clampInt(req.Width, 320, 7680, 1280)
		h := clampInt(req.Height, 320, 7680, 900)
		dpi := clampInt(req.DPI, 72, 640, 160)
		args = append(args, fmt.Sprintf("--new-display=%dx%d/%d", w, h, dpi))
		if flex {
			args = append(args, "--flex-display")
		}
		// Do not add --capture-orientation=@: locking capture to the initial
		// orientation makes portrait apps render sideways.
		args = append(args,
			"--start-app="+req.Package,
			"--keep-active",
			"--no-vd-system-decorations",
		)
		return args, nil
	case model.KindDesktop:
		if !dev.Capabilities.VirtualDisplay {
			return nil, errors.New("virtual displays need Android 10+")
		}
		w := clampInt(req.Width, 320, 7680, 1600)
		h := clampInt(req.Height, 320, 7680, 1000)
		dpi := clampInt(req.DPI, 72, 640, 160)
		args = append(args, fmt.Sprintf("--new-display=%dx%d/%d", w, h, dpi))
		if flex {
			args = append(args, "--flex-display")
		}
		args = append(args, "--keep-active")
		return args, nil
	case model.KindIOSMirror, model.KindAirPlay:
		return nil, fmt.Errorf("session kind %q is not supported on Android", req.Kind)
	default:
		return nil, fmt.Errorf("unsupported session kind %q", req.Kind)
	}
}

func (c *Core) startAndroidSession(ctx context.Context, req model.SessionRequest, dev model.Device) (*model.Session, error) {
	scrcpy := c.android.ScrcpyPath()
	if scrcpy == "" {
		return nil, errors.New("scrcpy is not installed or not on PATH; install scrcpy 5.x")
	}
	launchKey := fmt.Sprintf("android|%s|%s|%s", dev.ID, req.Kind, req.Package)
	if err := c.reserveLaunch(launchKey); err != nil {
		return nil, err
	}
	defer c.releaseLaunch(launchKey)

	currentQuality := c.settings.Get().MirrorQuality
	req.Options.NoAudio = req.Options.NoAudio || !c.features().Audio || !dev.Capabilities.Audio
	// Reuse an already running window instead of spawning duplicates. If the
	// mirror quality changed, restart the active window so scrcpy receives the
	// new --max-size/--video-bit-rate/--max-fps arguments.
	var stale []*sessionEntry
	c.mu.Lock()
	for _, e := range c.sessions {
		if e.session.DeviceID != dev.ID || e.session.Kind != req.Kind {
			continue
		}
		if (e.session.State == model.SessionStarting || e.session.State == model.SessionRunning) &&
			(req.Kind != model.KindApp || e.session.Package == req.Package) {
			if e.session.Quality == currentQuality {
				existing := e.session
				c.mu.Unlock()
				return &existing, nil
			}
			stale = append(stale, e)
		}
	}
	c.mu.Unlock()
	for _, old := range stale {
		id := old.session.ID
		c.mu.Lock()
		cur, ok := c.sessions[id]
		stillActive := ok && (cur.session.State == model.SessionStarting || cur.session.State == model.SessionRunning) && cur.session.Quality != currentQuality
		c.mu.Unlock()
		if stillActive {
			c.stopAndRemoveEntry(old)
		}
	}
	f := c.features()
	if req.Kind == model.KindApp {
		if !ValidPackage(req.Package) {
			return nil, errors.New("a valid Android package name is required")
		}
		if !f.MultiWindow || !f.Apps {
			return nil, errors.New("app windows are disabled in Settings → Features")
		}
	}
	if req.Kind == model.KindDesktop && (!f.MultiWindow || !f.VirtualDisplay) {
		return nil, errors.New("desktop virtual displays are disabled in Settings → Features")
	}
	// Only virtual displays can be flex. A main-display mirror never uses
	// --flex-display, so it must keep --max-size profile/option limits.
	flex := false
	switch req.Kind {
	case model.KindDesktop:
		flex = true
	case model.KindApp:
		// Orientation-locked apps (Suno, etc.) cannot reflow to arbitrary
		// window shapes. Flex-resizing them fights their requested rotation,
		// so open those on a fixed virtual display and letterbox-scale; apps
		// whose launcher activity is rotatable keep the flex display so they
		// fill any window size and shape natively.
		flex = !c.android.AppUsesFixedOrientation(ctx, dev.Serial, req.Package)
	}
	if !f.Control {
		// scrcpy rejects --flex-display together with --no-control.
		flex = false
	}
	args, err := buildAndroidArgsWithFlex(dev, req, currentQuality, flex)
	if err != nil {
		return nil, err
	}
	if !f.Control {
		args = append(args, "--no-control")
	}
	return c.startProcess(dev, req, scrcpy, args, "", 0, false, currentQuality)
}

func (c *Core) stopAndRemoveEntry(e *sessionEntry) {
	if e == nil {
		return
	}
	id := e.session.ID
	_ = c.stopEntry(e, 2*time.Second)
	c.mu.Lock()
	delete(c.sessions, id)
	c.mu.Unlock()
}

// restartAndroidSessionsForQuality restarts active Android scrcpy sessions so
// quality edits (max size, bitrate, FPS) take effect immediately instead of
// only for future windows.
func (c *Core) restartAndroidSessionsForQuality(quality string) {
	f := c.features()
	if !f.Mirror {
		return
	}
	c.mu.Lock()
	var old []*sessionEntry
	for _, e := range c.sessions {
		if e.session.Driver != model.DriverAndroid {
			continue
		}
		if e.session.State != model.SessionStarting && e.session.State != model.SessionRunning {
			continue
		}
		if e.session.Quality == quality {
			continue
		}
		if e.session.Kind == model.KindApp && (!f.MultiWindow || !f.Apps) {
			continue
		}
		if e.session.Kind == model.KindDesktop && (!f.MultiWindow || !f.VirtualDisplay) {
			continue
		}
		old = append(old, e)
	}
	c.mu.Unlock()
	if len(old) == 0 {
		return
	}
	for _, e := range old {
		req := e.req
		dev := e.dev
		c.stopAndRemoveEntry(e)
		// Best-effort: if restarting fails, the updated setting still applies
		// to the next window the user opens.
		_, _ = c.startAndroidSession(context.Background(), req, dev)
	}
}

func (c *Core) activeSessionFor(deviceID, kind string) (model.Session, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.sessions {
		if e.session.DeviceID == deviceID && e.session.Kind == kind && (e.session.State == model.SessionStarting || e.session.State == model.SessionRunning) {
			return e.session, true
		}
	}
	return model.Session{}, false
}

func (c *Core) activeIOSSession(deviceID string) (model.Session, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.sessions {
		kind := e.session.Kind
		if e.session.DeviceID == deviceID && (kind == model.KindIOSMirror || kind == model.KindIOSNative || kind == model.KindAirPlay) &&
			(e.session.State == model.SessionStarting || e.session.State == model.SessionRunning) {
			return e.session, true
		}
	}
	return model.Session{}, false
}

// resolveIOSDecoder returns "native" or "webcodecs".
func (c *Core) resolveIOSDecoder(override string) string {
	choice := strings.ToLower(strings.TrimSpace(override))
	if choice != "native" && choice != "webcodecs" && choice != "auto" {
		choice = c.settings.Get().IOSDecoder
	}
	if choice == "auto" || choice == "" {
		if runtime.GOOS == "darwin" {
			choice = "webcodecs"
		} else {
			choice = "native"
		}
	}
	if choice == "webcodecs" {
		return "webcodecs"
	}
	return "native"
}

func (c *Core) startIOSSession(req model.SessionRequest, dev model.Device) (*model.Session, error) {
	launchKey := "ios|" + dev.ID
	if err := c.reserveLaunch(launchKey); err != nil {
		return nil, err
	}
	defer c.releaseLaunch(launchKey)
	if existing, ok := c.activeIOSSession(dev.ID); ok {
		// iOS allows only one foreground mirror/stream per phone. Return the
		// running session so the UI can reopen it instead of opening another.
		return &existing, nil
	}
	f := c.features()
	switch req.Kind {
	case model.KindIOSNative:
		if !f.IOSCoreDevice {
			return nil, errors.New("iOS CoreDevice mirroring is disabled in Settings → Features")
		}
		if !iosSupportsCoreDevice(dev.OS) {
			return nil, errors.New("iOS CoreDevice mirroring requires iOS 27 or later")
		}
		port, err := freePort()
		if err != nil {
			return nil, errors.New("could not allocate a local viewer port")
		}
		bin, args, err := c.ios.NativeMirrorCommand(dev.Serial, port)
		if err != nil {
			return nil, err
		}
		session, err := c.startProcess(dev, req, bin, args, "", port, true, c.settings.Get().MirrorQuality)
		if err != nil {
			return nil, err
		}
		viewerURL := fmt.Sprintf("/ios-viewer.html?session=%s", session.ID)
		c.updateSession(session.ID, func(s *model.Session) { s.URL = viewerURL })
		if updated, ok := c.GetSession(session.ID); ok {
			return &updated, nil
		}
		session.URL = viewerURL
		return session, nil
	case model.KindIOSMirror:
		if !f.IOSCoreDevice {
			return nil, errors.New("iOS CoreDevice mirroring is disabled in Settings → Features")
		}
		if !iosSupportsCoreDevice(dev.OS) {
			return nil, errors.New("iOS CoreDevice mirroring requires iOS 27 or later")
		}
		port, err := freePort()
		if err != nil {
			return nil, errors.New("could not allocate a local viewer port")
		}
		bin, args, err := c.ios.MirrorCommand(dev.Serial, port, req.Options.NoAudio)
		if err != nil {
			return nil, err
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/", port)
		return c.startProcess(dev, req, bin, args, url, port, true, c.settings.Get().MirrorQuality)
	case model.KindAirPlay:
		if !f.AirPlay {
			return nil, errors.New("AirPlay mirroring is disabled in Settings → Features")
		}
		title := defaultTitle(dev, req)
		bin, args, err := c.ios.AirPlayCommand(title)
		if err != nil {
			return nil, err
		}
		return c.startProcess(dev, req, bin, args, "", 0, false, c.settings.Get().MirrorQuality)
	default:
		return nil, fmt.Errorf("session kind %q is not supported on iOS; use mirror (resolved automatically), ios-mirror, or airplay", req.Kind)
	}
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

func waitPort(ctx context.Context, addr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func (c *Core) startProcess(dev model.Device, req model.SessionRequest, bin string, args []string, url string, port int, waitForViewer bool, quality string) (*model.Session, error) {
	sessionCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(sessionCtx, bin, args...)
	if dev.Driver == model.DriverIOS {
		cmd.Env = ios.PyMobileEnv()
	}
	configureProcessGroup(cmd)
	output := &ringBuffer{}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("could not start %s: %w", bin, err)
	}
	now := time.Now()
	title := defaultTitle(dev, req)
	if req.Kind == model.KindAirPlay {
		title = "PhoneGlide — AirPlay"
	}
	entry := &sessionEntry{
		session: model.Session{
			ID:        newSessionID(),
			DeviceID:  dev.ID,
			Driver:    dev.Driver,
			Kind:      req.Kind,
			Title:     title,
			Package:   req.Package,
			State:     model.SessionStarting,
			PID:       cmd.Process.Pid,
			URL:       url,
			Port:      port,
			Quality:   quality,
			CreatedAt: now,
		},
		req:    req,
		dev:    dev,
		cancel: cancel,
		done:   make(chan struct{}),
		output: output,
		cmd:    cmd,
	}
	if !waitForViewer {
		entry.session.State = model.SessionRunning
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		cancel()
		forceKillCommand(cmd)
		_ = cmd.Wait()
		return nil, errors.New("daemon is shutting down")
	}
	for c.sessions[entry.session.ID] != nil {
		entry.session.ID = newSessionID()
	}
	c.sessions[entry.session.ID] = entry
	c.pruneSessionsLocked()
	c.mu.Unlock()

	id := entry.session.ID
	go func() {
		err := cmd.Wait()
		ended := time.Now()
		c.mu.Lock()
		e, ok := c.sessions[id]
		if ok {
			e.session.EndedAt = &ended
			if sessionCtx.Err() != nil {
				// Keep an explicit startup failure reason instead of
				// overwriting it with a generic "exited" state.
				if !(e.session.State == model.SessionError && e.session.Error != "") {
					e.session.State = model.SessionExited
					e.session.Error = ""
				}
			} else if err != nil {
				e.session.State = model.SessionError
				line := output.LastLine()
				if line == "" {
					line = err.Error()
				}
				e.session.Error = line
			} else {
				e.session.State = model.SessionExited
			}
			// Free per-session process/request data and the output ring buffer;
			// the lightweight ended-session record is enough for the UI.
			e.output = nil
			e.req = model.SessionRequest{}
			e.dev = model.Device{}
		}
		c.pruneSessionsLocked()
		c.mu.Unlock()
		close(entry.done)
	}()

	if waitForViewer {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ready, exited := waitViewerPort(sessionCtx, entry.done, addr, 25*time.Second)
		if ready {
			c.updateSession(id, func(s *model.Session) {
				if s.State == model.SessionStarting {
					s.State = model.SessionRunning
				}
			})
		} else if !exited && sessionCtx.Err() == nil {
			c.updateSession(id, func(s *model.Session) {
				if s.State == model.SessionStarting {
					s.State = model.SessionError
					line := output.LastLine()
					if line == "" {
						line = "viewer did not start listening in time"
					}
					s.Error = line
				}
			})
			cancel()
			return nil, errors.New("viewer did not start listening in time")
		} else if exited {
			line := output.LastLine()
			if current, ok := c.GetSession(id); ok && current.Error != "" {
				line = current.Error
			}
			if line == "" {
				line = "viewer exited before it was ready"
			}
			cancel()
			return nil, errors.New(line)
		}
	}
	c.mu.Lock()
	if current, ok := c.sessions[id]; ok {
		out := current.session
		c.mu.Unlock()
		return &out, nil
	}
	c.mu.Unlock()
	return nil, errors.New("session disappeared during startup")
}

func waitViewerPort(ctx context.Context, done <-chan struct{}, addr string, timeout time.Duration) (ready bool, exited bool) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return false, true
		case <-ctx.Done():
			return false, true
		case <-deadline.C:
			return false, false
		case <-ticker.C:
			conn, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				return true, false
			}
		}
	}
}
