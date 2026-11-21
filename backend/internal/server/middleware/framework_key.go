package middleware

import (
	"crypto/rsa"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	frameworkKeyNotAllowedCode    = "FRAMEWORK_KEY_NOT_ALLOWED"
	frameworkKeyNotAllowedMessage = "Framework-encrypted API keys are not enabled for this group; use the plain API key"
)

// loadFrameworkPrivateKey 读取解密 fk1. Key 的私钥；未配置或配置有误时返回 nil（所有 fk1. Key 被拒绝）。
func loadFrameworkPrivateKey(cfg *config.Config) *rsa.PrivateKey {
	if cfg == nil {
		return nil
	}
	key, err := cfg.FrameworkAuth.LoadPrivateKey()
	if err != nil {
		logger.L().Error("framework_auth private key is invalid; fk1. keys will be rejected", zap.Error(err))
		return nil
	}
	return key
}

// apiKeyCredentialLimit 返回某个凭证（或携带它的请求头值）允许的最大长度：fk1. 密文比真实 Key 长。
func apiKeyCredentialLimit(value string) int {
	credential := strings.TrimSpace(value)
	if i := strings.LastIndexByte(credential, ' '); i >= 0 {
		credential = credential[i+1:]
	}
	if service.IsFrameworkKey(credential) {
		return service.MaxFrameworkKeyBytes
	}
	return service.MaxAPIKeyCredentialBytes
}

func apiKeyCredentialTooLarge(value string) bool {
	return len(value) > apiKeyCredentialLimit(value)
}

// resolveFrameworkKey 把客户端提交的凭证还原成真实 API Key。
//
// 普通 Key 原样返回；fk1. Key 用私钥解密，viaFramework 为 true。
// ok 为 false 表示这是一个无法解密的 fk1. Key，应按无效 Key 拒绝。
func resolveFrameworkKey(priv *rsa.PrivateKey, credential string) (key string, viaFramework bool, ok bool) {
	credential = strings.TrimSpace(credential)
	if !service.IsFrameworkKey(credential) {
		return credential, false, true
	}
	key, err := service.DecryptFrameworkKey(priv, credential)
	if err != nil {
		return "", true, false
	}
	return key, true, true
}

// applyFrameworkKey 把「请求是否经框架加密 Key 认证」写入请求 context，供限额校验与计费使用。
//
// 经 fk1. 认证的请求不受分组「无框架标识每日限额」约束，也不计入无标识用量。
// 分组没有配置该限额时不接受 fk1. Key（只能用真实 Key），此时返回 false。
func applyFrameworkKey(c *gin.Context, apiKey *service.APIKey, viaFramework bool) bool {
	if viaFramework && (apiKey == nil || apiKey.Group == nil || !apiKey.Group.HasUntaggedDailyLimit()) {
		return false
	}
	c.Request = c.Request.WithContext(service.SetFrameworkTagged(c.Request.Context(), viaFramework))
	return true
}
