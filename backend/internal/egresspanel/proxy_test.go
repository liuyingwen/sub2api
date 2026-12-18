package egresspanel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type seenRequest struct {
	method, path, query, body string
	header                    http.Header
}

func newUpstream(t *testing.T, seen *[]seenRequest) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*seen = append(*seen, seenRequest{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()})
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><style>.a{}</style></head><body><script>api("api/status")</script></body></html>`))
			return
		}
		w.Header().Set("Set-Cookie", "panel=1")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// closeNotifyRecorder 补上 gin 包装 ResponseWriter 时 ReverseProxy 要用的 CloseNotify。
type closeNotifyRecorder struct{ *httptest.ResponseRecorder }

func (closeNotifyRecorder) CloseNotify() <-chan bool { return make(chan bool) }

func newRecorder() closeNotifyRecorder { return closeNotifyRecorder{httptest.NewRecorder()} }

func newRouter(t *testing.T, p *Proxy) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("/api/v1/egress-panel")
	g.GET("/", p.ServeIndex)
	g.Any("/api/*path", p.ServeAPI)
	return r
}

func TestNewRejectsInvalidURL(t *testing.T) {
	for _, raw := range []string{"ftp://x", "egress-panel:18080", "http://"} {
		if _, err := New(raw); err == nil {
			t.Fatalf("expected error for %q", raw)
		}
	}
	p, err := New("  ")
	if err != nil || p != nil {
		t.Fatalf("empty url should disable proxy, got %v %v", p, err)
	}
}

func TestServeAPIForwardsPathAndStripsCredentials(t *testing.T) {
	var seen []seenRequest
	up := newUpstream(t, &seen)
	p, err := New(up.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	r := newRouter(t, p)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/egress-panel/api/profiles/abc/probe?refresh=1", strings.NewReader(`{"x":1}`))
	req.Header.Set("Authorization", "Bearer admin-jwt")
	req.Header.Set("Cookie", "sid=1")
	req.Header.Set("x-api-key", "admin-key")
	req.Header.Set("Content-Type", "application/json")
	w := newRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("Set-Cookie from panel must be dropped")
	}
	if len(seen) != 1 {
		t.Fatalf("expected 1 upstream request, got %d", len(seen))
	}
	got := seen[0]
	if got.method != http.MethodPost || got.path != "/api/profiles/abc/probe" || got.query != "refresh=1" || got.body != `{"x":1}` {
		t.Fatalf("unexpected upstream request %+v", got)
	}
	for _, h := range []string{"Authorization", "Cookie", "X-Api-Key"} {
		if got.header.Get(h) != "" {
			t.Fatalf("header %s must not reach the panel", h)
		}
	}
}

func TestServeAPIUnreachable(t *testing.T) {
	p, err := New("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	w := newRecorder()
	newRouter(t, p).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/egress-panel/api/status", nil))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "error") {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
	}
}

func TestServeIndexInjectsShimWithNonce(t *testing.T) {
	var seen []seenRequest
	up := newUpstream(t, &seen)
	p, _ := New(up.URL)
	w := newRecorder()
	newRouter(t, p).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/egress-panel/", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d", w.Code)
	}
	if w.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("page must only be framed same-origin")
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-ancestors 'self'") || !strings.Contains(csp, "script-src 'nonce-") {
		t.Fatalf("unexpected csp %q", csp)
	}
	nonce := csp[strings.Index(csp, "'nonce-")+7:]
	nonce = nonce[:strings.Index(nonce, "'")]
	body := w.Body.String()
	if strings.Count(body, `<script nonce="`+nonce+`">`) != 2 {
		t.Fatalf("both scripts must carry the nonce: %s", body)
	}
	if strings.Index(body, "auth_token") > strings.Index(body, `api("api/status")`) {
		t.Fatalf("auth shim must run before the panel script")
	}
}

func TestServeIndexUnavailable(t *testing.T) {
	p, _ := New("http://127.0.0.1:1")
	w := newRecorder()
	newRouter(t, p).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/egress-panel/", nil))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "不可达") {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
	}
}

func TestInjectAuthShimWithoutScript(t *testing.T) {
	out := string(InjectAuthShim([]byte(`<html><head></HEAD><body></body></html>`), "n"))
	if !strings.Contains(out, `<script nonce="n">`) || strings.Index(out, "<script") > strings.Index(out, "</HEAD>") {
		t.Fatalf("shim should be inserted before </head>: %s", out)
	}
}

func TestServeAPIAttachesDelegation(t *testing.T) {
	SetDelegationSecret("test-secret")
	t.Cleanup(func() { SetDelegationSecret("") })
	var seen []seenRequest
	up := newUpstream(t, &seen)
	p, _ := New(up.URL)
	p.SubjectID = func(*gin.Context) (int64, bool) { return 7, true }

	req := httptest.NewRequest(http.MethodGet, "/api/v1/egress-panel/api/accounts", nil)
	req.Header.Set(DelegationHeader, "forged-by-browser")
	w := newRecorder()
	newRouter(t, p).ServeHTTP(w, req)

	if len(seen) != 1 {
		t.Fatalf("expected 1 upstream request")
	}
	uid, err := VerifyDelegation(seen[0].header.Get(DelegationHeader), time.Now())
	if err != nil || uid != 7 {
		t.Fatalf("panel should receive a valid delegation for the admin, got uid=%d err=%v", uid, err)
	}
}

func TestDelegationRouteAllowlist(t *testing.T) {
	if !DelegationRouteAllowed("put", "/api/v1/admin/accounts/:id") || DelegationRouteAllowed("DELETE", "/api/v1/admin/accounts/:id") {
		t.Fatal("unexpected allowlist result")
	}
}
