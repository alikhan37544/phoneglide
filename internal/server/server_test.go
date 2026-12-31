package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alikhan37544/phoneglide/internal/config"
	"github.com/alikhan37544/phoneglide/internal/core"
)

func testHandler(t *testing.T) (*Server, string) {
	t.Helper()
	t.Setenv("PHONEGLIDE_CONFIG_DIR", t.TempDir())
	t.Setenv("PHONEGLIDE_TOKEN", "test-token-1234567890")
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

func TestAuthRequiredForAPI(t *testing.T) {
	h, token := testHandler(t)
	req := httptest.NewRequest("GET", "/api/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	req = httptest.NewRequest("GET", "/api/state", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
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
		req := httptest.NewRequest("GET", path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "PhoneGlide") && !strings.Contains(rec.Body.String(), "console.log") {
			t.Errorf("unexpected body for %s", path)
		}
	}
	req := httptest.NewRequest("GET", "/api/health?token="+token, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("query token health = %d", rec.Code)
	}
	wrong := httptest.NewRequest("GET", "/api/health?token=wrong", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, wrong)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", rec.Code)
	}
}

func TestInvalidJSONAndMissingSession(t *testing.T) {
	h, token := testHandler(t)
	req := httptest.NewRequest("POST", "/api/sessions", strings.NewReader("{not json"))
	req.Header.Set("X-PhoneGlide-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d", rec.Code)
	}
	req = httptest.NewRequest("DELETE", "/api/sessions/nope", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing session status = %d", rec.Code)
	}
}

func TestSettingsEndpoints(t *testing.T) {
	h, token := testHandler(t)
	req := httptest.NewRequest("GET", "/api/settings", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mirror":true`) {
		t.Fatalf("GET settings = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("PATCH", "/api/settings", strings.NewReader(`{"features":{"control":false,"multi_window":false}}`))
	req.Header.Set("X-PhoneGlide-Token", token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"control":false`) || !strings.Contains(rec.Body.String(), `"multi_window":false`) {
		t.Fatalf("PATCH settings = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("PATCH", "/api/settings", strings.NewReader(`{"features":{"bogus":true}}`))
	req.Header.Set("X-PhoneGlide-Token", token)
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
	req := httptest.NewRequest("GET", "/api/state", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Handler auth status = %d, want 401", rec.Code)
	}
	req = httptest.NewRequest("GET", "/api/does-not-exist", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api route = %d %q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestSecurityHeadersAndOriginChecks(t *testing.T) {
	srv, token := testHandler(t)
	req := httptest.NewRequest("POST", "/api/refresh", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want 403", rec.Code)
	}
	req = httptest.NewRequest("GET", "/", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Security-Policy") == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
}

func TestQueryTokenRejectedOnMutations(t *testing.T) {
	srv, token := testHandler(t)
	req := httptest.NewRequest("POST", "/api/refresh?token="+token, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("query token on POST status = %d, want 401", rec.Code)
	}
}

func TestBootstrapTicketIsSingleUse(t *testing.T) {
	srv, token := testHandler(t)
	boot, err := srv.NewBootstrapURL("http://127.0.0.1:17665")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(boot)
	if err != nil || !strings.HasPrefix(u.Fragment, "bootstrap=") {
		t.Fatalf("bootstrap URL = %q, err=%v", boot, err)
	}
	ticket := strings.TrimPrefix(u.Fragment, "bootstrap=")
	body := strings.NewReader(`{"ticket":"` + ticket + `"}`)
	req := httptest.NewRequest("POST", "/api/bootstrap", body)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), token) {
		t.Fatalf("bootstrap exchange = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("POST", "/api/bootstrap", strings.NewReader(`{"ticket":"`+ticket+`"}`))
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused bootstrap status = %d, want 401", rec.Code)
	}
}

func TestDownloadErrorsStayJSON(t *testing.T) {
	srv, token := testHandler(t)
	req := httptest.NewRequest("GET", "/api/devices/missing/files/download?path=/sdcard/x", nil)
	req.Header.Set("X-PhoneGlide-Token", token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("download missing device = %d %q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}
