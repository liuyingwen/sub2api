package egresspanel

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"
)

// 委托令牌：面板不再配置 sub2api 的管理员 Key。管理员经 sub2api 访问面板时，代理为这次请求
// 签发一个短时效令牌（DelegationHeader），面板调用 sub2api 管理接口时原样带回。
//
// 为什么不直接把管理员的 JWT 转给面板：JWT 开启了会话绑定，从面板容器（不同 IP/UA）发起的请求
// 会让 sub2api 撤销该管理员的会话。委托令牌不做会话绑定，但只能访问 delegationRoutes 列出的
// 几个接口，有效期 DelegationTTL，审计日志仍记在签发它的管理员名下。
const (
	// DelegationHeader 在「sub2api → 面板」和「面板 → sub2api」两个方向上都用这个头传递令牌。
	DelegationHeader = "X-Sub2API-Delegation"
	// DelegationTTL 覆盖面板最长的同步操作（批量绑定账号最多 5 分钟）。
	DelegationTTL = 10 * time.Minute
	// AuthMethodDelegation 写入 gin 上下文的 auth_method，审计日志据此区分来源。
	AuthMethodDelegation = "egress_panel_delegation"

	delegationPrefix = "egp1."
)

// delegationRoutes 是委托令牌允许访问的管理接口（方法 + gin 路由模板），与面板的 sub2api 客户端一致。
var delegationRoutes = map[string]struct{}{
	"GET /api/v1/admin/system/version": {},
	"GET /api/v1/admin/accounts":       {},
	"GET /api/v1/admin/accounts/:id":   {},
	"PUT /api/v1/admin/accounts/:id":   {},
	"GET /api/v1/admin/proxies":        {},
	"POST /api/v1/admin/proxies":       {},
	"DELETE /api/v1/admin/proxies/:id": {},
}

// DelegationRouteAllowed 判断委托令牌能否访问该接口；fullPath 用 gin 的路由模板（c.FullPath()）。
func DelegationRouteAllowed(method, fullPath string) bool {
	_, ok := delegationRoutes[strings.ToUpper(method)+" "+fullPath]
	return ok
}

var (
	ErrDelegationDisabled = errors.New("egress panel delegation disabled")
	ErrDelegationInvalid  = errors.New("invalid delegation token")
	ErrDelegationExpired  = errors.New("delegation token expired")
)

// delegationKey 在出口面板启用时由路由注册设置；为空表示不接受委托令牌。
var delegationKey atomic.Pointer[[]byte]

// SetDelegationSecret 用 sub2api 的 JWT 密钥派生委托令牌的签名密钥；传空则关闭委托。
func SetDelegationSecret(jwtSecret string) {
	jwtSecret = strings.TrimSpace(jwtSecret)
	if jwtSecret == "" {
		delegationKey.Store(nil)
		return
	}
	mac := hmac.New(sha256.New, []byte(jwtSecret))
	mac.Write([]byte("sub2api egress-panel delegation v1"))
	key := mac.Sum(nil)
	delegationKey.Store(&key)
}

func currentKey() []byte {
	if p := delegationKey.Load(); p != nil {
		return *p
	}
	return nil
}

type delegationClaims struct {
	UserID    int64 `json:"uid"`
	ExpiresAt int64 `json:"exp"`
}

// MintDelegation 为管理员 userID 签发委托令牌。
func MintDelegation(userID int64, now time.Time) (string, error) {
	key := currentKey()
	if key == nil {
		return "", ErrDelegationDisabled
	}
	if userID <= 0 {
		return "", ErrDelegationInvalid
	}
	payload, err := json.Marshal(delegationClaims{UserID: userID, ExpiresAt: now.Add(DelegationTTL).Unix()})
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return delegationPrefix + body + "." + sign(key, body), nil
}

// VerifyDelegation 校验签名和有效期，返回签发时的管理员 ID。用户状态与角色由调用方再查库确认。
func VerifyDelegation(token string, now time.Time) (int64, error) {
	key := currentKey()
	if key == nil {
		return 0, ErrDelegationDisabled
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(token), delegationPrefix)
	if !ok {
		return 0, ErrDelegationInvalid
	}
	body, sig, ok := strings.Cut(rest, ".")
	if !ok || body == "" || !hmac.Equal([]byte(sig), []byte(sign(key, body))) {
		return 0, ErrDelegationInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return 0, ErrDelegationInvalid
	}
	var claims delegationClaims
	if err := json.Unmarshal(raw, &claims); err != nil || claims.UserID <= 0 {
		return 0, ErrDelegationInvalid
	}
	if now.Unix() >= claims.ExpiresAt {
		return 0, ErrDelegationExpired
	}
	return claims.UserID, nil
}

func sign(key []byte, body string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
