package repository

import (
	"context"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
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
