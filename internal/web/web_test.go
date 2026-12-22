package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/thkukuk/daikin-ac-webui/internal/auth"
)

func newTestHandler(t *testing.T, basePath string) http.Handler {
	t.Helper()
	h, err := New(nil, auth.New("admin", "x"), basePath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return h.Handler()
}

func do(h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestBasePathRedirectsAndLinks(t *testing.T) {
	// The reverse proxy may forward the full path or strip the prefix;
	// both must produce URLs below the base path.
	for _, prefix := range []string{"", "/daikin"} {
		h := newTestHandler(t, "/daikin")

		rec := do(h, http.MethodGet, prefix+"/", nil)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/daikin/login" {
			t.Errorf("GET %s/: got %d Location %q, want 303 /daikin/login", prefix, rec.Code, rec.Header().Get("Location"))
		}

		rec = do(h, http.MethodGet, prefix+"/devices/1.2.3.4/fragment", map[string]string{"HX-Request": "true"})
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != "/daikin/login" {
			t.Errorf("htmx GET %s/devices: got %d HX-Redirect %q, want 401 /daikin/login", prefix, rec.Code, rec.Header().Get("HX-Redirect"))
		}

		rec = do(h, http.MethodGet, prefix+"/login", nil)
		body, _ := io.ReadAll(rec.Body)
		for _, want := range []string{`action="/daikin/login"`, `href="/daikin/static/style.css"`} {
			if !strings.Contains(string(body), want) {
				t.Errorf("GET %s/login: body lacks %s", prefix, want)
			}
		}

		rec = do(h, http.MethodGet, prefix+"/static/style.css", nil)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s/static/style.css: got %d, want 200", prefix, rec.Code)
		}
	}
}

func TestBasePathWithoutTrailingSlash(t *testing.T) {
	rec := do(newTestHandler(t, "/daikin"), http.MethodGet, "/daikin", nil)
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/daikin/" {
		t.Errorf("GET /daikin: got %d Location %q, want 301 /daikin/", rec.Code, rec.Header().Get("Location"))
	}
}

func TestNoBasePath(t *testing.T) {
	h := newTestHandler(t, "")
	rec := do(h, http.MethodGet, "/", nil)
	if rec.Header().Get("Location") != "/login" {
		t.Errorf("GET /: Location %q, want /login", rec.Header().Get("Location"))
	}
	body, _ := io.ReadAll(do(h, http.MethodGet, "/login", nil).Body)
	if !strings.Contains(string(body), `action="/login"`) {
		t.Error("login form action is not /login")
	}
}
