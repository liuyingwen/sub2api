package middleware

import (
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	forgeKeyExpiredCode           = "FORGE_KEY_EXPIRED"
	forgeKeyExpiredMessage        = "Forge key has expired; dev-forge will fetch a new one automatically"
	forgeKeyRequiredCode          = "FORGE_KEY_REQUIRED"
	forgeKeyRequiredMessage       = "该 Key 属于团队分组，只能通过 dev-forge 使用：在本机运行 `forge models enable`。"
	forgeKeyUserMismatchCode      = "FORGE_KEY_USER_MISMATCH"
	forgeKeyUserMismatchMessage   = "Forge key does not belong to the owner of the API key"
	forgeWebSocketNotAllowedCode  = "FORGE_WEBSOCKET_NOT_ALLOWED"
	forgeWebSocketNotAllowedMsg   = "WebSocket is not available for team groups; use HTTP"
	forgeKeyNotAllowedCode        = "FORGE_KEY_NOT_ALLOWED"
	forgeKeyNotAllowedMessage     = "该 Key 所在分组未开启框架额度，不接受 dev-forge 短期 Key（fk1.），请使用普通 API Key。"
	forgeKeyFallbackClockSkewSecs = 120
)

// forgeKeyGate 负责 fk1. 短期 Key 的解密与受管分组规则；配置在中间件创建时读取一次。
type forgeKeyGate struct {
	enabled bool
	keys    [][]byte
	skew    time.Duration
	managed map[int64]struct{}
	now     func() time.Time
}

func newForgeKeyGate(cfg *config.Config) *forgeKeyGate {
	g := &forgeKeyGate{now: time.Now, skew: forgeKeyFallbackClockSkewSecs * time.Second}
	if cfg == nil || !cfg.ForgeKey.Enabled {
		return g
	}
	keys, err := cfg.ForgeKey.DecodedAESKeys()
	if err != nil || len(keys) == 0 {
		// 启动校验（Config.Validate）会先拦下；这里兜底为全部拒绝。
		logger.L().Error("forge_key is enabled but aes_keys are invalid; fk1. keys will be rejected")
		return g
	}
	g.enabled, g.keys, g.skew = true, keys, cfg.ForgeKey.ClockSkew()
	g.managed = make(map[int64]struct{}, len(cfg.ForgeKey.ManagedGroupIDs))
	for _, id := range cfg.ForgeKey.ManagedGroupIDs {
		g.managed[id] = struct{}{}
	}
	return g
}

// resolve 把客户端提交的凭证换成真实 API Key：普通 Key 原样返回；fk1. 解密后返回明文里的真实 Key。
// 关闭开关时 fk1. 一律 ErrForgeKeyInvalid。
func (g *forgeKeyGate) resolve(credential string) (string, *service.ForgeKeyClaims, error) {
	credential = strings.TrimSpace(credential)
	if !service.IsForgeKey(credential) {
		return credential, nil, nil
	}
	if g == nil || !g.enabled {
		return "", nil, service.ErrForgeKeyInvalid
	}
	claims, err := service.UnwrapForgeKey(credential, g.keys, g.now(), g.skew)
	if err != nil {
		return "", nil, err
	}
	return claims.K, claims, nil
}

func (g *forgeKeyGate) isManaged(apiKey *service.APIKey) bool {
	if g == nil || !g.enabled || apiKey == nil {
		return false
	}
	var groupID int64
	switch {
	case apiKey.Group != nil:
		groupID = apiKey.Group.ID
	case apiKey.GroupID != nil:
		groupID = *apiKey.GroupID
	}
	_, ok := g.managed[groupID]
	return ok
}

type forgeKeyRejection struct {
	status  int
	code    string
	message string
	reason  IngressRejectReason
}

// authorize 在查到 Key 记录后执行 fk1. 相关规则，并把结果写入请求 context：
//   - fk1. 的 uid 必须等于 Key 所属用户邮箱（不区分大小写），否则 403；
//   - 分组未开启框架额度（未设置「非框架调用每日限额」）且不是受管分组 → 不接受 fk1.，403 FORGE_KEY_NOT_ALLOWED；
//     开启了框架额度的分组 fk1. 与明文 Key 并存（fk1. 不受该限额约束，明文 Key 受约束）；
//   - 受管分组只接受 fk1.，明文 Key 403 FORGE_KEY_REQUIRED；
//   - 受管分组不允许 WebSocket（短期 Key 过期后长连接无法再校验）。
func (g *forgeKeyGate) authorize(c *gin.Context, apiKey *service.APIKey, claims *service.ForgeKeyClaims) *forgeKeyRejection {
	if claims != nil {
		email := ""
		if apiKey != nil && apiKey.User != nil {
			email = strings.ToLower(strings.TrimSpace(apiKey.User.Email))
		}
		if email == "" || email != claims.UID {
			g.logRejection(apiKey, "uid_mismatch")
			return &forgeKeyRejection{403, forgeKeyUserMismatchCode, forgeKeyUserMismatchMessage, IngressRejectGroupNotAllowed}
		}
	}
	managed := g.isManaged(apiKey)
	if claims != nil && !managed && !groupHasFrameworkQuota(apiKey) {
		g.logRejection(apiKey, "fk1_on_group_without_framework_quota")
		return &forgeKeyRejection{403, forgeKeyNotAllowedCode, forgeKeyNotAllowedMessage, IngressRejectGroupNotAllowed}
	}
	if managed {
		if claims == nil {
			g.logRejection(apiKey, "plain_key_on_managed_group")
			return &forgeKeyRejection{403, forgeKeyRequiredCode, forgeKeyRequiredMessage, IngressRejectForgeKeyRequired}
		}
		if isWebSocketUpgradeRequest(c) {
			g.logRejection(apiKey, "websocket_on_managed_group")
			return &forgeKeyRejection{403, forgeWebSocketNotAllowedCode, forgeWebSocketNotAllowedMsg, IngressRejectForgeKeyRequired}
		}
	}
	c.Request = c.Request.WithContext(service.WithForgeKeySource(c.Request.Context(), claims))
	return nil
}

// groupHasFrameworkQuota 分组是否开启了框架额度（设置了「非框架调用每日限额」，含 0）。
func groupHasFrameworkQuota(apiKey *service.APIKey) bool {
	return apiKey != nil && apiKey.Group != nil && apiKey.Group.HasUntaggedDailyLimit()
}

func (g *forgeKeyGate) logRejection(apiKey *service.APIKey, reason string) {
	fields := []zap.Field{zap.String("component", "auth.forge_key"), zap.String("reason", reason)}
	if apiKey != nil {
		fields = append(fields, zap.Int64("api_key_id", apiKey.ID), zap.Int64("user_id", apiKey.UserID))
		if apiKey.GroupID != nil {
			fields = append(fields, zap.Int64("group_id", *apiKey.GroupID))
		}
	}
	logger.L().Warn("forge_key.request_rejected", fields...)
}

// apiKeyCredentialLimit 返回某个凭证（或携带它的请求头值）允许的最大长度：fk1. 比真实 Key 长。
func apiKeyCredentialLimit(value string) int {
	credential := strings.TrimSpace(value)
	if i := strings.LastIndexByte(credential, ' '); i >= 0 {
		credential = credential[i+1:]
	}
	if service.IsForgeKey(credential) {
		return service.MaxForgeKeyBytes
	}
	return service.MaxAPIKeyCredentialBytes
}

func apiKeyCredentialTooLarge(value string) bool {
	return len(value) > apiKeyCredentialLimit(value)
}
