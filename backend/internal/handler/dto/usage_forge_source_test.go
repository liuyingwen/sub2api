//go:build unit

package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageLogFromServiceAdminForgeSource(t *testing.T) {
	out := UsageLogFromServiceAdmin(&service.UsageLog{ID: 1, ForgeSource: &service.ForgeKeySource{UID: "alice@example.com", Dev: "dev-1", JTI: "jti-1"}})
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"forge_uid":"alice@example.com"`)
	require.Contains(t, string(raw), `"forge_dev":"dev-1"`)
	require.Contains(t, string(raw), `"forge_jti":"jti-1"`)

	plain, err := json.Marshal(UsageLogFromServiceAdmin(&service.UsageLog{ID: 2}))
	require.NoError(t, err)
	require.NotContains(t, string(plain), "forge_")

	user, err := json.Marshal(UsageLogFromService(&service.UsageLog{ID: 3, ForgeSource: &service.ForgeKeySource{UID: "alice@example.com"}}))
	require.NoError(t, err)
	require.NotContains(t, string(user), "forge_", "用户侧用量记录不暴露来源")
}
