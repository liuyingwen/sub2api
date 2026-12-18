//go:build unit

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResolveNestedApp(t *testing.T) {
	cases := []struct {
		path   string
		target nestedAppTarget
		file   string
	}{
		{"creator/image", nestedAppRedirect, "/creator/image/"},
		{"creator/image/", nestedAppIndex, "creator/image/index.html"},
		{"creator/image/index.html", nestedAppIndex, "creator/image/index.html"},
		{"creator/image/en", nestedAppIndex, "creator/image/en/index.html"},
		{"creator/image/en/", nestedAppIndex, "creator/image/en/index.html"},
		{"creator/image/assets/App-abc123.js", nestedAppAsset, "creator/image/assets/App-abc123.js"},
		{"creator", nestedAppNone, ""},
		{"creator/imagex", nestedAppNone, ""},
		{"index.html", nestedAppNone, ""},
		{"assets/index-abc.js", nestedAppNone, ""},
	}
	for _, tc := range cases {
		target, file := resolveNestedApp(tc.path)
		require.Equal(t, tc.target, target, tc.path)
		require.Equal(t, tc.file, file, tc.path)
	}
}

func TestSetCSPDirective(t *testing.T) {
	require.Equal(t,
		"default-src 'self'; frame-ancestors 'self'; base-uri 'self'",
		setCSPDirective("default-src 'self'; frame-ancestors 'none'; base-uri 'self'", "frame-ancestors", "'self'"))
	require.Equal(t,
		"default-src 'self'; frame-ancestors 'self'",
		setCSPDirective("default-src 'self'", "frame-ancestors", "'self'"))
}

func TestServeNestedApp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	distFS := fstest.MapFS{
		"index.html":                         {Data: []byte("<html>sub2api</html>")},
		"creator/image/index.html":           {Data: []byte("<html>playground</html>")},
		"creator/image/assets/App-abc123.js": {Data: []byte("console.log(1)")},
	}
	fileServer := http.FileServer(http.FS(distFS))

	serve := func(target string) *httptest.ResponseRecorder {
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Header("X-Frame-Options", "DENY")
			c.Header("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
			c.Next()
		})
		router.Use(func(c *gin.Context) {
			if serveNestedApp(c, distFS, fileServer, strings.TrimPrefix(c.Request.URL.Path, "/")) {
				return
			}
			c.String(http.StatusOK, "spa")
			c.Abort()
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		return w
	}

	t.Run("index is framable by same origin", func(t *testing.T) {
		for _, target := range []string{"/creator/image/", "/creator/image/index.html"} {
			w := serve(target)
			require.Equal(t, http.StatusOK, w.Code, target)
			require.Contains(t, w.Body.String(), "playground", target)
			require.Equal(t, "SAMEORIGIN", w.Header().Get("X-Frame-Options"))
			require.Contains(t, w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'")
			require.NotContains(t, w.Header().Get("Content-Security-Policy"), "'none'")
			require.Equal(t, "no-cache", w.Header().Get("Cache-Control"))
		}
	})

	t.Run("root without slash redirects", func(t *testing.T) {
		w := serve("/creator/image?x=1")
		require.Equal(t, http.StatusMovedPermanently, w.Code)
		require.Equal(t, "/creator/image/?x=1", w.Header().Get("Location"))
	})

	t.Run("assets keep default framing headers", func(t *testing.T) {
		w := serve("/creator/image/assets/App-abc123.js")
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "console.log(1)", w.Body.String())
		require.Equal(t, "DENY", w.Header().Get("X-Frame-Options"))
	})

	t.Run("missing files inside the app are 404", func(t *testing.T) {
		require.Equal(t, http.StatusNotFound, serve("/creator/image/assets/missing.js").Code)
		require.Equal(t, http.StatusNotFound, serve("/creator/image/missing/").Code)
	})

	t.Run("other paths fall through", func(t *testing.T) {
		w := serve("/creator")
		require.Equal(t, "spa", w.Body.String())
	})
}

func TestIsRegularFile(t *testing.T) {
	distFS := fstest.MapFS{
		"index.html":               {Data: []byte("x")},
		"creator/image/index.html": {Data: []byte("y")},
	}
	require.True(t, isRegularFile(distFS, "index.html"))
	require.True(t, isRegularFile(distFS, "creator/image/index.html"))
	require.False(t, isRegularFile(distFS, "creator"))
	require.False(t, isRegularFile(distFS, "creator/image"))
	require.False(t, isRegularFile(distFS, "missing.js"))
}

func TestAddCSPSources(t *testing.T) {
	policy := "default-src 'self'; connect-src 'self' https:; img-src 'self' data:"
	got := addCSPSources(policy, "connect-src", "data:", "blob:")
	want := "default-src 'self'; connect-src 'self' https: data: blob:; img-src 'self' data:"
	if got != want {
		t.Fatalf("addCSPSources() = %q, want %q", got, want)
	}
	if again := addCSPSources(got, "connect-src", "data:", "blob:"); again != want {
		t.Fatalf("addCSPSources() not idempotent: %q", again)
	}
	if noDirective := addCSPSources("default-src 'self'", "connect-src", "data:"); noDirective != "default-src 'self'" {
		t.Fatalf("addCSPSources() added a missing directive: %q", noDirective)
	}
}
