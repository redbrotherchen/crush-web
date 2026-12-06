package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const testPassword = "crush-web-test-password"

// newAuthedMux 返回挂上 Middleware 的 mux,含根路径与静态资源路径,
// 用于断言中间件对所有路径生效。
func newAuthedMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/static/htmx.min.js", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return Middleware(testPassword)(mux)
}

func doGet(h http.Handler, path string, setBasicAuth bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if setBasicAuth {
		req.SetBasicAuth("any-user", testPassword)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMiddlewareRejectsMissingCredentials(t *testing.T) {
	rec := doGet(newAuthedMux(), "/", false)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); got != `Basic realm="crush-web"` {
		t.Errorf("WWW-Authenticate = %q, want %q", got, `Basic realm="crush-web"`)
	}
	if got := rec.Body.String(); got != "unauthorized" {
		t.Errorf("body = %q, want %q", got, "unauthorized")
	}
}

func TestMiddlewareRejectsWrongPassword(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("any-user", "wrong-password")
	rec := httptest.NewRecorder()
	newAuthedMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Error("WWW-Authenticate header missing")
	}
	if got := rec.Body.String(); got != "unauthorized" {
		t.Errorf("body = %q, want %q", got, "unauthorized")
	}
}

func TestMiddlewareRejectsMalformedAuthHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Basic !!!not-base64!!!")
	rec := httptest.NewRecorder()
	newAuthedMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestMiddlewareAllowsCorrectPassword(t *testing.T) {
	rec := doGet(newAuthedMux(), "/", true)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestMiddlewareProtectsStaticPaths(t *testing.T) {
	h := newAuthedMux()

	if rec := doGet(h, "/static/htmx.min.js", false); rec.Code != http.StatusUnauthorized {
		t.Errorf("static path without credentials: status = %d, want 401", rec.Code)
	}
	if rec := doGet(h, "/static/htmx.min.js", true); rec.Code != http.StatusOK {
		t.Errorf("static path with credentials: status = %d, want 200", rec.Code)
	}
}
