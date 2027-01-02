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
	"image/png"
	"io/fs"
	"math"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/alikhan37544/phoneglide/internal/core"
	"github.com/alikhan37544/phoneglide/internal/model"
)

type Server struct {
	core    *core.Core
	token   string
	web     fs.FS
	mux     *http.ServeMux
	handler http.Handler

	shutdown func()

	instanceID string

	tickets          *ticketStore
	bootstrapLimiter *attemptLimiter

	hostMu       sync.RWMutex
	allowRemote  bool
	allowedHosts map[string]struct{}

	viewerSlots chan struct{}
}

func New(c *core.Core, token string, webFS fs.FS) *Server {
	instanceID, err := randomHex(16)
	if err != nil {
		instanceID = fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	s := &Server{
		core:             c,
		token:            token,
		web:              webFS,
		mux:              http.NewServeMux(),
		instanceID:       instanceID,
		tickets:          newTicketStore(),
		bootstrapLimiter: newAttemptLimiter(),
		allowedHosts:     map[string]struct{}{},
		viewerSlots:      make(chan struct{}, maxConcurrentViewerStreams),
	}
	s.loadHostPolicyFromEnv()
	s.routes()
	s.handler = s.securityHeaders(s.guard(s.mux))
	return s
}

// Handler returns the fully wrapped HTTP handler (security headers + auth).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// SetShutdown registers a callback used by POST /api/shutdown so the native
// desktop shell can stop the daemon gracefully.
func (s *Server) SetShutdown(fn func()) {
	s.shutdown = fn
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /api/bootstrap", s.handleBootstrap)
	s.mux.HandleFunc("POST /api/tickets", s.handleIssueTicket)
	s.mux.HandleFunc("POST /api/shutdown", s.handleShutdown)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/refresh", s.handleRefresh)
	s.mux.HandleFunc("DELETE /api/remembered", s.handleForgetRemembered)
	s.mux.HandleFunc("POST /api/remembered/forget", s.handleForgetRemembered)
	s.mux.HandleFunc("GET /api/settings", s.handleSettings)
	s.mux.HandleFunc("PATCH /api/settings", s.handleUpdateSettings)
	s.mux.HandleFunc("GET /api/dependencies", s.handleDependencies)
	s.mux.HandleFunc("POST /api/dependencies/install", s.handleInstallDependencies)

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
	s.mux.HandleFunc("GET /api/network", s.handleNetwork)
	s.mux.HandleFunc("POST /api/ios/wireless", s.handleIOSWireless)
	s.mux.HandleFunc("POST /api/android/wireless", s.handleAndroidWireless)

	s.mux.HandleFunc("GET /api/ios-viewer/{id}/ws", s.handleIOSViewerWS)

	s.mux.HandleFunc("GET /api/sessions", s.handleSessions)
	s.mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	s.mux.HandleFunc("DELETE /api/sessions/ended", s.handleDismissEndedSessions)
	s.mux.HandleFunc("GET /api/sessions/{id}", s.handleSession)
	s.mux.HandleFunc("DELETE /api/sessions/{id}", s.handleStopSession)

	s.mux.HandleFunc("GET /api/bt/status", s.handleBTStatus)
	s.mux.HandleFunc("POST /api/bt/scan", s.handleBTScan)
	s.mux.HandleFunc("POST /api/bt/pair", s.handleBTPair)
	s.mux.HandleFunc("POST /api/bt/connect", s.handleBTConnect)

	// Unknown API paths must return JSON 404, never the SPA fallback.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, errors.New("not found"))
	})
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
	var explicit *httpError
	if errors.As(err, &explicit) {
		return explicit.status
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return http.StatusRequestEntityTooLarge
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "disabled"):
		return http.StatusForbidden
	case strings.Contains(msg, "not found"):
		return http.StatusNotFound
	case strings.Contains(msg, "too large") || strings.Contains(msg, "exceeds"):
		return http.StatusRequestEntityTooLarge
	case strings.Contains(msg, "not installed") || strings.Contains(msg, "not available") || strings.Contains(msg, "not supported"):
		return http.StatusNotImplemented
	default:
		return http.StatusBadRequest
	}
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; font-src 'self'; connect-src 'self' ws: wss: http://127.0.0.1:* http://localhost:*; "+
				"frame-src 'self' http://127.0.0.1:* http://localhost:*; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'")
		next.ServeHTTP(w, r)
	})
}

// guard enforces the host allowlist and Origin/Host consistency on every
// request, then authenticates API calls. Long-lived tokens are accepted only in
// the X-PhoneGlide-Token header. Short-lived single-use ?ticket= values are
// accepted only on GET file downloads and the iOS viewer WebSocket upgrade.
// GET /api/health and POST /api/bootstrap are unauthenticated but still pass
// the same Host/Origin checks; bootstrap additionally requires Origin and
// application/json.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hostAllowed(r.Host) {
			writeError(w, http.StatusForbidden, errors.New("host not allowed"))
			return
		}
		if err := s.validateOrigin(r, r.URL.Path == "/api/bootstrap" && r.Method == http.MethodPost); err != nil {
			writeError(w, http.StatusForbidden, err)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/bootstrap" {
			next.ServeHTTP(w, r)
			return
		}
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		provided := r.Header.Get("X-PhoneGlide-Token")
		if provided != "" {
			if !s.validToken(provided) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: missing or invalid PhoneGlide token"})
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet {
			if ticketValue := r.URL.Query().Get("ticket"); ticketValue != "" {
				if routePurpose, routeID, ok := ticketRoutePurpose(r); ok {
					tk, valid := s.tickets.consume(ticketValue)
					if !valid {
						writeError(w, http.StatusUnauthorized, errors.New("invalid or expired ticket"))
						return
					}
					if !ticketPurposeAllows(tk.purpose, routePurpose) {
						writeError(w, http.StatusForbidden, errors.New("ticket is not valid for this endpoint"))
						return
					}
					if !ticketScopeMatches(tk, routePurpose, routeID, r) {
						writeError(w, http.StatusForbidden, errors.New("ticket is not valid for this resource"))
						return
					}
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized: missing or invalid PhoneGlide token"})
	})
}

func (s *Server) validToken(provided string) bool {
	got := sha256.Sum256([]byte(provided))
	want := sha256.Sum256([]byte(s.token))
	return s.token != "" && subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

// ServeHTTP applies token authentication to the API and serves the UI.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, errors.New("not found"))
}

// NewBootstrapURL creates a short-lived single-use URL that exchanges a
// nonce for the API token, avoiding the long-lived token in browser argv,
// logs, history, or referrers.
func (s *Server) NewBootstrapURL(base string) (string, error) {
	ticketValue, err := s.tickets.issue(ticket{purpose: ticketPurposeBootstrap}, bootstrapTicketTTL)
	if err != nil {
		return "", errors.New("cannot create bootstrap ticket")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u.Fragment = "bootstrap=" + url.QueryEscape(ticketValue)
	return u.String(), nil
}

// handleBootstrap exchanges a single-use bootstrap ticket for the API token.
// The endpoint is unauthenticated, so it requires a same-origin Origin header,
// Content-Type: application/json, a body capped at 16 KiB, and enforces a
// per-server failed-attempt rate limit with exponential backoff.
func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if s.bootstrapBlocked(w) {
		return
	}
	if err := s.validateOrigin(r, true); err != nil {
		writeError(w, http.StatusForbidden, err)
		return
	}
	var body struct {
		Ticket string `json:"ticket"`
	}
	if err := decodeJSONLimit(w, r, &body, bootstrapMaxJSONBody); err != nil {
		s.bootstrapLimiter.fail()
		writeError(w, errorStatus(err), err)
		return
	}
	tk, ok := s.tickets.consume(strings.TrimSpace(body.Ticket))
	if !ok || tk.purpose != ticketPurposeBootstrap {
		s.bootstrapLimiter.fail()
		writeError(w, http.StatusUnauthorized, errors.New("invalid or expired bootstrap ticket"))
		return
	}
	s.bootstrapLimiter.succeed()
	writeJSON(w, http.StatusOK, map[string]string{"token": s.token})
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if s.shutdown != nil {
		go s.shutdown()
	}
}

// handleHealth is intentionally unauthenticated so the desktop shell can
// discover the daemon and verify its app/version/instance before obtaining a
// token. It still passes the host allowlist and Origin/Host validation in guard.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"app":         "phoneglide",
		"version":     core.Version,
		"instance_id": s.instanceID,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.State(r.Context(), false))
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	// Reconnect saved devices, but never let an unreachable remembered
	// endpoint make the Refresh button hang or time out.
	rctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		s.core.ReconnectSaved(rctx)
		close(done)
	}()
	select {
	case <-done:
	case <-rctx.Done():
		cancel()
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
		}
	}
	writeJSON(w, http.StatusOK, s.core.State(r.Context(), true))
}

func (s *Server) handleForgetRemembered(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string `json:"id"`
		Address string `json:"address"`
	}
	if _, err := decodeOptionalJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	if body.ID == "" {
		body.ID = r.URL.Query().Get("id")
	}
	if body.Address == "" {
		body.Address = r.URL.Query().Get("address")
	}
	if body.ID == "" && body.Address == "" {
		writeError(w, http.StatusBadRequest, errors.New("id or address is required"))
		return
	}
	if err := s.core.ForgetRemembered(r.Context(), body.ID, body.Address); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.Settings())
}

func (s *Server) handleDependencies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.DependenciesStatus())
}

func (s *Server) handleInstallDependencies(w http.ResponseWriter, r *http.Request) {
	started := s.core.StartDependencyInstall()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"started":      started,
		"dependencies": s.core.DependenciesStatus(),
	})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Features      map[string]*bool `json:"features"`
		IOSDecoder    *string          `json:"ios_decoder"`
		MirrorQuality *string          `json:"mirror_quality"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	if len(body.Features) == 0 && body.IOSDecoder == nil && body.MirrorQuality == nil {
		writeError(w, http.StatusBadRequest, errors.New("features, ios_decoder, or mirror_quality is required"))
		return
	}
	updates := make(map[string]bool, len(body.Features))
	for key, value := range body.Features {
		if value == nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("feature %q must be true or false", key))
			return
		}
		updates[key] = *value
	}
	updated, err := s.core.UpdateSettingsAll(updates, body.IOSDecoder, body.MirrorQuality)
	if err != nil {
		writeError(w, statusForSettingsError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func statusForSettingsError(err error) int {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unknown feature") || strings.Contains(msg, "invalid ios_decoder") || strings.Contains(msg, "invalid mirror_quality") {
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
	apps, pending, err := s.core.Apps(r.Context(), r.PathValue("id"), all)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps, "pending": pending})
}

func (s *Server) handleLaunchApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Package string `json:"package"`
		Bundle  string `json:"bundle"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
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
		writeError(w, errorStatus(err), err)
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
	if r.ContentLength > maxUpload {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("upload exceeds the 2 GiB limit"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	remote, bytesWritten, err := s.core.PushFile(r.Context(), r.PathValue("id"), dir, name, r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, errors.New("upload exceeds the 2 GiB limit"))
			return
		}
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": remote, "bytes": bytesWritten})
}

// deferredResponseWriter commits response headers on the first Write so
// validation or early driver failures can still return a JSON error.
type deferredResponseWriter struct {
	w           http.ResponseWriter
	headers     http.Header
	started     bool
	writeHeader bool
}

func (d *deferredResponseWriter) Header() http.Header { return d.headers }

func (d *deferredResponseWriter) WriteHeader(status int) {
	if d.started {
		return
	}
	d.started = true
	d.writeHeader = true
	for k, vals := range d.headers {
		d.w.Header()[k] = vals
	}
	d.w.WriteHeader(status)
}

func (d *deferredResponseWriter) Write(p []byte) (int, error) {
	if !d.started {
		d.WriteHeader(http.StatusOK)
	}
	return d.w.Write(p)
}

func (d *deferredResponseWriter) commit() {
	if !d.started {
		d.WriteHeader(http.StatusOK)
	}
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
	headers := http.Header{}
	headers.Set("Content-Type", "application/octet-stream")
	headers.Set("Cache-Control", "no-store")
	if disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name}); disposition != "" {
		headers.Set("Content-Disposition", disposition)
	}
	dw := &deferredResponseWriter{w: w, headers: headers}
	if err := s.core.PullFile(r.Context(), r.PathValue("id"), remote, dw); err != nil {
		if !dw.started {
			writeError(w, errorStatus(err), err)
			return
		}
		// Headers are already committed; abort so clients see a truncated
		// transfer instead of a false empty success.
		panic(http.ErrAbortHandler)
	}
	dw.commit()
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
	pngBytes, err := s.core.Screenshot(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	if len(pngBytes) < 8 || !bytes.Equal(pngBytes[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		writeError(w, http.StatusBadGateway, errors.New("device returned an invalid screenshot"))
		return
	}
	if _, err := png.DecodeConfig(bytes.NewReader(pngBytes)); err != nil {
		writeError(w, http.StatusBadGateway, errors.New("device returned a corrupt screenshot"))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngBytes)
}

func (s *Server) handleCreateSessionForDevice(w http.ResponseWriter, r *http.Request) {
	var req model.SessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	req.DeviceID = r.PathValue("id")
	s.createSession(w, r, req)
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req model.SessionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	s.createSession(w, r, req)
}

// Session startup error contract: validation, unsupported-kind, and
// feature-disabled failures are returned as a nil session plus an error from
// StartSession and mapped through errorStatus (for example 403 when a feature
// is disabled). A session returned in the error state means startup failed
// after a session record was created (for example the viewer process exited or
// did not start listening); those return 502 Bad Gateway with the captured
// startup message. Success returns the created session with 201.
func (s *Server) createSession(w http.ResponseWriter, r *http.Request, req model.SessionRequest) {
	sess, err := s.core.StartSession(r.Context(), req)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	if sess.State == model.SessionError {
		msg := sess.Error
		if msg == "" {
			msg = "session failed to start"
		}
		writeError(w, http.StatusBadGateway, errors.New(msg))
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

// handleIOSViewerWS bridges a browser canvas viewer to the loopback
// pymobiledevice3 serve-vnc RFB server for an ios-native session.
func (s *Server) handleIOSViewerWS(w http.ResponseWriter, r *http.Request) {
	s.serveIOSViewer(w, r)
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

func (s *Server) handleDismissEndedSessions(w http.ResponseWriter, r *http.Request) {
	removed := s.core.DismissEndedSessions()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "dismissed": removed})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Driver  string `json:"driver"`
		Address string `json:"address"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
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
		writeError(w, errorStatus(err), err)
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
		writeError(w, errorStatus(err), err)
		return
	}
	paired, connected, err := s.core.PairWireless(r.Context(), body.Host, body.Port, body.Code)
	if err != nil {
		writeJSON(w, errorStatus(err), map[string]any{"error": err.Error(), "paired": paired, "connected": connected})
		return
	}
	message := paired
	if message == "" {
		message = connected
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paired": paired, "connected": connected, "message": message})
}

func (s *Server) handleNetwork(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.NetworkInfo(r.Context()))
}

func (s *Server) handleIOSWireless(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	res, err := s.core.EnableIOSWireless(r.Context(), body.DeviceID)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAndroidWireless(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	res, err := s.core.EnableAndroidWireless(r.Context(), body.DeviceID)
	if err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBTStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.core.BluetoothStatus(r.Context()))
}

func (s *Server) handleBTScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Seconds int `json:"seconds"`
	}
	if _, err := decodeOptionalJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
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
		writeError(w, errorStatus(err), err)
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
		writeError(w, errorStatus(err), err)
		return
	}
	addr, msg, err := s.core.BluetoothConnect(r.Context(), body.Address, body.Port)
	if err != nil {
		writeJSON(w, errorStatus(err), map[string]any{"error": err.Error(), "address": addr})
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

// URLWithToken appends a token in the URL fragment so it is available to the
// UI bootstrap script without being sent to the server, referrers, or logs.
func URLWithToken(base, token string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	u.Fragment = "token=" + url.QueryEscape(token)
	return u.String()
}
