//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// panicGitHubClient 一旦被调用就让测试失败：关闭在线更新后不得访问 GitHub。
type panicGitHubClient struct{ GitHubReleaseClient }

func TestOnlineUpdateDisabledByDefault(t *testing.T) {
	svc := ProvideUpdateService(nil, panicGitHubClient{}, BuildInfo{Version: "0.2.23-forge", BuildType: "release"}, &config.Config{})

	info, err := svc.CheckUpdate(context.Background(), true)
	require.NoError(t, err)
	require.True(t, info.OnlineUpdateDisabled)
	require.False(t, info.HasUpdate)
	require.Equal(t, "0.2.23-forge", info.CurrentVersion)
	require.Equal(t, "0.2.23-forge", info.LatestVersion)

	require.ErrorIs(t, svc.PerformUpdate(context.Background()), ErrOnlineUpdateDisabled)
	require.ErrorIs(t, svc.Rollback(), ErrOnlineUpdateDisabled)
	require.ErrorIs(t, svc.RollbackToVersion(context.Background(), "0.2.22"), ErrOnlineUpdateDisabled)
	versions, err := svc.ListRollbackVersions(context.Background())
	require.NoError(t, err)
	require.Empty(t, versions)
}

func TestOnlineUpdateCanBeReEnabled(t *testing.T) {
	cfg := &config.Config{}
	cfg.OnlineUpdate.Enabled = true
	svc := ProvideUpdateService(nil, nil, BuildInfo{Version: "1.0.0", BuildType: "release"}, cfg)
	require.False(t, svc.onlineUpdateDisabled)
}
