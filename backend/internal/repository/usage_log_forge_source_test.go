//go:build unit

package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageLogRepositoryGetForgeSources(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)

	mock.ExpectQuery(`(?s)FROM usage_log_forge_sources s\s+JOIN unnest\(\$1::text\[\], \$2::bigint\[\]\)`).
		WillReturnRows(sqlmock.NewRows([]string{"request_id", "api_key_id", "forge_uid", "forge_dev", "forge_jti"}).
			AddRow("req-1", int64(1), "alice@example.com", "dev-1", "jti-1"))

	got, err := repo.GetForgeSources(context.Background(), []service.UsageLog{
		{RequestID: "req-1", APIKeyID: 1},
		{RequestID: "req-2", APIKeyID: 1},
		{RequestID: "", APIKeyID: 1},
	})
	require.NoError(t, err)
	require.Equal(t, map[service.UsageLogRef]service.ForgeKeySource{
		{RequestID: "req-1", APIKeyID: 1}: {UID: "alice@example.com", Dev: "dev-1", JTI: "jti-1"},
	}, got)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageLogRepositoryGetForgeSourcesSkipsQueryWithoutRequestIDs(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := newUsageLogRepositoryWithSQL(nil, db)
	got, err := repo.GetForgeSources(context.Background(), []service.UsageLog{{RequestID: " ", APIKeyID: 1}})
	require.NoError(t, err)
	require.Empty(t, got)
	require.NoError(t, mock.ExpectationsWereMet())
}
