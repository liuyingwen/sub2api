package config

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestForgeKeyConfigFromEnv(t *testing.T) {
	resetViperWithJWTSecret(t)
	k1 := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	k2 := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	t.Setenv("FORGE_KEY_ENABLED", "true")
	t.Setenv("FORGE_KEY_MANAGED_GROUP_IDS", "2,5")
	t.Setenv("FORGE_KEY_AES_KEYS", k1+","+k2)
	t.Setenv("FORGE_KEY_CLOCK_SKEW_SECONDS", "90")

	cfg, err := Load()
	require.NoError(t, err)
	require.True(t, cfg.ForgeKey.Enabled)
	require.Equal(t, []int64{2, 5}, cfg.ForgeKey.ManagedGroupIDs)
	keys, err := cfg.ForgeKey.DecodedAESKeys()
	require.NoError(t, err)
	require.Len(t, keys, 2)
	require.Equal(t, byte('a'), keys[0][0], "新的在前，顺序保持")
	require.Equal(t, int64(90), int64(cfg.ForgeKey.ClockSkew().Seconds()))
}

func TestForgeKeyConfigDefaultsOff(t *testing.T) {
	resetViperWithJWTSecret(t)
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.ForgeKey.Enabled)
	require.Equal(t, 120, cfg.ForgeKey.ClockSkewSeconds)
}

func TestForgeKeyConfigValidate(t *testing.T) {
	good := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	short := base64.StdEncoding.EncodeToString([]byte("too-short"))

	require.NoError(t, ForgeKeyConfig{}.Validate(), "关闭且无密钥合法")
	require.NoError(t, ForgeKeyConfig{Enabled: true, AESKeys: []string{good}, ManagedGroupIDs: []int64{2}}.Validate())
	require.Error(t, ForgeKeyConfig{Enabled: true}.Validate(), "启用但没有密钥")
	require.Error(t, ForgeKeyConfig{Enabled: true, AESKeys: []string{good, "not base64!"}}.Validate())
	require.Error(t, ForgeKeyConfig{Enabled: true, AESKeys: []string{good, short}}.Validate(), "不是 32 字节")
	require.Error(t, ForgeKeyConfig{Enabled: true, AESKeys: []string{good}, ManagedGroupIDs: []int64{0}}.Validate())

	err := ForgeKeyConfig{Enabled: true, AESKeys: []string{short}}.Validate()
	require.Error(t, err)
	require.NotContains(t, err.Error(), short, "报错不回显密钥")
}

func TestForgeKeyConfigRejectedAtStartup(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("FORGE_KEY_ENABLED", "true")
	_, err := Load()
	require.ErrorContains(t, err, "forge_key")
}

func TestForgeKeyConfigEmptyManagedGroupsFromEnv(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("FORGE_KEY_ENABLED", "true")
	t.Setenv("FORGE_KEY_MANAGED_GROUP_IDS", "")
	t.Setenv("FORGE_KEY_AES_KEYS", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32))))
	cfg, err := Load()
	require.NoError(t, err)
	require.Empty(t, cfg.ForgeKey.ManagedGroupIDs)
}
