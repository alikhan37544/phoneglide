package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alikhan37544/phoneglide/internal/config"
	"github.com/alikhan37544/phoneglide/internal/core"
)

const testHost = "127.0.0.1:17665"

func testHandler(t *testing.T) (*Server, string) {
	t.Helper()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", t.TempDir())
	t.Setenv("PHONEGLIDE_TOKEN", "test-token-1234567890")
	t.Setenv("PHONEGLIDE_ALLOW_REMOTE", "")
	t.Setenv("PHONEGLIDE_ALLOWED_HOSTS", "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PHONEGLIDE_ADB", "/nonexistent/adb")
	t.Setenv("PHONEGLIDE_SCRCPY", "/nonexistent/scrcpy")
	t.Setenv("PHONEGLIDE_PYMOBILEDEVICE3", "/nonexistent/pymobiledevice3")
	t.Setenv("PHONEGLIDE_DEVICE_ID", "/nonexistent/idevice_id")
	t.Setenv("PHONEGLIDE_IDEVICEINFO", "/nonexistent/ideviceinfo")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := core.New(cfg)
	web := fstest.MapFS{"index.html": {Data: []byte("<html>PhoneGlide</html>")}, "app.js": {Data: []byte("console.log('pg')")}}
	srv := New(c, cfg.Token, web)
	return srv, cfg.Token
}

func newRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = testHost
	return req
}

func authRequest(method, target string, body io.Reader, token string) *http.Request {
	req := newRequest(method, target, body)
	req.Header.Set("X-PhoneGlide-Token", token)
	return req
}

func jsonRequest(method, target, body, token string) *http.Request {
	req := authRequest(method, target, strings.NewReader(body), token)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func bootstrapRequest(ticket string) *http.Request {
	body := strings.NewReader(`{"ticket":"` + ticket + `"}`)
	req := newRequest("POST", "/api/bootstrap", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+testHost)
	return req
}

func bootstrapTicket(t *testing.T, srv *Server) string {
	t.Helper()
	boot, err := srv.NewBootstrapURL("http://" + testHost)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(boot)
	if err != nil || !strings.HasPrefix(u.Fragment, "bootstrap=") {
		t.Fatalf("bootstrap URL = %q, err=%v", boot, err)
	}
	return strings.TrimPrefix(u.Fragment, "bootstrap=")
}

func TestAuthRequiredForAPI(t *testing.T) {
	h, token := testHandler(t)
	req := newRequest("GET", "/api/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	req = authRequest("GET", "/api/state", nil, token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var state map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("invalid state JSON: %v", err)
	}
	if _, ok := state["devices"]; !ok {
		t.Fatal("state missing devices")
	}
	if _, ok := state["sessions"]; !ok {
		t.Fatal("state missing sessions")
	}
}

func TestTokenQueryAndStatic(t *testing.T) {
	h, token := testHandler(t)
	for _, path := range []string{"/", "/app.js", "/some/panel?panel=apps"} {
		req := newRequest("GET", path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "PhoneGlide") && !strings.Contains(rec.Body.String(), "console.log") {
			t.Errorf("unexpected body for %s", path)
		}
	}
	// Health is unauthenticated; query tokens are ignored there.
	req := newRequest("GET", "/api/health?token="+token, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d, body=%s", rec.Code, rec.Body.String())
	}
	// Long-lived query tokens are no longer accepted for ordinary API GETs.
	req = newRequest("GET", "/api/state?token="+token, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("query token state = %d, want 401", rec.Code)
	}
}

func TestInvalidJSONAndMissingSession(t *testing.T) {
	h, token := testHandler(t)
	req := authRequest("POST", "/api/sessions", strings.NewReader("{not json"), token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d, body=%s", rec.Code, rec.Body.String())
	}
	req = authRequest("DELETE", "/api/sessions/nope", nil, token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing session status = %d", rec.Code)
	}
}

func TestSettingsEndpoints(t *testing.T) {
	h, token := testHandler(t)
	req := authRequest("GET", "/api/settings", nil, token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mirror":true`) {
		t.Fatalf("GET settings = %d %s", rec.Code, rec.Body.String())
	}
	req = jsonRequest("PATCH", "/api/settings", `{"features":{"control":false,"multi_window":false}}`, token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"control":false`) || !strings.Contains(rec.Body.String(), `"multi_window":false`) {
		t.Fatalf("PATCH settings = %d %s", rec.Code, rec.Body.String())
	}
	req = jsonRequest("PATCH", "/api/settings", `{"features":{"bogus":true}}`, token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown feature status = %d", rec.Code)
	}
}

func TestURLWithToken(t *testing.T) {
	got := URLWithToken("http://127.0.0.1:17665", "abc def")
	if !strings.Contains(got, "token=abc+def") {
		t.Fatalf("unexpected URL %q", got)
	}
}

func TestHandlerEnforcesAuthAndAPIFallbackJSON(t *testing.T) {
	srv, token := testHandler(t)
	rec := httptest.NewRecorder()
	req := newRequest("GET", "/api/state", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Handler auth status = %d, want 401", rec.Code)
	}
	req = authRequest("GET", "/api/does-not-exist", nil, token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api route = %d %q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestSecurityHeadersAndOriginChecks(t *testing.T) {
	srv, token := testHandler(t)
	req := authRequest("POST", "/api/refresh", nil, token)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want 403", rec.Code)
	}
	// Origin checks apply consistently to GETs too.
	req = authRequest("GET", "/api/state", nil, token)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin GET status = %d, want 403", rec.Code)
	}
	// A matching same-origin Origin is accepted.
	req = authRequest("POST", "/api/refresh", nil, token)
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin POST status = %d, body=%s", rec.Code, rec.Body.String())
	}
	req = newRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Security-Policy") == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
}

func TestQueryTokenRejectedOnMutations(t *testing.T) {
	srv, token := testHandler(t)
	req := newRequest("POST", "/api/refresh?token="+token, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("query token on POST status = %d, want 401", rec.Code)
	}
	// Tickets are not accepted on arbitrary GET endpoints either.
	req = newRequest("GET", "/api/state?ticket=anything", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ticket on ordinary GET status = %d, want 401", rec.Code)
	}
}

func TestBootstrapTicketIsSingleUse(t *testing.T) {
	srv, token := testHandler(t)
	ticket := bootstrapTicket(t, srv)
	req := bootstrapRequest(ticket)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), token) {
		t.Fatalf("bootstrap exchange = %d %s", rec.Code, rec.Body.String())
	}
	req = bootstrapRequest(ticket)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused bootstrap status = %d, want 401", rec.Code)
	}
}

func TestBootstrapOriginContentTypeAndSize(t *testing.T) {
	srv, _ := testHandler(t)
	ticket := bootstrapTicket(t, srv)

	// Missing or cross-origin Origin is rejected before consuming the ticket.
	req := newRequest("POST", "/api/bootstrap", strings.NewReader(`{"ticket":"`+ticket+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bootstrap missing Origin = %d, want 403", rec.Code)
	}

	req = bootstrapRequest(ticket)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bootstrap cross-origin = %d, want 403", rec.Code)
	}

	// Content-Type must be application/json.
	req = bootstrapRequest(ticket)
	req.Header.Del("Content-Type")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("bootstrap missing content type = %d, want 415", rec.Code)
	}
	req = bootstrapRequest(ticket)
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("bootstrap text/plain = %d, want 415", rec.Code)
	}

	// Trailing garbage in the JSON body is rejected.
	req = newRequest("POST", "/api/bootstrap", strings.NewReader(`{"ticket":"`+ticket+`"} {"x":1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bootstrap trailing JSON = %d, want 400", rec.Code)
	}

	// More than 16 KiB is rejected with 413.
	large := `{"ticket":"` + ticket + `","pad":"` + strings.Repeat("a", bootstrapMaxJSONBody) + `"}`
	req = newRequest("POST", "/api/bootstrap", strings.NewReader(large))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized bootstrap = %d, want 413", rec.Code)
	}

	// The valid ticket is still usable afterwards (failed attempts are under
	// the rate-limit threshold).
	req = bootstrapRequest(ticket)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid bootstrap after rejections = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestBootstrapFailedAttemptBackoff(t *testing.T) {
	srv, _ := testHandler(t)
	for i := 0; i < bootstrapFreeFailures; i++ {
		req := bootstrapRequest("not-a-real-ticket")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i, rec.Code)
		}
	}
	req := bootstrapRequest("another-invalid-ticket")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited bootstrap = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("rate-limited bootstrap missing Retry-After")
	}
}

func TestTicketEndpointAndSingleUse(t *testing.T) {
	srv, token := testHandler(t)

	// Issuance requires the header token, never a query token.
	req := newRequest("POST", "/api/tickets?token="+token, strings.NewReader(`{"purpose":"download"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ticket issue with query token = %d, want 401", rec.Code)
	}
	// JSON content type is required.
	req = authRequest("POST", "/api/tickets", strings.NewReader(`{"purpose":"download"}`), token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("ticket issue without content type = %d, want 415", rec.Code)
	}
	req = jsonRequest("POST", "/api/tickets", `{"purpose":"bogus"}`, token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ticket issue bogus purpose = %d, want 400", rec.Code)
	}

	issueTicket := func(body string) string {
		t.Helper()
		req := jsonRequest("POST", "/api/tickets", body, token)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("issue ticket = %d body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Ticket string `json:"ticket"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Ticket == "" {
			t.Fatalf("invalid ticket response: %s", rec.Body.String())
		}
		return resp.Ticket
	}

	// A download ticket authenticates exactly one GET download and then burns.
	downloadTicket := issueTicket(`{"purpose":"download"}`)
	downloadPath := "/api/devices/missing/files/download?path=/sdcard/x"
	req = newRequest("GET", downloadPath+"&ticket="+downloadTicket, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("download with ticket = %d %q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	req = newRequest("GET", downloadPath+"&ticket="+downloadTicket, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused download ticket = %d, want 401", rec.Code)
	}

	// Ticket scope is enforced and consumes the ticket on mismatch.
	scoped := issueTicket(`{"purpose":"download","device_id":"device-a","path":"/sdcard/a"}`)
	req = newRequest("GET", "/api/devices/device-b/files/download?path=/sdcard/a&ticket="+scoped, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("out-of-scope download ticket = %d, want 403", rec.Code)
	}

	// A ws/viewer ticket is accepted on the viewer WS route (auth passes and
	// the handler reports the missing session); wrong-purpose tickets are 403.
	wsTicket := issueTicket(`{"purpose":"viewer","session_id":"sess-1"}`)
	req = newRequest("GET", "/api/ios-viewer/sess-1/ws?ticket="+wsTicket, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("viewer ws ticket route = %d, want 404", rec.Code)
	}
	legacyViewerTicket := issueTicket(`{"purpose":"ios-viewer","session_id":"sess-1"}`)
	req = newRequest("GET", "/api/ios-viewer/sess-1/ws?ticket="+legacyViewerTicket, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("legacy ios-viewer ticket route = %d, want 404", rec.Code)
	}
	wrongPurpose := issueTicket(`{"purpose":"ws"}`)
	req = newRequest("GET", downloadPath+"&ticket="+wrongPurpose, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong-purpose ticket = %d, want 403", rec.Code)
	}

	// Cross-origin download with a ticket is rejected before consumption.
	originTicket := issueTicket(`{"purpose":"download"}`)
	req = newRequest("GET", downloadPath+"&ticket="+originTicket, nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin download ticket = %d, want 403", rec.Code)
	}
	req = newRequest("GET", downloadPath+"&ticket="+originTicket, nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("ticket after rejected cross-origin = %d, want 404", rec.Code)
	}
}

func TestDecodeJSONTrailingAndSize(t *testing.T) {
	srv, token := testHandler(t)
	req := jsonRequest("POST", "/api/sessions", `{"device_id":"x"} {"extra":true}`, token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("trailing JSON = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}
	huge := strings.NewReader(strings.Repeat("a", defaultMaxJSONBody+10))
	req = authRequest("POST", "/api/sessions", huge, token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized JSON = %d, want 413 body=%s", rec.Code, rec.Body.String())
	}
	req = authRequest("POST", "/api/sessions", strings.NewReader(`{"device_id":"x"}`), token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("missing JSON content type = %d, want 415", rec.Code)
	}
}

func TestOptionalBodyChunkedEmpty(t *testing.T) {
	srv, token := testHandler(t)
	req := authRequest("POST", "/api/remembered/forget?id=does-not-exist", nil, token)
	req.Body = io.NopCloser(strings.NewReader(""))
	req.ContentLength = -1
	req.TransferEncoding = []string{"chunked"}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chunked empty forgot endpoint = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHostAllowlist(t *testing.T) {
	srv, token := testHandler(t)
	allowedHosts := []string{"127.0.0.1:17665", "localhost:17665", "[::1]:17665", "127.0.0.1", "[::1]"}
	for _, host := range allowedHosts {
		req := authRequest("GET", "/api/state", nil, token)
		req.Host = host
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("Host %q status = %d, want 200", host, rec.Code)
		}
	}
	// Non-loopback Host is rejected even with a valid token.
	req := authRequest("GET", "/api/state", nil, token)
	req.Host = "evil.example:17665"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback Host = %d, want 403", rec.Code)
	}
	req = newRequest("GET", "/", nil)
	req.Host = "evil.example"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback static Host = %d, want 403", rec.Code)
	}
	// Explicitly configured hosts are allowed.
	srv.AddAllowedHost("phoneglide.lan")
	req = authRequest("GET", "/api/state", nil, token)
	req.Host = "phoneglide.lan:17665"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("configured Host = %d, want 200", rec.Code)
	}
	// Remote mode allows arbitrary Host values.
	srv.SetAllowRemote(true)
	req = authRequest("GET", "/api/state", nil, token)
	req.Host = "evil.example:17665"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote Host = %d, want 200", rec.Code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv, _ := testHandler(t)
	req := newRequest("GET", "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid health JSON: %v", err)
	}
	if body["ok"] != true || body["app"] != "phoneglide" || body["version"] == "" || body["instance_id"] == "" {
		t.Fatalf("unexpected health response: %s", rec.Body.String())
	}
	req = newRequest("GET", "/api/health", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin health = %d, want 403", rec.Code)
	}
	req = newRequest("GET", "/api/health", nil)
	req.Host = "evil.example"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback health = %d, want 403", rec.Code)
	}
	other, _ := testHandler(t)
	if other.instanceID == srv.instanceID {
		t.Fatal("separate server instances share an instance id")
	}
}

func TestErrorStatusMapping(t *testing.T) {
	srv, token := testHandler(t)
	req := jsonRequest("PATCH", "/api/settings", `{"features":{"files":false}}`, token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable files = %d body=%s", rec.Code, rec.Body.String())
	}
	req = authRequest("GET", "/api/devices/missing/files", nil, token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("feature-disabled status = %d, want 403 body=%s", rec.Code, rec.Body.String())
	}
}

func TestViewerSlotCap(t *testing.T) {
	srv, _ := testHandler(t)
	for i := 0; i < maxConcurrentViewerStreams; i++ {
		if !srv.acquireViewerSlot() {
			t.Fatalf("slot %d unexpectedly unavailable", i)
		}
	}
	if srv.acquireViewerSlot() {
		t.Fatal("viewer slot cap was not enforced")
	}
	srv.releaseViewerSlot()
	if !srv.acquireViewerSlot() {
		t.Fatal("released viewer slot was not reusable")
	}
}

func TestDependenciesEndpointListsRequiredTools(t *testing.T) {
	h, token := testHandler(t)
	req := authRequest("GET", "/api/dependencies", nil, token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dependencies status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Ready bool `json:"ready"`
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid dependencies JSON: %v", err)
	}
	if body.Ready || len(body.Items) != 3 {
		t.Fatalf("unexpected dependencies response: %s", rec.Body.String())
	}
	seen := map[string]bool{}
	for _, item := range body.Items {
		seen[item.ID] = true
	}
	for _, want := range []string{"scrcpy", "adb", "pymobiledevice3"} {
		if !seen[want] {
			t.Fatalf("dependencies response missing %q: %s", want, rec.Body.String())
		}
	}
}

func TestForgetRememberedEndpoint(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", dir)
	t.Setenv("PHONEGLIDE_TOKEN", "test-token-1234567890")
	t.Setenv("PHONEGLIDE_ALLOW_REMOTE", "")
	t.Setenv("PHONEGLIDE_ALLOWED_HOSTS", "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PHONEGLIDE_ADB", "/nonexistent/adb")
	t.Setenv("PHONEGLIDE_SCRCPY", "/nonexistent/scrcpy")
	t.Setenv("PHONEGLIDE_PYMOBILEDEVICE3", "/nonexistent/pymobiledevice3")
	t.Setenv("PHONEGLIDE_DEVICE_ID", "/nonexistent/idevice_id")
	t.Setenv("PHONEGLIDE_IDEVICEINFO", "/nonexistent/ideviceinfo")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	remembered := `[{"driver":"ios","id":"ios:udid-1","name":"iPhone","serial":"udid-1","host":"192.168.1.9"}]`
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(cfg.Remembered)), []byte(remembered), 0o600); err != nil {
		t.Fatal(err)
	}
	c := core.New(cfg)
	srv := New(c, cfg.Token, fstest.MapFS{"index.html": {Data: []byte("<html>PhoneGlide</html>")}})

	req := authRequest("GET", "/api/state", nil, cfg.Token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ios:udid-1"`) {
		t.Fatalf("state with remembered = %d %s", rec.Code, rec.Body.String())
	}

	req = jsonRequest("DELETE", "/api/remembered", `{"id":"ios:udid-1"}`, cfg.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("forget status = %d body=%s", rec.Code, rec.Body.String())
	}
	req = authRequest("GET", "/api/state", nil, cfg.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), `"ios:udid-1"`) {
		t.Fatalf("state still has forgotten device: %s", rec.Body.String())
	}
}

func TestDownloadErrorsStayJSON(t *testing.T) {
	srv, token := testHandler(t)
	req := authRequest("GET", "/api/devices/missing/files/download?path=/sdcard/x", nil, token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("download missing device = %d %q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}
