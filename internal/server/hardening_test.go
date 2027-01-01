package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHardeningHealthContractAndHeaders(t *testing.T) {
	srv, _ := testHandler(t)

	// Health is an unauthenticated discovery/version probe, but still carries
	// the security headers and must never be cached.
	req := newRequest("GET", "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		OK         bool   `json:"ok"`
		App        string `json:"app"`
		Version    string `json:"version"`
		InstanceID string `json:"instance_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid health JSON: %v", err)
	}
	if !body.OK || body.App != "phoneglide" || body.Version == "" || body.InstanceID == "" {
		t.Fatalf("unexpected health body: %s", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("health Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("health Cache-Control = %q, want no-store", cc)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("Referrer-Policy") != "no-referrer" ||
		rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
	// Same host without Origin and with a matching Origin both work.
	req = newRequest("GET", "/api/health", nil)
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin health status = %d body=%s", rec.Code, rec.Body.String())
	}
	// Health is still subject to Host/Origin policy.
	for _, mutate := range []func(*http.Request){
		func(r *http.Request) { r.Host = "evil.example" },
		func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		func(r *http.Request) { r.Header.Set("Origin", "null") },
	} {
		req = newRequest("GET", "/api/health", nil)
		mutate(req)
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("health with rejected host/origin = %d, want 403 (%s)", rec.Code, rec.Body.String())
		}
	}
}

func TestHardeningNormalizeAuthority(t *testing.T) {
	cases := []struct {
		in       string
		wantHost string
		wantPort string
		wantOK   bool
	}{
		{"127.0.0.1:17665", "127.0.0.1", "17665", true},
		{"localhost", "localhost", "", true},
		{"LOCALHOST.:17665", "localhost", "17665", true},
		{"[::1]:17665", "::1", "17665", true},
		{"[::1]", "::1", "", true},
		{"[127.0.0.1]", "127.0.0.1", "", true},
		{"[0:0:0:0:0:0:0:1]:80", "::1", "80", true},
		{"example_host:8080", "example_host", "8080", true},
		{"127.0.0.1:00080", "127.0.0.1", "80", true},
		{"", "", "", false},
		{"localhost:", "", "", false},
		{"localhost:0", "", "", false},
		{"localhost:65536", "", "", false},
		{"localhost:+80", "", "", false},
		{"localhost:80:80", "", "", false},
		{"user@localhost", "", "", false},
		{"localhost/path", "", "", false},
		{"localhost?x", "", "", false},
		{"localhost#x", "", "", false},
		{"local host", "", "", false},
		{"localhost\r\nX: 1", "", "", false},
		{"::1", "", "", false},
		{"[::1", "", "", false},
		{"[::1]x", "", "", false},
		{"exämple.com", "", "", false},
		{"[::1]:abc", "", "", false},
	}
	for _, tc := range cases {
		host, port, ok := normalizeAuthority(tc.in)
		if ok != tc.wantOK || host != tc.wantHost || port != tc.wantPort {
			t.Errorf("normalizeAuthority(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, host, port, ok, tc.wantHost, tc.wantPort, tc.wantOK)
		}
	}
}

func TestHardeningOriginRules(t *testing.T) {
	srv, _ := testHandler(t)
	validate := func(host, origin string) error {
		req := httptest.NewRequest("POST", "http://"+testHost+"/api/shutdown", nil)
		req.Host = host
		req.Header.Set("Origin", origin)
		return srv.validateOrigin(req, false)
	}

	allowed := []struct{ host, origin string }{
		{"127.0.0.1:17665", "http://127.0.0.1:17665"},
		{"127.0.0.1:17665", "https://127.0.0.1:17665"},
		{"127.0.0.1:17665", "HTTP://127.0.0.1:17665"},
		{"127.0.0.1:17665", "http://127.0.0.1:17665/"},
		{"127.0.0.1:80", "http://127.0.0.1"},
		{"127.0.0.1", "http://127.0.0.1:80"},
		{"127.0.0.1", "https://127.0.0.1"},
		{"localhost:17665", "http://localhost:17665"},
		{"[::1]:17665", "http://[::1]:17665"},
		{"LOCALHOST:17665", "http://localhost:17665"},
	}
	for _, tc := range allowed {
		if err := validate(tc.host, tc.origin); err != nil {
			t.Errorf("validateOrigin(host=%q origin=%q) unexpectedly failed: %v", tc.host, tc.origin, err)
		}
	}

	rejected := []struct{ host, origin string }{
		{"127.0.0.1:17665", "http://127.0.0.1:17666"},
		{"127.0.0.1:17665", "http://127.0.0.1"},
		{"127.0.0.1", "http://127.0.0.1:17665"},
		{"127.0.0.1:17665", "http://localhost:17665"},
		{"127.0.0.1:17665", "null"},
		{"127.0.0.1:17665", "://bad"},
		{"127.0.0.1:17665", "file:///etc/passwd"},
		{"127.0.0.1:17665", "http://user@127.0.0.1:17665"},
		{"127.0.0.1:17665", "http://127.0.0.1:17665/path"},
		{"127.0.0.1:17665", "http://127.0.0.1:17665/?x=1"},
		{"127.0.0.1:17665", "http://127.0.0.1:17665/#frag"},
		{"bad host", "http://bad host"},
		{"127.0.0.1:17665", "http://evil.example"},
	}
	for _, tc := range rejected {
		if err := validate(tc.host, tc.origin); err == nil {
			t.Errorf("validateOrigin(host=%q origin=%q) should fail", tc.host, tc.origin)
		}
	}
	// Missing Origin is allowed for normal requests but required for bootstrap.
	req := httptest.NewRequest("POST", "http://"+testHost+"/api/bootstrap", nil)
	req.Host = testHost
	if err := srv.validateOrigin(req, false); err != nil {
		t.Errorf("optional origin should be allowed: %v", err)
	}
	if err := srv.validateOrigin(req, true); err == nil {
		t.Error("required origin should reject a missing Origin header")
	}
}

func TestHardeningTicketStoreLifecycle(t *testing.T) {
	st := newTicketStore()
	first, err := st.issue(ticket{purpose: TicketPurposeDownload, scope: ticketScope{DeviceID: "dev-1", Path: "/sdcard/a"}}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.issue(ticket{purpose: ticketPurposeBootstrap}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if first == "" || second == "" || first == second {
		t.Fatalf("tickets = %q, %q", first, second)
	}
	secondCopy := second
	tk, ok := st.consume(first)
	if !ok || tk.purpose != TicketPurposeDownload || tk.scope.DeviceID != "dev-1" || tk.scope.Path != "/sdcard/a" {
		t.Fatalf("consumed ticket = %+v ok=%v", tk, ok)
	}
	if _, ok := st.consume(first); ok {
		t.Fatal("ticket was consumable twice")
	}

	// Expired tickets are rejected and consumed; issuing prunes expired entries.
	expired, err := st.issue(ticket{purpose: TicketPurposeWS}, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.consume(expired); ok {
		t.Fatal("expired ticket was accepted")
	}
	pruned, err := st.issue(ticket{purpose: TicketPurposeViewer}, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.issue(ticket{purpose: TicketPurposeDownload}, time.Minute); err != nil {
		t.Fatal(err)
	}
	st.mu.Lock()
	_, prunedStillPresent := st.items[pruned]
	st.mu.Unlock()
	if prunedStillPresent {
		t.Fatal("issue did not prune expired tickets")
	}
	if tk, ok := st.consume(secondCopy); !ok || tk.purpose != ticketPurposeBootstrap {
		t.Fatalf("unconsumed ticket lost after pruning: %+v %v", tk, ok)
	}
}

func TestHardeningBootstrapExpiredWrongPurposeAndURL(t *testing.T) {
	srv, _ := testHandler(t)

	bootURL, err := srv.NewBootstrapURL("http://" + testHost)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(bootURL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u.Fragment, "bootstrap=") || len(strings.TrimPrefix(u.Fragment, "bootstrap=")) != 48 {
		t.Fatalf("bootstrap URL fragment = %q", u.Fragment)
	}
	if u.Scheme != "http" || u.Host != testHost || u.Path != "" {
		t.Fatalf("bootstrap URL mutated unexpectedly: %q", u.String())
	}

	// Expired bootstrap ticket.
	expired, err := srv.tickets.issue(ticket{purpose: ticketPurposeBootstrap}, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, bootstrapRequest(expired))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired bootstrap ticket = %d, want 401", rec.Code)
	}

	// A valid ticket for a different purpose must not unlock bootstrap.
	wrong, err := srv.tickets.issue(ticket{purpose: TicketPurposeDownload}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, bootstrapRequest(wrong))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-purpose bootstrap ticket = %d, want 401", rec.Code)
	}

	// Extra/unknown JSON fields are ignored as long as the ticket is valid, and
	// the returned token is the exact configured token.
	valid, err := srv.tickets.issue(ticket{purpose: ticketPurposeBootstrap}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"ticket":"` + valid + `","unused":true}`
	req := newRequest("POST", "/api/bootstrap", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "test-token-1234567890") {
		t.Fatalf("bootstrap with extra fields = %d %s", rec.Code, rec.Body.String())
	}
	// The URL must not leak the long-lived token.
	nextURL, err := srv.NewBootstrapURL("http://" + testHost)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(nextURL, "test-token") {
		t.Fatal("bootstrap URL contains the long-lived token")
	}
}

func TestHardeningShutdownEndpoint(t *testing.T) {
	srv, token := testHandler(t)
	called := make(chan struct{}, 2)
	srv.SetShutdown(func() { called <- struct{}{} })

	// Cross-origin shutdown is rejected before invoking the callback.
	req := authRequest("POST", "/api/shutdown", nil, token)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin shutdown = %d, want 403", rec.Code)
	}

	req = authRequest("POST", "/api/shutdown", nil, token)
	req.Header.Set("Origin", "http://"+testHost)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("shutdown = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown callback was not invoked")
	}
}

func TestHardeningTicketPurposeAndScopeHelpers(t *testing.T) {
	if !ticketPurposeAllows(TicketPurposeDownload, TicketPurposeDownload) {
		t.Error("download ticket should allow download route")
	}
	if ticketPurposeAllows(TicketPurposeWS, TicketPurposeDownload) {
		t.Error("ws ticket must not allow download route")
	}
	if !ticketPurposeAllows(TicketPurposeViewer, TicketPurposeWS) || !ticketPurposeAllows(TicketPurposeWS, TicketPurposeWS) {
		t.Error("ws/viewer tickets should allow ws route")
	}
	if ticketPurposeAllows(TicketPurposeDownload, TicketPurposeWS) {
		t.Error("download ticket must not allow ws route")
	}

	req := httptest.NewRequest("GET", "http://"+testHost+"/api/devices/dev-1/files/download?path=/sdcard/a", nil)
	if !ticketScopeMatches(ticket{scope: ticketScope{DeviceID: "dev-1", Path: "/sdcard/a"}}, TicketPurposeDownload, "dev-1", req) {
		t.Error("matching download scope should be accepted")
	}
	if ticketScopeMatches(ticket{scope: ticketScope{DeviceID: "dev-2"}}, TicketPurposeDownload, "dev-1", req) {
		t.Error("device mismatch should be rejected")
	}
	if ticketScopeMatches(ticket{scope: ticketScope{Path: "/sdcard/b"}}, TicketPurposeDownload, "dev-1", req) {
		t.Error("path mismatch should be rejected")
	}
	wsReq := httptest.NewRequest("GET", "http://"+testHost+"/api/ios-viewer/sess-1/ws", nil)
	if !ticketScopeMatches(ticket{scope: ticketScope{SessionID: "sess-1"}}, TicketPurposeWS, "sess-1", wsReq) {
		t.Error("matching ws scope should be accepted")
	}
	if ticketScopeMatches(ticket{scope: ticketScope{SessionID: "sess-2"}}, TicketPurposeWS, "sess-1", wsReq) {
		t.Error("ws session mismatch should be rejected")
	}

	// Retry-After rounds up to whole seconds and never returns zero.
	if got := retryAfterSeconds(10 * time.Millisecond); got != 1 {
		t.Errorf("retryAfterSeconds(10ms) = %d, want 1", got)
	}
	if got := retryAfterSeconds(2500 * time.Millisecond); got != 3 {
		t.Errorf("retryAfterSeconds(2.5s) = %d, want 3", got)
	}
}

func TestHardeningHostPolicySetters(t *testing.T) {
	srv, token := testHandler(t)
	srv.SetAllowedHosts("PhoneGlide.LAN", "bad host", "192.168.1.5:17665")
	srv.hostMu.RLock()
	got := make([]string, 0, len(srv.allowedHosts))
	for h := range srv.allowedHosts {
		got = append(got, h)
	}
	srv.hostMu.RUnlock()
	// Map iteration order is nondeterministic; compare as sets.
	want := map[string]bool{"phoneglide.lan": true, "192.168.1.5": true}
	if len(got) != len(want) {
		t.Fatalf("allowedHosts = %v, want keys %v", got, want)
	}
	for _, h := range got {
		if !want[h] {
			t.Fatalf("unexpected allowed host %q in %v", h, got)
		}
	}
	req := authRequest("GET", "/api/state", nil, token)
	req.Host = "phoneglide.lan:17665"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("configured host = %d, want 200", rec.Code)
	}
	// Replacing the allowlist removes the previous host.
	srv.SetAllowedHosts("other.lan")
	req = authRequest("GET", "/api/state", nil, token)
	req.Host = "phoneglide.lan:17665"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("removed allowed host = %d, want 403", rec.Code)
	}
	// SetAllowRemote(true) followed by false restores loopback-only policy.
	srv.SetAllowRemote(true)
	req = authRequest("GET", "/api/state", nil, token)
	req.Host = "arbitrary.example:17665"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote allowed host = %d, want 200", rec.Code)
	}
	srv.SetAllowRemote(false)
	req = authRequest("GET", "/api/state", nil, token)
	req.Host = "arbitrary.example:17665"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote disabled host = %d, want 403", rec.Code)
	}

	// Direct hostAllowed checks for IPv6, trailing dot and host:port variants.
	for _, host := range []string{"127.0.0.1:17665", "localhost:17665", "[::1]:17665", "localhost.", "127.0.0.1."} {
		if !srv.hostAllowed(host) {
			t.Errorf("hostAllowed(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"", "evil.example", "127.0.0.1:notaport", "127.0.0.1:", "[::1", "user@127.0.0.1"} {
		if srv.hostAllowed(host) {
			t.Errorf("hostAllowed(%q) = true, want false", host)
		}
	}
	if !reflect.DeepEqual(srv.allowedHosts, map[string]struct{}{"other.lan": {}}) {
		t.Fatalf("final allowedHosts = %#v", srv.allowedHosts)
	}
}

func TestHardeningInstanceIDsAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		srv, _ := testHandler(t)
		if srv.instanceID == "" {
			t.Fatal("empty instance id")
		}
		if seen[srv.instanceID] {
			t.Fatalf("duplicate instance id %q", srv.instanceID)
		}
		seen[srv.instanceID] = true
	}
}
