// Command phoneglide is the PhoneGlide daemon and CLI.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	phoneglide "github.com/alikhan37544/phoneglide"
	"github.com/alikhan37544/phoneglide/internal/config"
	"github.com/alikhan37544/phoneglide/internal/core"
	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/server"
	"github.com/alikhan37544/phoneglide/internal/tools"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "version", "--version", "-v":
		fmt.Println("phoneglide", core.Version)
	case "help", "--help", "-h":
		usage()
	case "serve":
		err = cmdServe(args)
	case "devices":
		err = cmdDevices(args)
	case "doctor":
		err = cmdDoctor(args)
	case "mirror":
		err = cmdMirror(args)
	case "app":
		err = cmdApp(args)
	case "desktop":
		err = cmdDesktop(args)
	case "apps":
		err = cmdApps(args)
	case "sessions":
		err = cmdSessions(args)
	case "stop":
		err = cmdStop(args)
	case "connect-wifi":
		err = cmdConnectWiFi(args)
	case "pair-wifi":
		err = cmdPairWiFi(args)
	case "disconnect":
		err = cmdDisconnect(args)
	case "bt":
		err = cmdBT(args)
	case "features":
		err = cmdFeatures(args)
	case "launch":
		err = cmdLaunch(args)
	case "refresh":
		err = cmdRefresh(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`PhoneGlide — One desktop, every phone.

Usage:
  phoneglide serve [--addr 127.0.0.1:17665] [--allow-remote] [--open]
  phoneglide devices [--json]
  phoneglide doctor
  phoneglide mirror <device-id> [options]
  phoneglide app <device-id> <package> [--width 1280 --height 900 --dpi 160]
  phoneglide desktop <device-id> [--width 1600 --height 1000 --dpi 160]
  phoneglide apps <device-id> [--all]
  phoneglide sessions [--json]
  phoneglide stop <session-id>
  phoneglide connect-wifi <address>
  phoneglide pair-wifi <host> <port> <code>
  phoneglide disconnect <device-id>
  phoneglide bt status|scan|pair <mac>|connect <mac> [port]
  phoneglide features [--json]
  phoneglide features set <name>=on|off [...]
  phoneglide launch <device-id> <package>
  phoneglide refresh
  phoneglide version

Device IDs look like android:192.168.1.8:43965 or ios:<udid>.
Start the daemon once with: phoneglide serve --open
`)
}

func cmdServe(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fl.String("addr", "127.0.0.1:17665", "loopback listen address")
	allowRemote := fl.Bool("allow-remote", false, "allow binding to a non-loopback address (exposes the plaintext API on the network)")
	open := fl.Bool("open", false, "open the browser UI")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if err := validateListenAddr(*addr, *allowRemote); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	c := core.New(cfg)
	srv := server.New(c, cfg.Token, loadWebFS())
	srv.SetAllowRemote(*allowRemote)
	if host, _, err := net.SplitHostPort(*addr); err == nil && host != "" {
		srv.SetConfiguredHost(host)
	}
	shutdownCh := make(chan struct{}, 1)
	srv.SetShutdown(func() {
		select {
		case shutdownCh <- struct{}{}:
		default:
		}
	})
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", *addr, err)
	}
	tcpAddr, _ := ln.Addr().(*net.TCPAddr)
	baseURL := "http://" + listenerURLHost(tcpAddr, *addr)
	httpServer := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, ReadTimeout: 30 * time.Minute}
	log.Printf("PhoneGlide %s listening on %s", core.Version, ln.Addr())
	log.Printf("Open the UI: %s", baseURL)
	reconnectCtx, reconnectCancel := context.WithCancel(context.Background())
	defer reconnectCancel()
	go func() {
		run := func() {
			ctx, cancel := context.WithTimeout(reconnectCtx, 8*time.Second)
			defer cancel()
			c.ReconnectSaved(ctx)
		}
		run()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-reconnectCtx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
	if *open {
		bootstrapURL, err := srv.NewBootstrapURL(baseURL)
		if err != nil {
			ln.Close()
			return err
		}
		go func() {
			if err := openBrowser(bootstrapURL); err != nil {
				log.Printf("could not open browser automatically: %v", err)
			}
		}()
	}
	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		log.Printf("shutting down (%s)", sig)
	case <-shutdownCh:
		log.Printf("shutting down (desktop request)")
	case err := <-errCh:
		if err != nil {
			reconnectCancel()
			c.Close()
			return err
		}
	}
	reconnectCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		_ = httpServer.Close()
	}
	c.Close()
	return nil
}

func validateListenAddr(addr string, allowRemote bool) error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return fmt.Errorf("invalid --addr %q: expected host:port", addr)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("invalid --addr port %q", port)
	}
	if allowRemote {
		return nil
	}
	if host == "" {
		return errors.New("refusing to bind all interfaces; use 127.0.0.1 or pass --allow-remote")
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to bind non-loopback address %q; pass --allow-remote to expose the API", host)
	}
	return nil
}

func listenerURLHost(addr *net.TCPAddr, requested string) string {
	if addr != nil {
		ip := addr.IP
		if ip == nil || ip.IsUnspecified() {
			return net.JoinHostPort("127.0.0.1", strconv.Itoa(addr.Port))
		}
		if ip != nil {
			return net.JoinHostPort(ip.String(), strconv.Itoa(addr.Port))
		}
	}
	return requested
}

func loadWebFS() fs.FS {
	if dir := strings.TrimSpace(os.Getenv("PHONEGLIDE_WEB_DIR")); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
			return os.DirFS(dir)
		}
	}
	if sub, err := fs.Sub(phoneglide.WebFS, "web"); err == nil {
		if _, statErr := fs.Stat(sub, "index.html"); statErr == nil {
			return sub
		}
	}
	candidates := []string{"web"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "web"),
			filepath.Join(dir, "..", "share", "phoneglide", "web"),
		)
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
			return os.DirFS(dir)
		}
	}
	return nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// ---- CLI HTTP client ----

func baseURL() string {
	if u := strings.TrimSpace(os.Getenv("PHONEGLIDE_URL")); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "http://127.0.0.1:17665"
}

func apiToken() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	return cfg.Token, nil
}

func apiDo(method, path string, body any, out any) error {
	token, err := apiToken()
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, baseURL()+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-PhoneGlide-Token", token)
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach PhoneGlide daemon at %s (start it with: phoneglide serve --open): %w", baseURL(), err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 400 {
		var apiErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
			return errors.New(apiErr.Error)
		}
		return fmt.Errorf("daemon returned %s", resp.Status)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("invalid daemon response: %w", err)
		}
	}
	return nil
}

func getState(force bool) (model.State, error) {
	var st model.State
	if force {
		return st, apiDo("POST", "/api/refresh", nil, &st)
	}
	return st, apiDo("GET", "/api/state", nil, &st)
}

func cmdDevices(args []string) error {
	fl := flag.NewFlagSet("devices", flag.ContinueOnError)
	asJSON := fl.Bool("json", false, "output JSON")
	if err := fl.Parse(args); err != nil {
		return err
	}
	st, err := getState(false)
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(st.Devices)
	}
	if len(st.Devices) == 0 {
		fmt.Println("No devices connected.")
		fmt.Println("Android: enable USB debugging and plug in, or pair wireless debugging from the UI / pair-wifi.")
		fmt.Println("iOS: connect via USB, trust this computer, and install usbmuxd/libimobiledevice.")
		return nil
	}
	fmt.Printf("%-42s %-8s %-12s %-9s %s\n", "ID", "DRIVER", "TRANSPORT", "STATE", "NAME")
	for _, d := range st.Devices {
		fmt.Printf("%-42s %-8s %-12s %-9s %s\n", d.ID, d.Driver, d.Transport, d.State, fmt.Sprintf("%s (%s, %s)", d.Name, d.Model, d.OS))
	}
	return nil
}

func cmdDoctor(args []string) error {
	t := tools.Status()
	fmt.Println("PhoneGlide doctor")
	fmt.Printf("  platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	check := func(name string, ok bool, hint string) {
		status := "missing"
		if ok {
			status = "ok"
		}
		fmt.Printf("  %-18s %-8s %s\n", name, status, hint)
	}
	check("adb", t.ADB, "required for Android (Android platform-tools)")
	check("scrcpy", t.Scrcpy, "required for Android mirroring/app windows (scrcpy 5.x)")
	if t.ScrcpyVersion != "" {
		fmt.Printf("    %s\n", t.ScrcpyVersion)
	}
	check("usbmuxd stack", t.Usbmuxd, "usbmuxd/libimobiledevice or pymobiledevice3, needed for iOS discovery")
	check("idevice_id", t.DeviceID, "iOS discovery via libimobiledevice")
	check("ideviceinfo", t.DeviceInfo, "iOS device metadata via libimobiledevice")
	check("pymobiledevice3", t.PyMobile, "iOS 27+ CoreDevice mirroring")
	check("uxplay", t.UxPlay, "optional AirPlay fallback for older iPhones")
	check("bluetoothctl", t.BluetoothCtl, "optional Linux Bluetooth bootstrap")
	check("nmcli", t.NMCLI, "optional Linux Bluetooth PAN/hotspot helper")
	check("qrencode", t.QREncode, "optional QR code rendering")
	check("ifuse", t.IFuse, "optional legacy iOS filesystem helper")
	if runtime.GOOS == "linux" {
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			fmt.Println("  display            missing  native mirror windows need a graphical session")
		} else {
			fmt.Println("  display            ok       graphical session detected")
		}
	}
	fmt.Println("\nNext steps:")
	fmt.Println("  1. phoneglide serve --open")
	fmt.Println("  2. Plug in an Android phone with USB debugging enabled, or use Pair wireless in the UI.")
	fmt.Println("  3. For iOS 27+: trust the phone, enable Developer Mode, then run: pymobiledevice3 mounter auto-mount")
	var missing []string
	if !t.ADB {
		missing = append(missing, "adb")
	}
	if !t.Scrcpy {
		missing = append(missing, "scrcpy")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required Android host tools: %s (install them, or override with PHONEGLIDE_ADB / PHONEGLIDE_SCRCPY)", strings.Join(missing, ", "))
	}
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cmdMirror(args []string) error {
	fl := flag.NewFlagSet("mirror", flag.ContinueOnError)
	title := fl.String("title", "", "window title")
	noAudio := fl.Bool("no-audio", false, "disable audio forwarding")
	turnOff := fl.Bool("turn-screen-off", false, "turn phone screen off while mirroring")
	stayAwake := fl.Bool("stay-awake", false, "keep phone awake")
	onTop := fl.Bool("always-on-top", false, "keep window on top")
	fullscreen := fl.Bool("fullscreen", false, "start fullscreen")
	maxSize := fl.Int("max-size", 0, "max video dimension")
	bitrate := fl.String("bitrate", "", "video bitrate (e.g. 8M)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	id := fl.Arg(0)
	if id == "" {
		return errors.New("usage: phoneglide mirror <device-id>")
	}
	var sess model.Session
	err := apiDo("POST", "/api/sessions", model.SessionRequest{
		DeviceID: id, Kind: model.KindMirror, Title: *title, Options: model.SessionOptions{
			NoAudio: *noAudio, TurnScreenOff: *turnOff, StayAwake: *stayAwake, AlwaysOnTop: *onTop, Fullscreen: *fullscreen, MaxSize: *maxSize, BitRate: *bitrate,
		},
	}, &sess)
	if err != nil {
		return err
	}
	fmt.Printf("started %s session %s (%s)\n", sess.Kind, sess.ID, sess.Title)
	if sess.URL != "" {
		fmt.Println("viewer:", sess.URL)
	}
	return nil
}

func cmdApp(args []string) error {
	fl := flag.NewFlagSet("app", flag.ContinueOnError)
	title := fl.String("title", "", "window title")
	width := fl.Int("width", 1280, "virtual display width")
	height := fl.Int("height", 900, "virtual display height")
	dpi := fl.Int("dpi", 160, "virtual display density")
	noAudio := fl.Bool("no-audio", false, "disable audio forwarding")
	onTop := fl.Bool("always-on-top", false, "keep window on top")
	if err := fl.Parse(args); err != nil {
		return err
	}
	id, pkg := fl.Arg(0), fl.Arg(1)
	if id == "" || pkg == "" {
		return errors.New("usage: phoneglide app <device-id> <package>")
	}
	var sess model.Session
	err := apiDo("POST", "/api/sessions", model.SessionRequest{
		DeviceID: id, Kind: model.KindApp, Package: pkg, Title: *title, Width: *width, Height: *height, DPI: *dpi,
		Options: model.SessionOptions{NoAudio: *noAudio, AlwaysOnTop: *onTop},
	}, &sess)
	if err != nil {
		return err
	}
	fmt.Printf("started app window %s for %s\n", sess.ID, pkg)
	return nil
}

func cmdDesktop(args []string) error {
	fl := flag.NewFlagSet("desktop", flag.ContinueOnError)
	width := fl.Int("width", 1600, "virtual display width")
	height := fl.Int("height", 1000, "virtual display height")
	dpi := fl.Int("dpi", 160, "virtual display density")
	title := fl.String("title", "", "window title")
	if err := fl.Parse(args); err != nil {
		return err
	}
	id := fl.Arg(0)
	if id == "" {
		return errors.New("usage: phoneglide desktop <device-id>")
	}
	var sess model.Session
	err := apiDo("POST", "/api/sessions", model.SessionRequest{DeviceID: id, Kind: model.KindDesktop, Title: *title, Width: *width, Height: *height, DPI: *dpi}, &sess)
	if err != nil {
		return err
	}
	fmt.Printf("started desktop window %s\n", sess.ID)
	return nil
}

func cmdApps(args []string) error {
	fl := flag.NewFlagSet("apps", flag.ContinueOnError)
	all := fl.Bool("all", false, "include system apps")
	if err := fl.Parse(args); err != nil {
		return err
	}
	id := fl.Arg(0)
	if id == "" {
		return errors.New("usage: phoneglide apps <device-id>")
	}
	var resp struct {
		Apps []model.App `json:"apps"`
	}
	if err := apiDo("GET", "/api/devices/"+id+"/apps?all="+boolDigit(*all), nil, &resp); err != nil {
		return err
	}
	for _, app := range resp.Apps {
		fmt.Println(app.Package)
	}
	return nil
}

func boolDigit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func cmdSessions(args []string) error {
	fl := flag.NewFlagSet("sessions", flag.ContinueOnError)
	asJSON := fl.Bool("json", false, "output JSON")
	if err := fl.Parse(args); err != nil {
		return err
	}
	var resp struct {
		Sessions []model.Session `json:"sessions"`
	}
	if err := apiDo("GET", "/api/sessions", nil, &resp); err != nil {
		return err
	}
	if *asJSON {
		return printJSON(resp.Sessions)
	}
	if len(resp.Sessions) == 0 {
		fmt.Println("No sessions.")
		return nil
	}
	for _, s := range resp.Sessions {
		extra := ""
		if s.URL != "" {
			extra = " " + s.URL
		}
		if s.Error != "" {
			extra += " error=" + s.Error
		}
		fmt.Printf("%-10s %-10s %-9s %-8s %s %s%s\n", s.ID, s.Kind, s.State, s.Driver, s.Title, s.DeviceID, extra)
	}
	return nil
}

func cmdStop(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: phoneglide stop <session-id>")
	}
	if err := apiDo("DELETE", "/api/sessions/"+args[0], nil, nil); err != nil {
		return err
	}
	fmt.Println("stopped", args[0])
	return nil
}

func cmdConnectWiFi(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: phoneglide connect-wifi <address>")
	}
	var resp map[string]any
	if err := apiDo("POST", "/api/connect", map[string]string{"driver": "android", "address": args[0]}, &resp); err != nil {
		return err
	}
	fmt.Println(resp["message"])
	return nil
}

func cmdPairWiFi(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: phoneglide pair-wifi <host> <port> <code>")
	}
	var resp map[string]any
	if err := apiDo("POST", "/api/pair/wireless", map[string]string{"host": args[0], "port": args[1], "code": args[2]}, &resp); err != nil {
		return err
	}
	fmt.Println("paired:", resp["paired"])
	if c, ok := resp["connected"].(string); ok && c != "" {
		fmt.Println("connected:", c)
	}
	return nil
}

func cmdDisconnect(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: phoneglide disconnect <device-id>")
	}
	return apiDo("POST", "/api/disconnect", map[string]string{"device_id": args[0]}, nil)
}

func cmdFeatures(args []string) error {
	if len(args) > 0 && args[0] == "set" {
		updates := map[string]bool{}
		for _, arg := range args[1:] {
			key, value, ok := strings.Cut(arg, "=")
			if !ok {
				return fmt.Errorf("expected name=on|off, got %q", arg)
			}
			switch strings.ToLower(value) {
			case "on", "true", "1", "yes", "enable", "enabled":
				updates[key] = true
			case "off", "false", "0", "no", "disable", "disabled":
				updates[key] = false
			default:
				return fmt.Errorf("expected on/off for %s", key)
			}
		}
		if len(updates) == 0 {
			return errors.New("usage: phoneglide features set <name>=on|off [...]")
		}
		var out any
		if err := apiDo("PATCH", "/api/settings", map[string]any{"features": updates}, &out); err != nil {
			return err
		}
		return printJSON(out)
	}
	var out any
	if err := apiDo("GET", "/api/settings", nil, &out); err != nil {
		return err
	}
	return printJSON(out)
}

func cmdLaunch(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: phoneglide launch <device-id> <package>")
	}
	var resp map[string]any
	if err := apiDo("POST", "/api/devices/"+args[0]+"/apps/launch", map[string]string{"package": args[1]}, &resp); err != nil {
		return err
	}
	fmt.Println(resp["message"])
	return nil
}

func cmdRefresh(args []string) error {
	st, err := getState(true)
	if err != nil {
		return err
	}
	fmt.Printf("%d device(s), %d session(s)\n", len(st.Devices), len(st.Sessions))
	return nil
}

func cmdBT(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: phoneglide bt status|scan|pair <mac>|connect <mac> [port]")
	}
	switch args[0] {
	case "status":
		var st any
		if err := apiDo("GET", "/api/bt/status", nil, &st); err != nil {
			return err
		}
		return printJSON(st)
	case "scan":
		var st any
		if err := apiDo("POST", "/api/bt/scan", map[string]int{"seconds": 8}, &st); err != nil {
			return err
		}
		return printJSON(st)
	case "pair":
		if len(args) < 2 {
			return errors.New("usage: phoneglide bt pair <mac>")
		}
		if err := apiDo("POST", "/api/bt/pair", map[string]string{"address": args[1]}, nil); err != nil {
			return err
		}
		fmt.Println("paired", args[1])
		return nil
	case "connect":
		if len(args) < 2 {
			return errors.New("usage: phoneglide bt connect <mac> [port]")
		}
		port := 5555
		if len(args) >= 3 {
			fmt.Sscanf(args[2], "%d", &port)
		}
		var resp map[string]any
		if err := apiDo("POST", "/api/bt/connect", map[string]any{"address": args[1], "port": port}, &resp); err != nil {
			return err
		}
		return printJSON(resp)
	default:
		return fmt.Errorf("unknown bt command %q", args[0])
	}
}
