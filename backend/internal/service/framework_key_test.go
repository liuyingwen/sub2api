//go:build unit

package service

import (
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFrameworkKeyRoundTrip(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	credential, err := EncryptFrameworkKey(&priv.PublicKey, "sk-real-key")
	require.NoError(t, err)
	require.True(t, IsFrameworkKey(credential))
	require.LessOrEqual(t, len(credential), MaxFrameworkKeyBytes)

	key, err := DecryptFrameworkKey(priv, credential)
	require.NoError(t, err)
	require.Equal(t, "sk-real-key", key)
}

func TestDecryptFrameworkKeyRejectsInvalid(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	good, err := EncryptFrameworkKey(&priv.PublicKey, "sk-real-key")
	require.NoError(t, err)
	nested, err := EncryptFrameworkKey(&priv.PublicKey, "fk1.abc")
	require.NoError(t, err)
	blank, err := EncryptFrameworkKey(&priv.PublicKey, "  ")
	require.NoError(t, err)

	cases := map[string]struct {
		priv       *rsa.PrivateKey
		credential string
	}{
		"no private key":   {nil, good},
		"wrong key pair":   {other, good},
		"plain key":        {priv, "sk-real-key"},
		"not base64":       {priv, "fk1.***"},
		"garbage payload":  {priv, "fk1.AAAA"},
		"tampered":         {priv, good[:len(good)-2] + "AA"},
		"too long":         {priv, "fk1." + strings.Repeat("A", MaxFrameworkKeyBytes)},
		"nested framework": {priv, nested},
		"blank plaintext":  {priv, blank},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := DecryptFrameworkKey(tc.priv, tc.credential)
			require.ErrorIs(t, err, ErrFrameworkKeyInvalid)
		})
	}
}
