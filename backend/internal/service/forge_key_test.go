//go:build unit

package service

import (
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func forgeTestKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	_, err := rand.Read(k)
	require.NoError(t, err)
	return k
}

func forgeTestClaims(exp time.Time) ForgeKeyClaims {
	return ForgeKeyClaims{K: "sk-real", Exp: exp.Unix(), UID: "Alice@Example.com", Dev: "dev-1", JTI: "0123456789abcdef0123456789abcdef"}
}

func TestUnwrapForgeKeyRoundTripAndRotation(t *testing.T) {
	now := time.Now()
	oldKey, newKey := forgeTestKey(t), forgeTestKey(t)

	tok, err := SealForgeKey(oldKey, forgeTestClaims(now.Add(time.Hour)))
	require.NoError(t, err)
	require.True(t, IsForgeKey(tok))
	require.Less(t, len(tok), 300)

	claims, err := UnwrapForgeKey(tok, [][]byte{newKey, oldKey}, now, 120*time.Second)
	require.NoError(t, err, "轮换期旧密钥签发的 Key 仍然有效")
	require.Equal(t, "sk-real", claims.K)
	require.Equal(t, "alice@example.com", claims.UID, "uid 统一小写")
	require.Equal(t, "dev-1", claims.Dev)
}

func TestUnwrapForgeKeyExpiry(t *testing.T) {
	now := time.Now()
	key := forgeTestKey(t)
	withinSkew, err := SealForgeKey(key, forgeTestClaims(now.Add(-60*time.Second)))
	require.NoError(t, err)
	_, err = UnwrapForgeKey(withinSkew, [][]byte{key}, now, 120*time.Second)
	require.NoError(t, err, "过期 60 秒仍在 120 秒容忍内")

	expired, err := SealForgeKey(key, forgeTestClaims(now.Add(-200*time.Second)))
	require.NoError(t, err)
	_, err = UnwrapForgeKey(expired, [][]byte{key}, now, 120*time.Second)
	require.ErrorIs(t, err, ErrForgeKeyExpired)
}

func TestUnwrapForgeKeyRejectsInvalid(t *testing.T) {
	now := time.Now()
	key, other := forgeTestKey(t), forgeTestKey(t)
	good, err := SealForgeKey(key, forgeTestClaims(now.Add(time.Hour)))
	require.NoError(t, err)
	seal := func(c ForgeKeyClaims) string {
		tok, err := SealForgeKey(key, c)
		require.NoError(t, err)
		return tok
	}
	noUID := forgeTestClaims(now.Add(time.Hour))
	noUID.UID = ""
	noKey := forgeTestClaims(now.Add(time.Hour))
	noKey.K = ""
	nested := forgeTestClaims(now.Add(time.Hour))
	nested.K = "fk1.abc"
	noExp := forgeTestClaims(now.Add(time.Hour))
	noExp.Exp = 0

	// 篡改密文中间的一个字符
	mid := len(ForgeKeyPrefix) + 20
	flipped := byte('A')
	if good[mid] == 'A' {
		flipped = 'B'
	}
	tampered := good[:mid] + string(flipped) + good[mid+1:]

	cases := map[string]string{
		"wrong key":     "", // filled below
		"tampered":      tampered,
		"fk2 prefix":    "fk2." + good[len(ForgeKeyPrefix):],
		"not base64":    "fk1.***",
		"too short":     "fk1.AAAA",
		"too long":      "fk1." + strings.Repeat("A", MaxForgeKeyBytes),
		"missing uid":   seal(noUID),
		"missing key":   seal(noKey),
		"nested fk1":    seal(nested),
		"missing exp":   seal(noExp),
		"plain api key": "sk-real",
	}
	wrong, err := SealForgeKey(other, forgeTestClaims(now.Add(time.Hour)))
	require.NoError(t, err)
	cases["wrong key"] = wrong

	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := UnwrapForgeKey(tok, [][]byte{key}, now, 120*time.Second)
			require.ErrorIs(t, err, ErrForgeKeyInvalid)
		})
	}
	_, err = UnwrapForgeKey(good, nil, now, 120*time.Second)
	require.ErrorIs(t, err, ErrForgeKeyInvalid, "没有密钥时一律无效")
}
