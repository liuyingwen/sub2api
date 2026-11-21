package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// dev-forge 短期 Key：Hub 用与 Sub2API 共享的 AES-256-GCM 密钥签发，1 小时有效。
//
//	fk1.<base64url 无填充( 12 字节 nonce ‖ AES-256-GCM 密文（含 16 字节认证标签） )>
//	AAD = "fk1"，明文 = {"k":真实Key,"exp":Unix秒,"uid":邮箱,"dev":设备ID,"jti":编号}
//
// Sub2API 解密后把 Key 换回明文里的真实 Key，之后查 Key、订阅、额度、限流、计费全部走原流程。
const (
	// ForgeKeyPrefix 短期 Key 的前缀。
	ForgeKeyPrefix = "fk1."
	// MaxForgeKeyBytes 短期 Key 的长度上限（64 位真实 Key 约 230 字符）。
	MaxForgeKeyBytes = 1024

	forgeKeyNonceSize = 12
	forgeKeyTagSize   = 16
)

var forgeKeyAAD = []byte("fk1")

var (
	// ErrForgeKeyInvalid 格式错误、所有密钥都解不开、或明文不合法。
	ErrForgeKeyInvalid = errors.New("invalid forge key")
	// ErrForgeKeyExpired 已超过 exp + 时钟容忍。
	ErrForgeKeyExpired = errors.New("forge key expired")
)

// ForgeKeyClaims 短期 Key 的明文。
type ForgeKeyClaims struct {
	K   string `json:"k"`
	Exp int64  `json:"exp"`
	UID string `json:"uid"`
	Dev string `json:"dev"`
	JTI string `json:"jti"`
}

// ForgeKeySource 经 fk1. 认证的请求来源（不含真实 Key），供限额、用量记录与日志使用。
type ForgeKeySource struct {
	UID       string
	Dev       string
	JTI       string
	ExpiresAt time.Time
}

// IsForgeKey 报告凭证是否为 fk1. 短期 Key。
func IsForgeKey(credential string) bool {
	return strings.HasPrefix(credential, ForgeKeyPrefix)
}

// UnwrapForgeKey 用 keys（新的在前）解开短期 Key，并按 skew 容忍校验过期。
func UnwrapForgeKey(credential string, keys [][]byte, now time.Time, skew time.Duration) (*ForgeKeyClaims, error) {
	if !IsForgeKey(credential) || len(credential) > MaxForgeKeyBytes {
		return nil, ErrForgeKeyInvalid
	}
	blob, err := base64.RawURLEncoding.DecodeString(credential[len(ForgeKeyPrefix):])
	if err != nil || len(blob) <= forgeKeyNonceSize+forgeKeyTagSize {
		return nil, ErrForgeKeyInvalid
	}
	nonce, sealed := blob[:forgeKeyNonceSize], blob[forgeKeyNonceSize:]
	for _, key := range keys {
		gcm, err := forgeKeyAEAD(key)
		if err != nil {
			continue
		}
		plain, err := gcm.Open(nil, nonce, sealed, forgeKeyAAD)
		if err != nil {
			continue // 密钥不对时认证标签必然校验失败，换下一把
		}
		var claims ForgeKeyClaims
		if json.Unmarshal(plain, &claims) != nil || !validForgeKeyClaims(&claims) {
			return nil, ErrForgeKeyInvalid
		}
		if now.Unix() > claims.Exp+int64(skew/time.Second) {
			return nil, ErrForgeKeyExpired
		}
		return &claims, nil
	}
	return nil, ErrForgeKeyInvalid
}

func validForgeKeyClaims(c *ForgeKeyClaims) bool {
	c.K = strings.TrimSpace(c.K)
	c.UID = strings.ToLower(strings.TrimSpace(c.UID))
	return c.K != "" && len(c.K) <= MaxAPIKeyCredentialBytes && utf8.ValidString(c.K) && !IsForgeKey(c.K) &&
		c.Exp > 0 && c.UID != ""
}

// SealForgeKey 生成短期 Key，是 Hub 侧签发逻辑的参考实现（测试用）。
func SealForgeKey(key []byte, claims ForgeKeyClaims) (string, error) {
	gcm, err := forgeKeyAEAD(key)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, forgeKeyNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return ForgeKeyPrefix + base64.RawURLEncoding.EncodeToString(gcm.Seal(nonce, nonce, plain, forgeKeyAAD)), nil
}

func forgeKeyAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// WithForgeKeySource 记录请求经 fk1. 认证及其来源；同时视为带框架标识（不受无标识每日限额约束）。
func WithForgeKeySource(ctx context.Context, claims *ForgeKeyClaims) context.Context {
	if claims == nil {
		return SetFrameworkTagged(ctx, false)
	}
	src := &ForgeKeySource{UID: claims.UID, Dev: claims.Dev, JTI: claims.JTI, ExpiresAt: time.Unix(claims.Exp, 0)}
	return SetFrameworkTagged(context.WithValue(ctx, ctxkey.ForgeKeySource, src), true)
}

// ForgeKeySourceFromContext 返回请求的 fk1. 来源；非 fk1. 请求返回 nil。
func ForgeKeySourceFromContext(ctx context.Context) *ForgeKeySource {
	if ctx == nil {
		return nil
	}
	src, _ := ctx.Value(ctxkey.ForgeKeySource).(*ForgeKeySource)
	return src
}

// CopyForgeKeySource 把 parent 的 fk1. 来源复制到 base（计费等异步任务使用）。
func CopyForgeKeySource(parent, base context.Context) context.Context {
	if src := ForgeKeySourceFromContext(parent); src != nil {
		return context.WithValue(base, ctxkey.ForgeKeySource, src)
	}
	return base
}
