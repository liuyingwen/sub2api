package repository

import (
	"context"
	"fmt"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"go.uber.org/zap"
)

// recordForgeSource 为经 fk1. 认证的请求写入来源（usage_log_forge_sources），
// 与 usage_logs 以 (request_id, api_key_id) 关联。尽力而为：失败只记日志，不影响计费。
func (r *usageLogRepository) recordForgeSource(ctx context.Context, log *service.UsageLog) {
	src := service.ForgeKeySourceFromContext(ctx)
	if src == nil || log == nil || r == nil {
		return
	}
	requestID := strings.TrimSpace(log.RequestID)
	if requestID == "" {
		return
	}
	var exec sqlExecutor = r.sql
	if tx := dbent.TxFromContext(ctx); tx != nil {
		exec = tx.Client()
	}
	if exec == nil {
		return
	}
	const query = `
		INSERT INTO usage_log_forge_sources (request_id, api_key_id, user_id, forge_uid, forge_dev, forge_jti, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (request_id, api_key_id) DO NOTHING`
	if _, err := exec.ExecContext(ctx, query, requestID, log.APIKeyID, log.UserID,
		truncateForgeField(src.UID, 255), truncateForgeField(src.Dev, 64), truncateForgeField(src.JTI, 64)); err != nil {
		logger.L().Warn("usage_log.forge_source_insert_failed",
			zap.String("request_id", requestID), zap.Int64("api_key_id", log.APIKeyID), zap.Error(err))
	}
}

func truncateForgeField(v string, max int) string {
	v = strings.TrimSpace(v)
	if len(v) > max {
		return v[:max]
	}
	return v
}

// GetForgeSources 按 (request_id, api_key_id) 批量读取 dev-forge 来源，供管理端用量列表展示。
func (r *usageLogRepository) GetForgeSources(ctx context.Context, logs []service.UsageLog) (map[service.UsageLogRef]service.ForgeKeySource, error) {
	out := make(map[service.UsageLogRef]service.ForgeKeySource)
	if r == nil || r.sql == nil || len(logs) == 0 {
		return out, nil
	}
	requestIDs := make([]string, 0, len(logs))
	apiKeyIDs := make([]int64, 0, len(logs))
	for i := range logs {
		if id := strings.TrimSpace(logs[i].RequestID); id != "" {
			requestIDs = append(requestIDs, id)
			apiKeyIDs = append(apiKeyIDs, logs[i].APIKeyID)
		}
	}
	if len(requestIDs) == 0 {
		return out, nil
	}
	rows, err := r.sql.QueryContext(ctx, `
		SELECT s.request_id, s.api_key_id, s.forge_uid, s.forge_dev, s.forge_jti
		FROM usage_log_forge_sources s
		JOIN unnest($1::text[], $2::bigint[]) AS k(request_id, api_key_id)
		  ON s.request_id = k.request_id AND s.api_key_id = k.api_key_id`,
		pq.Array(requestIDs), pq.Array(apiKeyIDs))
	if err != nil {
		return nil, fmt.Errorf("query usage log forge sources: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var ref service.UsageLogRef
		var src service.ForgeKeySource
		if err := rows.Scan(&ref.RequestID, &ref.APIKeyID, &src.UID, &src.Dev, &src.JTI); err != nil {
			return nil, fmt.Errorf("scan usage log forge source: %w", err)
		}
		out[ref] = src
	}
	return out, rows.Err()
}
