//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type forgeSourceUsageRepo struct {
	UsageLogRepository
	sources map[UsageLogRef]ForgeKeySource
}

func (r *forgeSourceUsageRepo) GetForgeSources(context.Context, []UsageLog) (map[UsageLogRef]ForgeKeySource, error) {
	return r.sources, nil
}

func TestAttachForgeSources(t *testing.T) {
	svc := &UsageService{usageRepo: &forgeSourceUsageRepo{sources: map[UsageLogRef]ForgeKeySource{
		{RequestID: "req-1", APIKeyID: 1}: {UID: "alice@example.com", Dev: "dev-1", JTI: "jti-1"},
	}}}
	logs := []UsageLog{{RequestID: "req-1", APIKeyID: 1}, {RequestID: "req-1", APIKeyID: 2}, {RequestID: "req-3", APIKeyID: 1}}
	svc.AttachForgeSources(context.Background(), logs)
	require.NotNil(t, logs[0].ForgeSource)
	require.Equal(t, "dev-1", logs[0].ForgeSource.Dev)
	require.Nil(t, logs[1].ForgeSource, "api_key_id 不同不能串")
	require.Nil(t, logs[2].ForgeSource)
}

func TestAttachForgeSourcesWithoutReader(t *testing.T) {
	svc := &UsageService{}
	logs := []UsageLog{{RequestID: "req-1", APIKeyID: 1}}
	svc.AttachForgeSources(context.Background(), logs)
	require.Nil(t, logs[0].ForgeSource)
}
