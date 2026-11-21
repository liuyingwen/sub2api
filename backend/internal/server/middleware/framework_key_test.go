//go:build unit

package middleware

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const frameworkTestRealKey = "sk-real-key"

type frameworkKeyFixture struct {
	priv    *rsa.PrivateKey
	cfg     *config.Config
	svc     *service.APIKeyService
	lookups *atomic.Int32
}

// newFrameworkKeyFixture 构造一个只认识 frameworkTestRealKey 的认证环境。
// untaggedLimit 为 nil 表示分组未配置「无框架标识每日限额」；withPrivateKey 为 false 表示服务端未配置私钥。
func newFrameworkKeyFixture(t *testing.T, untaggedLimit *float64, withPrivateKey bool) *frameworkKeyFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	group := &service.Group{
		ID:                    101,
		Name:                  "g1",
		Status:                service.StatusActive,
		Platform:              service.PlatformAnthropic,
		Hydrated:              true,
		UntaggedDailyLimitUSD: untaggedLimit,
	}
	user := &service.User{ID: 7, Role: service.RoleUser, Status: service.StatusActive, Balance: 10, Concurrency: 3}
	apiKey := &service.APIKey{ID: 100, UserID: user.ID, Key: frameworkTestRealKey, Status: service.StatusActive, User: user, Group: group}
	apiKey.GroupID = &group.ID

	lookups := &atomic.Int32{}
	repo := &stubApiKeyRepo{getByKey: func(_ context.Context, key string) (*service.APIKey, error) {
		lookups.Add(1)
		if key != apiKey.Key {
			return nil, service.ErrAPIKeyNotFound
		}
		clone := *apiKey
		return &clone, nil
	}}

	cfg := &config.Config{RunMode: config.RunModeSimple}
	if withPrivateKey {
		der, err := x509.MarshalPKCS8PrivateKey(priv)
		require.NoError(t, err)
		cfg.FrameworkAuth.PrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	return &frameworkKeyFixture{
		priv:    priv,
		cfg:     cfg,
		svc:     service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg),
		lookups: lookups,
	}
}

func (f *frameworkKeyFixture) encrypt(t *testing.T, key string) string {
	t.Helper()
	credential, err := service.EncryptFrameworkKey(&f.priv.PublicKey, key)
	require.NoError(t, err)
	return credential
}

// serve 发送一次请求，返回状态码以及 handler 看到的框架标识（请求被拦截时为 false）。
func (f *frameworkKeyFixture) serve(mw gin.HandlerFunc, header, value string) (*httptest.ResponseRecorder, bool) {
	tagged := false
	router := gin.New()
	router.Use(mw)
	router.GET("/t", func(c *gin.Context) {
		tagged = service.IsFrameworkTagged(c.Request.Context())
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/t", nil)
	req.Header.Set(header, value)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w, tagged
}

func (f *frameworkKeyFixture) main() gin.HandlerFunc {
	return gin.HandlerFunc(NewAPIKeyAuthMiddleware(f.svc, nil, f.cfg))
}

func limitPtr(v float64) *float64 { return &v }

func TestAPIKeyAuthFrameworkKeyIsTagged(t *testing.T) {
	f := newFrameworkKeyFixture(t, limitPtr(5), true)
	credential := f.encrypt(t, frameworkTestRealKey)

	for header, value := range map[string]string{
		"x-api-key":     credential,
		"Authorization": "Bearer " + credential,
	} {
		w, tagged := f.serve(f.main(), header, value)
		require.Equal(t, http.StatusOK, w.Code, header)
		require.True(t, tagged, header)
	}
}

func TestAPIKeyAuthPlainKeyIsUntagged(t *testing.T) {
	f := newFrameworkKeyFixture(t, limitPtr(5), true)
	w, tagged := f.serve(f.main(), "x-api-key", frameworkTestRealKey)
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, tagged)
}

func TestAPIKeyAuthFrameworkKeyRejectedWhenGroupNotConfigured(t *testing.T) {
	f := newFrameworkKeyFixture(t, nil, true)

	w, _ := f.serve(f.main(), "x-api-key", f.encrypt(t, frameworkTestRealKey))
	require.Equal(t, http.StatusForbidden, w.Code)
	requireAPIKeyAuthError(t, w, frameworkKeyNotAllowedCode, frameworkKeyNotAllowedMessage)

	// 未配置的分组仍可用真实 Key。
	w, tagged := f.serve(f.main(), "x-api-key", frameworkTestRealKey)
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, tagged)
}

func TestAPIKeyAuthRejectsUndecryptableFrameworkKeyBeforeLookup(t *testing.T) {
	f := newFrameworkKeyFixture(t, limitPtr(5), true)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	foreign, err := service.EncryptFrameworkKey(&other.PublicKey, frameworkTestRealKey)
	require.NoError(t, err)

	for name, credential := range map[string]string{
		"garbage":        "fk1.not-a-ciphertext",
		"wrong key pair": foreign,
		"oversized":      "fk1." + strings.Repeat("A", service.MaxFrameworkKeyBytes),
	} {
		w, _ := f.serve(f.main(), "x-api-key", credential)
		require.Equal(t, http.StatusUnauthorized, w.Code, name)
	}
	require.Zero(t, f.lookups.Load())
}

func TestAPIKeyAuthRejectsFrameworkKeyWithoutPrivateKey(t *testing.T) {
	f := newFrameworkKeyFixture(t, limitPtr(5), false)
	w, _ := f.serve(f.main(), "x-api-key", f.encrypt(t, frameworkTestRealKey))
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.Zero(t, f.lookups.Load())
}

func TestAPIKeyAuthGoogleFrameworkKey(t *testing.T) {
	f := newFrameworkKeyFixture(t, limitPtr(5), true)
	google := APIKeyAuthWithSubscriptionGoogle(f.svc, nil, f.cfg)

	w, tagged := f.serve(google, "x-goog-api-key", f.encrypt(t, frameworkTestRealKey))
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, tagged)

	w, tagged = f.serve(google, "x-goog-api-key", frameworkTestRealKey)
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, tagged)

	w, _ = f.serve(google, "x-goog-api-key", "fk1.not-a-ciphertext")
	require.Equal(t, http.StatusUnauthorized, w.Code)

	unconfigured := newFrameworkKeyFixture(t, nil, true)
	w, _ = unconfigured.serve(APIKeyAuthWithSubscriptionGoogle(unconfigured.svc, nil, unconfigured.cfg), "x-goog-api-key", unconfigured.encrypt(t, frameworkTestRealKey))
	require.Equal(t, http.StatusForbidden, w.Code)
}
