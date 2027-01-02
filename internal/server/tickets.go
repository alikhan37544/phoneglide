package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// TicketPurposeDownload authorizes a single GET file download.
	TicketPurposeDownload = "download"
	// TicketPurposeWS authorizes a single WebSocket upgrade (for example the
	// native iOS viewer bridge).
	TicketPurposeWS = "ws"
	// TicketPurposeViewer authorizes the native iOS viewer WebSocket. It is an
	// alias purpose for ws so callers can be explicit about viewer streams.
	TicketPurposeViewer = "viewer"

	ticketPurposeBootstrap = "bootstrap"

	shortLivedTicketTTL = 60 * time.Second
	bootstrapTicketTTL  = 2 * time.Minute
)

type ticketScope struct {
	DeviceID  string
	Path      string
	SessionID string
}

type ticket struct {
	purpose string
	expires time.Time
	scope   ticketScope
}

type ticketStore struct {
	mu    sync.Mutex
	items map[string]ticket
}

func newTicketStore() *ticketStore {
	return &ticketStore{items: make(map[string]ticket)}
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (st *ticketStore) issue(tk ticket, ttl time.Duration) (string, error) {
	token, err := randomHex(24)
	if err != nil {
		return "", errors.New("cannot create ticket")
	}
	now := time.Now()
	tk.expires = now.Add(ttl)
	st.mu.Lock()
	defer st.mu.Unlock()
	for key, item := range st.items {
		if !now.Before(item.expires) {
			delete(st.items, key)
		}
	}
	st.items[token] = tk
	return token, nil
}

// consume atomically removes a ticket so it can only be used once, including
// when it is expired or presented to the wrong endpoint.
func (st *ticketStore) consume(token string) (ticket, bool) {
	now := time.Now()
	st.mu.Lock()
	defer st.mu.Unlock()
	tk, ok := st.items[token]
	if ok {
		delete(st.items, token)
	}
	if !ok || !now.Before(tk.expires) {
		return ticket{}, false
	}
	return tk, true
}

// attemptLimiter implements a per-server failed-attempt window with
// exponential backoff. Only the unauthenticated bootstrap endpoint uses it.
type attemptLimiter struct {
	mu           sync.Mutex
	failures     int
	windowStart  time.Time
	blockedUntil time.Time
}

const (
	bootstrapFailureWindow = time.Minute
	bootstrapFreeFailures  = 5
	bootstrapMaxBackoff    = 5 * time.Minute
)

func newAttemptLimiter() *attemptLimiter { return &attemptLimiter{} }

func (l *attemptLimiter) blockedFor() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Before(l.blockedUntil) {
		return l.blockedUntil.Sub(now)
	}
	if !l.windowStart.IsZero() && now.Sub(l.windowStart) > bootstrapFailureWindow {
		l.failures = 0
		l.windowStart = time.Time{}
	}
	return 0
}

func (l *attemptLimiter) fail() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.windowStart.IsZero() || now.Sub(l.windowStart) > bootstrapFailureWindow {
		l.windowStart = now
		l.failures = 0
	}
	l.failures++
	if l.failures >= bootstrapFreeFailures {
		shift := l.failures - bootstrapFreeFailures
		if shift > 8 {
			shift = 8
		}
		backoff := time.Second * time.Duration(1<<uint(shift))
		if backoff > bootstrapMaxBackoff {
			backoff = bootstrapMaxBackoff
		}
		l.blockedUntil = now.Add(backoff)
	}
}

func (l *attemptLimiter) succeed() {
	l.mu.Lock()
	l.failures = 0
	l.windowStart = time.Time{}
	l.blockedUntil = time.Time{}
	l.mu.Unlock()
}

func retryAfterSeconds(d time.Duration) int {
	secs := int((d + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	return secs
}

// handleIssueTicket implements POST /api/tickets.
//
// The endpoint is authenticated with the X-PhoneGlide-Token header only (ticket
// and token query parameters are never accepted for this endpoint). It issues
// short-lived, single-use, purpose-scoped tickets for browser contexts where
// custom headers cannot be attached: file downloads and WebSocket upgrades.
//
// Request JSON:
//
//	{
//	  "purpose": "download" | "ws" | "viewer",
//	  "device_id": "optional, binds a download ticket to a device id",
//	  "path": "optional, binds a download ticket to the remote file path",
//	  "session_id": "optional, binds a ws/viewer ticket to a session id"
//	}
//
// Response JSON:
//
//	{"ticket":"...","purpose":"...","expires_in":60,"expires_at":"..."}
//
// Tickets are accepted only as ?ticket=... on GET /api/devices/{id}/files/download
// (purpose download) and GET /api/ios-viewer/{id}/ws (purpose ws or viewer).
func (s *Server) handleIssueTicket(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Purpose   string `json:"purpose"`
		DeviceID  string `json:"device_id"`
		Path      string `json:"path"`
		SessionID string `json:"session_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, errorStatus(err), err)
		return
	}
	purpose := strings.ToLower(strings.TrimSpace(body.Purpose))
	if purpose == "ios-viewer" {
		// Compatibility alias used by older bundled iOS viewer pages.
		purpose = TicketPurposeViewer
	}
	switch purpose {
	case TicketPurposeDownload, TicketPurposeWS, TicketPurposeViewer:
	default:
		writeError(w, http.StatusBadRequest, errors.New("purpose must be one of download, ws, or viewer"))
		return
	}
	scope := ticketScope{
		DeviceID:  strings.TrimSpace(body.DeviceID),
		Path:      body.Path,
		SessionID: strings.TrimSpace(body.SessionID),
	}
	if purpose != TicketPurposeDownload {
		// A viewer/ws ticket is scoped to a session id only; ignore download
		// fields rather than rejecting so callers can reuse a generic body.
		scope.DeviceID = ""
		scope.Path = ""
	}
	token, err := s.tickets.issue(ticket{purpose: purpose, scope: scope}, shortLivedTicketTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ticket":     token,
		"purpose":    purpose,
		"expires_in": int(shortLivedTicketTTL / time.Second),
		"expires_at": time.Now().Add(shortLivedTicketTTL).UTC().Format(time.RFC3339),
	})
}

// ticketRoutePurpose reports whether the request is a GET route that accepts
// single-use query tickets, and which ticket purpose it expects.
func ticketRoutePurpose(r *http.Request) (route string, id string, ok bool) {
	if r.Method != http.MethodGet {
		return "", "", false
	}
	p := r.URL.Path
	const wsPrefix = "/api/ios-viewer/"
	if strings.HasPrefix(p, wsPrefix) && strings.HasSuffix(p, "/ws") {
		id = strings.TrimSuffix(strings.TrimPrefix(p, wsPrefix), "/ws")
		if id != "" && !strings.Contains(id, "/") {
			return TicketPurposeWS, id, true
		}
	}
	const devPrefix = "/api/devices/"
	if strings.HasPrefix(p, devPrefix) && strings.HasSuffix(p, "/files/download") {
		id = strings.TrimSuffix(strings.TrimPrefix(p, devPrefix), "/files/download")
		if id != "" && !strings.Contains(id, "/") {
			return TicketPurposeDownload, id, true
		}
	}
	return "", "", false
}

func ticketPurposeAllows(issued, route string) bool {
	switch route {
	case TicketPurposeDownload:
		return issued == TicketPurposeDownload
	case TicketPurposeWS:
		return issued == TicketPurposeWS || issued == TicketPurposeViewer
	default:
		return false
	}
}

func ticketScopeMatches(tk ticket, route, id string, r *http.Request) bool {
	switch route {
	case TicketPurposeDownload:
		if tk.scope.DeviceID != "" && tk.scope.DeviceID != id {
			return false
		}
		if tk.scope.Path != "" && tk.scope.Path != r.URL.Query().Get("path") {
			return false
		}
	case TicketPurposeWS:
		if tk.scope.SessionID != "" && tk.scope.SessionID != id {
			return false
		}
	}
	return true
}

func retryAfterHeader(w http.ResponseWriter, d time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(d)))
}

func (s *Server) bootstrapBlocked(w http.ResponseWriter) bool {
	if remaining := s.bootstrapLimiter.blockedFor(); remaining > 0 {
		retryAfterHeader(w, remaining)
		writeError(w, http.StatusTooManyRequests, fmt.Errorf("too many failed bootstrap attempts; retry in %s", remaining.Round(time.Second)))
		return true
	}
	return false
}
