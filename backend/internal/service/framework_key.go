package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"
)

// 框架加密 Key：运营方的框架用公钥把用户的真实 API Key 加密后交给 Agent，
// Agent 把它当作 API Key 发送；服务端用私钥解密还原出真实 Key 再走正常认证。
//
//	fk1.<base64url(RSA-OAEP-SHA256(公钥, 真实 API Key))>   （base64url 不带 padding，OAEP label 为空）
//
// 能解密成功即说明请求经过框架，Agent 自始至终拿不到真实 Key。
const (
	// FrameworkKeyPrefix 框架加密 Key 的前缀。
	FrameworkKeyPrefix = "fk1."
	// MaxFrameworkKeyBytes 框架加密 Key 的长度上限（RSA-4096 密文约 690 字节）。
	MaxFrameworkKeyBytes = 1024
)

// ErrFrameworkKeyInvalid 表示 fk1. Key 无法解密为合法的真实 API Key（含服务端未配置私钥）。
var ErrFrameworkKeyInvalid = errors.New("invalid framework key")

// IsFrameworkKey 报告客户端提交的凭证是否为框架加密 Key。
func IsFrameworkKey(credential string) bool {
	return strings.HasPrefix(credential, FrameworkKeyPrefix)
}

// DecryptFrameworkKey 用私钥把 fk1. Key 还原成真实 API Key。
func DecryptFrameworkKey(priv *rsa.PrivateKey, credential string) (string, error) {
	if priv == nil || !IsFrameworkKey(credential) || len(credential) > MaxFrameworkKeyBytes {
		return "", ErrFrameworkKeyInvalid
	}
	sealed, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(credential, FrameworkKeyPrefix))
	if err != nil {
		return "", ErrFrameworkKeyInvalid
	}
	plain, err := rsa.DecryptOAEP(sha256.New(), nil, priv, sealed, nil)
	if err != nil {
		return "", ErrFrameworkKeyInvalid
	}
	key := strings.TrimSpace(string(plain))
	if key == "" || len(key) > MaxAPIKeyCredentialBytes || !utf8.ValidString(key) || IsFrameworkKey(key) {
		return "", ErrFrameworkKeyInvalid
	}
	return key, nil
}

// EncryptFrameworkKey 用公钥生成 fk1. Key，是框架侧加密逻辑的参考实现。
func EncryptFrameworkKey(pub *rsa.PublicKey, apiKey string) (string, error) {
	sealed, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, []byte(apiKey), nil)
	if err != nil {
		return "", err
	}
	return FrameworkKeyPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}
