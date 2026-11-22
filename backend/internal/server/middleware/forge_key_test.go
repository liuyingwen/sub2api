//go:build unit

package middleware

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const (
	forgeTestRealKey  = "sk-real-key"
	forgeTestEmail    = "Alice@Example.com"
	forgeManagedGroup = int64(2)
	forgeRegularGroup = int64(3)
	forgeTestJTI      = "0123456789abcdef0123456789abcdef"
	forgeTestDeviceID = "00000000-0000-0000-0000-000000000000"
	forgeTestUIDLower = "alice@example.com"
)

type forgeFixture struct {
	aesKey  []byte
	cfg     *config.Config
	svc     *service.APIKeyService
	lookups *atomic.Int32
}

// newForgeFixture 构造一个只认识 forgeTestRealKey 的认证环境，Key 属于 groupID。
// 非受管分组默认开启框架额度（非框架调用每日限额 5），见 newForgeFixtureWithQuota。
func newForgeFixture(t *testing.T, groupID int64, enabled bool, extraKeys ...[]byte) *forgeFixture {
	t.Helper()
	quota := 5.0
	return newForgeFixtureWithQuota(t, groupID, enabled, &quota, extraKeys...)
}

func newForgeFixtureWithQuota(t *testing.T, groupID int64, enabled bool, untaggedLimit *float64, extraKeys ...[]byte) *forgeFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	aesKey := make([]byte, 32)
	_, err := rand.Read(aesKey)
	require.NoError(t, err)

	group := &service.Group{ID: groupID, Name: "g", Status: service.StatusActive, Platform: service.PlatformOpenAI, Hydrated: true, UntaggedDailyLimitUSD: untaggedLimit}
	user := &service.User{ID: 7, Email: forgeTestEmail, Role: service.RoleUser, Status: service.StatusActive, Balance: 10, Concurrency: 3}
	apiKey := &service.APIKey{ID: 100, UserID: user.ID, Key: forgeTestRealKey, Status: service.StatusActive, User: user, Group: group}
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
	cfg.ForgeKey.Enabled = enabled
	cfg.ForgeKey.ManagedGroupIDs = []int64{forgeManagedGroup}
	cfg.ForgeKey.ClockSkewSeconds = 120
	cfg.ForgeKey.AESKeys = []string{base64.StdEncoding.EncodeToString(aesKey)}
	for _, k := range extraKeys {
		cfg.ForgeKey.AESKeys = append(cfg.ForgeKey.AESKeys, base64.StdEncoding.EncodeToString(k))
	}
	return &forgeFixture{aesKey: aesKey, cfg: cfg, svc: service.NewAPIKeyService(repo, nil, nil, nil, nil, nil, cfg), lookups: lookups}
}

func sealForge(t *testing.T, key []byte, realKey, uid string, ttl time.Duration) string {
	t.Helper()
	tok, err := service.SealForgeKey(key, service.ForgeKeyClaims{
		K: realKey, Exp: time.Now().Add(ttl).Unix(), UID: uid, Dev: forgeTestDeviceID, JTI: forgeTestJTI,
	})
	require.NoError(t, err)
	return tok
}

func (f *forgeFixture) token(t *testing.T) string {
	return sealForge(t, f.aesKey, forgeTestRealKey, forgeTestUIDLower, time.Hour)
}

type forgeObserved struct {
	tagged bool
	source *service.ForgeKeySource
}

func (f *forgeFixture) serve(mw gin.HandlerFunc, headers map[string]string) (*httptest.ResponseRecorder, forgeObserved) {
	var seen forgeObserved
	router := gin.New()
	router.Use(mw)
	router.GET("/t", func(c *gin.Context) {
		seen.tagged = service.IsFrameworkTagged(c.Request.Context())
		seen.source = service.ForgeKeySourceFromContext(c.Request.Context())
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/t", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w, seen
}

func (f *forgeFixture) main() gin.HandlerFunc {
	return gin.HandlerFunc(NewAPIKeyAuthMiddleware(f.svc, nil, f.cfg))
}

func bearer(k string) map[string]string { return map[string]string{"Authorization": "Bearer " + k} }

func TestForgeKeyManagedGroupAcceptsFk1InEveryHeader(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	tok := f.token(t)
	for name, headers := range map[string]map[string]string{
		"authorization":  bearer(tok),
		"x-api-key":      {"x-api-key": tok},
		"claude code 双头": {"Authorization": "Bearer " + tok, "x-api-key": tok},
	} {
		w, seen := f.serve(f.main(), headers)
		require.Equal(t, http.StatusOK, w.Code, name)
		require.True(t, seen.tagged, name)
		require.NotNil(t, seen.source, name)
		require.Equal(t, forgeTestUIDLower, seen.source.UID)
		require.Equal(t, forgeTestDeviceID, seen.source.Dev)
		require.Equal(t, forgeTestJTI, seen.source.JTI)
	}
}

func TestForgeKeyManagedGroupRejectsPlainKey(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	w, _ := f.serve(f.main(), bearer(forgeTestRealKey))
	require.Equal(t, http.StatusForbidden, w.Code)
	requireAPIKeyAuthError(t, w, forgeKeyRequiredCode, forgeKeyRequiredMessage)
}

func TestForgeKeyRegularGroupUnchanged(t *testing.T) {
	f := newForgeFixture(t, forgeRegularGroup, true)
	w, seen := f.serve(f.main(), bearer(forgeTestRealKey))
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, seen.tagged)
	require.Nil(t, seen.source)

	w, seen = f.serve(f.main(), bearer(f.token(t)))
	require.Equal(t, http.StatusOK, w.Code, "开启了框架额度的非受管分组：两种 Key 并存")
	require.True(t, seen.tagged)
}

func TestForgeKeyGroupWithoutFrameworkQuotaOnlyAcceptsPlainKey(t *testing.T) {
	f := newForgeFixtureWithQuota(t, forgeRegularGroup, true, nil)
	w, _ := f.serve(f.main(), bearer(f.token(t)))
	require.Equal(t, http.StatusForbidden, w.Code)
	requireAPIKeyAuthError(t, w, forgeKeyNotAllowedCode, forgeKeyNotAllowedMessage)

	w, seen := f.serve(f.main(), bearer(forgeTestRealKey))
	require.Equal(t, http.StatusOK, w.Code, "未开启框架额度的分组只用普通 Key")
	require.False(t, seen.tagged)

	google := APIKeyAuthWithSubscriptionGoogle(f.svc, nil, f.cfg)
	w, _ = f.serve(google, map[string]string{"x-goog-api-key": f.token(t)})
	require.Equal(t, http.StatusForbidden, w.Code)

	zero := 0.0
	onlyFramework := newForgeFixtureWithQuota(t, forgeRegularGroup, true, &zero)
	w, _ = onlyFramework.serve(onlyFramework.main(), bearer(onlyFramework.token(t)))
	require.Equal(t, http.StatusOK, w.Code, "限额为 0 也算开启了框架额度")
}

func TestForgeKeyManagedGroupWithoutQuotaStillAcceptsFk1(t *testing.T) {
	f := newForgeFixtureWithQuota(t, forgeManagedGroup, true, nil)
	w, _ := f.serve(f.main(), bearer(f.token(t)))
	require.Equal(t, http.StatusOK, w.Code, "受管分组只接受 fk1，不受框架额度开关影响")
	w, _ = f.serve(f.main(), bearer(forgeTestRealKey))
	require.Equal(t, http.StatusForbidden, w.Code)
}

func TestForgeKeyExpired(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	w, _ := f.serve(f.main(), bearer(sealForge(t, f.aesKey, forgeTestRealKey, forgeTestUIDLower, -200*time.Second)))
	require.Equal(t, http.StatusUnauthorized, w.Code)
	requireAPIKeyAuthError(t, w, forgeKeyExpiredCode, forgeKeyExpiredMessage)

	w, _ = f.serve(f.main(), bearer(sealForge(t, f.aesKey, forgeTestRealKey, forgeTestUIDLower, -60*time.Second)))
	require.Equal(t, http.StatusOK, w.Code, "120 秒时钟容忍内仍有效")
	require.Equal(t, int32(1), f.lookups.Load())
}

func TestForgeKeyInvalidRejectedBeforeLookup(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	other := make([]byte, 32)
	_, err := rand.Read(other)
	require.NoError(t, err)
	good := f.token(t)
	mid := len(service.ForgeKeyPrefix) + 30
	flipped := byte('A')
	if good[mid] == 'A' {
		flipped = 'B'
	}
	for name, tok := range map[string]string{
		"tampered":  good[:mid] + string(flipped) + good[mid+1:],
		"other key": sealForge(t, other, forgeTestRealKey, forgeTestUIDLower, time.Hour),
		"garbage":   "fk1.not-a-ciphertext",
	} {
		w, _ := f.serve(f.main(), bearer(tok))
		require.Equal(t, http.StatusUnauthorized, w.Code, name)
		requireAPIKeyAuthError(t, w, "INVALID_API_KEY", "Invalid API key")
	}
	require.Zero(t, f.lookups.Load())

	w, _ := f.serve(f.main(), bearer("fk2."+good[len(service.ForgeKeyPrefix):]))
	require.Equal(t, http.StatusUnauthorized, w.Code, "fk2. 不是短期 Key，按普通 Key 查不到")
}

func TestForgeKeyRotationAcceptsOldKey(t *testing.T) {
	old := make([]byte, 32)
	_, err := rand.Read(old)
	require.NoError(t, err)
	f := newForgeFixture(t, forgeManagedGroup, true, old)
	w, _ := f.serve(f.main(), bearer(sealForge(t, old, forgeTestRealKey, forgeTestUIDLower, time.Hour)))
	require.Equal(t, http.StatusOK, w.Code)
}

func TestForgeKeyUIDMustMatchKeyOwner(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	w, _ := f.serve(f.main(), bearer(sealForge(t, f.aesKey, forgeTestRealKey, "bob@example.com", time.Hour)))
	require.Equal(t, http.StatusForbidden, w.Code)
	requireAPIKeyAuthError(t, w, forgeKeyUserMismatchCode, forgeKeyUserMismatchMessage)

	w, _ = f.serve(f.main(), bearer(sealForge(t, f.aesKey, forgeTestRealKey, "ALICE@example.COM", time.Hour)))
	require.Equal(t, http.StatusOK, w.Code, "邮箱比较不区分大小写")
}

func TestForgeKeyDisabled(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, false)
	w, _ := f.serve(f.main(), bearer(f.token(t)))
	require.Equal(t, http.StatusUnauthorized, w.Code, "关闭时 fk1 一律 401")

	w, seen := f.serve(f.main(), bearer(forgeTestRealKey))
	require.Equal(t, http.StatusOK, w.Code, "关闭时受管分组规则不生效")
	require.False(t, seen.tagged)
}

func TestForgeKeyManagedGroupRejectsWebSocket(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	ws := map[string]string{"Authorization": "Bearer " + f.token(t), "Connection": "Upgrade", "Upgrade": "websocket"}
	w, _ := f.serve(f.main(), ws)
	require.Equal(t, http.StatusForbidden, w.Code)
	requireAPIKeyAuthError(t, w, forgeWebSocketNotAllowedCode, forgeWebSocketNotAllowedMsg)

	regular := newForgeFixture(t, forgeRegularGroup, true)
	ws["Authorization"] = "Bearer " + regular.token(t)
	w, _ = regular.serve(regular.main(), ws)
	require.Equal(t, http.StatusOK, w.Code, "非受管分组的 WebSocket 不受影响")
}

func TestForgeKeyGoogleMiddleware(t *testing.T) {
	f := newForgeFixture(t, forgeManagedGroup, true)
	google := APIKeyAuthWithSubscriptionGoogle(f.svc, nil, f.cfg)

	w, seen := f.serve(google, map[string]string{"x-goog-api-key": f.token(t)})
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, seen.tagged)
	require.NotNil(t, seen.source)

	w, _ = f.serve(google, map[string]string{"x-goog-api-key": forgeTestRealKey})
	require.Equal(t, http.StatusForbidden, w.Code)

	w, _ = f.serve(google, map[string]string{"x-goog-api-key": sealForge(t, f.aesKey, forgeTestRealKey, forgeTestUIDLower, -200*time.Second)})
	require.Equal(t, http.StatusUnauthorized, w.Code)
}
