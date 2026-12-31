// Package server exposes PhoneGlide's local HTTP API and browser UI.
package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/alikhan37544/phoneglide/internal/core"
	"github.com/alikhan37544/phoneglide/internal/model"
	"github.com/alikhan37544/phoneglide/internal/vnc"
	"github.com/coder/websocket"
)

type Server struct {
	core  *core.Core
	token string
	web   fs.FS
	mux   *http.ServeMux
}

func New(c *core.Core, token string, webFS fs.FS) *Server {
	s := &Server{core: c, token: token, web: webFS, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/refresh", s.handleRefresh)
	s.mux.HandleFunc("GET /api/settings", s.handleSettings)
	s.mux.HandleFunc("PATCH /api/settings", s.handleUpdateSettings)

	s.mux.HandleFunc("GET /api/devices/{id}", s.handleDevice)
	s.mux.HandleFunc("GET /api/devices/{id}/apps", s.handleApps)
	s.mux.HandleFunc("POST /api/devices/{id}/apps/launch", s.handleLaunchApp)
	s.mux.HandleFunc("GET /api/devices/{id}/clipboard", s.handleClipboardGet)
	s.mux.HandleFunc("POST /api/devices/{id}/clipboard", s.handleClipboardSet)
	s.mux.HandleFunc("GET /api/devices/{id}/files", s.handleListFiles)
	s.mux.HandleFunc("PUT /api/devices/{id}/files", s.handleUpload)
	s.mux.HandleFunc("GET /api/devices/{id}/files/download", s.handleDownload)
	s.mux.HandleFunc("DELETE /api/devices/{id}/files", s.handleDelete)
	s.mux.HandleFunc("GET /api/devices/{id}/screenshot", s.handleScreenshot)
	s.mux.HandleFunc("GET /api/devices/{id}/orientation", s.handleOrientation)
	s.mux.HandleFunc("POST /api/devices/{id}/sessions", s.handleCreateSessionForDevice)

	s.mux.HandleFunc("POST /api/connect", s.handleConnect)
	s.mux.HandleFunc("POST /api/disconnect", s.handleDisconnect)
	s.mux.HandleFunc("POST /api/pair/wireless", s.handlePairWireless)

	s.mux.HandleFunc("GET /api/ios-viewer/{id}/ws", s.handleIOSViewerWS)

	s.mux.HandleFunc("GET /api/sessions", s.handleSessions)
	s.mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	s.mux.HandleFunc("GET /api/sessions/{id}", s.handleSession)
	s.mux.HandleFunc("DELETE /api/sessions/{id}", s.handleStopSession)

	s.mux.HandleFunc("GET /api/bt/status", s.handleBTStatus)
	s.mux.HandleFunc("POST /api/bt/scan", s.handleBTScan)
	s.mux.HandleFunc("POST /api/bt/pair", s.handleBTPair)
	s.mux.HandleFunc("POST /api/bt/connect", s.handleBTConnect)

	s.mux.HandleFunc("/", s.handleStatic)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func errorStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "not found") {
		return http.StatusNotFound
	}
	if strings.Contains(msg, "not installed") || strings.Contains(msg, "not available") || strings.Contains(msg, "not supported") {
		return http.StatusNotImplemented
	}
	return http.StatusBadRequest
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON body")
	}
	return nil
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		provided := r.Header.Get("X-PhoneGlide-Token")
		if provided == "" {
			provided = r.URL.Query().Get("token")
		}
		got := sha256.Sum256([]byte(provided))
		want := sha256.Sum256([]byte(s.token))
		if s.token == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: missing or invalid PhoneGlide token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ServeHTTP applies token authentication to the API and serves the UI.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.auth(s.mux).ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": core.Version})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.State(r.Context(), false))
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	s.core.ReconnectSaved(r.Context())
	writeJSON(w, http.StatusOK, s.core.State(r.Context(), true))
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.Settings())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Features   map[string]bool `json:"features"`
		IOSDecoder *string         `json:"ios_decoder"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Features) == 0 && body.IOSDecoder == nil {
		writeError(w, http.StatusBadRequest, errors.New("features object or ios_decoder is required"))
		return
	}
	updated, err := s.core.UpdateSettingsOptions(body.Features, body.IOSDecoder)
	if err != nil {
		writeError(w, statusForSettingsError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func statusForSettingsError(err error) int {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unknown feature") || strings.Contains(msg, "invalid ios_decoder") {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	detail, err := s.core.Detail(r.Context(), id)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true"
	apps, err := s.core.Apps(r.Context(), r.PathValue("id"), all)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (s *Server) handleLaunchApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Package string `json:"package"`
		Bundle  string `json:"bundle"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	pkg := body.Package
	if pkg == "" {
		pkg = body.Bundle
	}
	if pkg == "" {
		writeError(w, http.StatusBadRequest, errors.New("package is required"))
		return
	}
	msg, err := s.core.LaunchApp(r.Context(), r.PathValue("id"), pkg)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleClipboardGet(w http.ResponseWriter, r *http.Request) {
	text, err := s.core.ClipboardGet(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

func (s *Server) handleClipboardSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.core.ClipboardSet(r.Context(), r.PathValue("id"), body.Text); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		p = "/sdcard"
	}
	cleaned, entries, err := s.core.ListFiles(r.Context(), r.PathValue("id"), p)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": cleaned, "entries": entries})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		dir = "/sdcard/Download"
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name query parameter is required"))
		return
	}
	const maxUpload = int64(2) << 30
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	remote, bytesWritten, err := s.core.PushFile(r.Context(), r.PathValue("id"), dir, name, r.Body)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": remote, "bytes": bytesWritten})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	remote := r.URL.Query().Get("path")
	if remote == "" {
		writeError(w, http.StatusBadRequest, errors.New("path query parameter is required"))
		return
	}
	// Validate before sending headers so errors stay JSON.
	if strings.ContainsAny(remote, "\x00\r\n") {
		writeError(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	name := path.Base(remote)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	if err := s.core.PullFile(r.Context(), r.PathValue("id"), remote, w); err != nil {
		// Headers may already be committed; log is not possible here, so the
		// truncated response is the signal.
		return
	}
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	remote := r.URL.Query().Get("path")
	if remote == "" {
		writeError(w, http.StatusBadRequest, errors.New("path query parameter is required"))
		return
	}
	if err := s.core.DeletePath(r.Context(), r.PathValue("id"), remote); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOrientation(w http.ResponseWriter, r *http.Request) {
	orientation, err := s.core.Orientation(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	rotation := 0
	switch orientation {
	case "rot90":
		rotation = 90
	case "rot180":
		rotation = 180
	case "rot270":
		rotation = 270
	}
	writeJSON(w, http.StatusOK, map[string]any{"orientation": orientation, "rotation": rotation})
}

func (s *Server) handleScreenshot(w http.ResponseWriter, r *http.Request) {
	png, err := s.core.Screenshot(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (s *Server) handleCreateSessionForDevice(w http.ResponseWriter, r *http.Request) {
	var req model.SessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	req.DeviceID = r.PathValue("id")
	s.createSession(w, r, req)
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req model.SessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.createSession(w, r, req)
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request, req model.SessionRequest) {
	sess, err := s.core.StartSession(r.Context(), req)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

// handleIOSViewerWS bridges a browser canvas viewer to the loopback
// pymobiledevice3 serve-vnc RFB server for an ios-native session. Video frames
// are JPEG-encoded from the server-side decoder (no HEVC needed in the browser);
// pointer/key messages are translated back into RFB input events.
func (s *Server) handleIOSViewerWS(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := s.core.GetSession(id)
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("session not found"))
		return
	}
	if sess.Kind != model.KindIOSNative || sess.Port <= 0 || (sess.State != model.SessionStarting && sess.State != model.SessionRunning) {
		writeError(w, http.StatusBadRequest, errors.New("session is not a running native iOS viewer"))
		return
	}
	client, err := vnc.Dial(r.Context(), net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", sess.Port)))
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	defer client.Close()

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		defer cancel()
		defer client.Close()
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ != websocket.MessageText {
				continue
			}
			var msg struct {
				Type    string  `json:"type"`
				X       float64 `json:"x"`
				Y       float64 `json:"y"`
				Buttons int     `json:"buttons"`
				KeySym  uint32  `json:"keysym"`
				Down    bool    `json:"down"`
			}
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			switch msg.Type {
			case "pointer":
				width, height := client.Size()
				x := int(math.Round(clamp01(msg.X) * float64(maxInt(width-1, 0))))
				y := int(math.Round(clamp01(msg.Y) * float64(maxInt(height-1, 0))))
				_ = client.Pointer(x, y, msg.Buttons)
			case "key":
				if msg.KeySym != 0 {
					_ = client.Key(msg.KeySym, msg.Down)
				}
			case "home":
				width, height := client.Size()
				_ = client.Pointer(width/2, height/2, 4)
				_ = client.Pointer(width/2, height/2, 0)
			}
		}
	}()

	for {
		width, height, rgba, err := client.ReadFrame()
		if err != nil {
			return
		}
		img := &image.RGBA{Pix: rgba, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 72}); err != nil {
			continue
		}
		writeCtx, writeCancel := context.WithTimeout(ctx, 5*time.Second)
		err = conn.Write(writeCtx, websocket.MessageBinary, buf.Bytes())
		writeCancel()
		if err != nil {
			return
		}
	}
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sessions": s.core.ListSessions()})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.core.GetSession(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("session not found"))
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleStopSession(w http.ResponseWriter, r *http.Request) {
	if err := s.core.StopSession(r.PathValue("id")); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Driver  string `json:"driver"`
		Address string `json:"address"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	msg, err := s.core.Connect(r.Context(), body.Driver, body.Address)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.core.Disconnect(r.Context(), body.DeviceID); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePairWireless(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host string `json:"host"`
		Port string `json:"port"`
		Code string `json:"code"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	paired, connected, err := s.core.PairWireless(r.Context(), body.Host, body.Port, body.Code)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "paired": paired, "connected": connected})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paired": paired, "connected": connected, "message": connected})
}

func (s *Server) handleBTStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.BluetoothStatus(r.Context()))
}

func (s *Server) handleBTScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Seconds int `json:"seconds"`
	}
	_ = decodeJSON(w, r, &body)
	status, err := s.core.BluetoothScan(r.Context(), body.Seconds)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleBTPair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.core.BluetoothPair(r.Context(), body.Address); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBTConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
		Port    int    `json:"port"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	addr, msg, err := s.core.BluetoothConnect(r.Context(), body.Address, body.Port)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "address": addr})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "address": addr, "message": msg})
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.web == nil {
		http.Error(w, "PhoneGlide UI not bundled; run from the repository root or build with make build", http.StatusServiceUnavailable)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	if clean == "/" {
		clean = "/index.html"
	}
	name := strings.TrimPrefix(clean, "/")
	data, err := fs.ReadFile(s.web, name)
	if err != nil {
		// Unknown extension-less paths fall back to the app shell.
		if path.Ext(name) == "" {
			data, err = fs.ReadFile(s.web, "index.html")
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	switch path.Ext(name) {
	case ".js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml")
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case ".woff2":
		w.Header().Set("Content-Type", "font/woff2")
	case ".woff":
		w.Header().Set("Content-Type", "font/woff")
	case ".ttf":
		w.Header().Set("Content-Type", "font/ttf")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".ico":
		w.Header().Set("Content-Type", "image/x-icon")
	case ".json":
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// URLWithToken is used by the CLI to open the UI.
func URLWithToken(base, token string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String()
}
