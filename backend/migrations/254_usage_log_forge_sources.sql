-- dev-forge 短期 Key（fk1.）请求的来源：哪个 Hub 账号、哪台设备、哪把短期 Key。
-- 与 usage_logs 以 (request_id, api_key_id) 关联（usage_logs 上同一对唯一）。
-- 单独建表，避免改动 usage_logs 的批量写入列；只有 fk1. 请求才写入。
CREATE TABLE IF NOT EXISTS usage_log_forge_sources (
    request_id VARCHAR(64) NOT NULL,
    api_key_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    forge_uid VARCHAR(255) NOT NULL DEFAULT '',
    forge_dev VARCHAR(64) NOT NULL DEFAULT '',
    forge_jti VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (request_id, api_key_id)
);

CREATE INDEX IF NOT EXISTS idx_usage_log_forge_sources_jti ON usage_log_forge_sources (forge_jti);
CREATE INDEX IF NOT EXISTS idx_usage_log_forge_sources_dev ON usage_log_forge_sources (forge_dev);
CREATE INDEX IF NOT EXISTS idx_usage_log_forge_sources_created_at ON usage_log_forge_sources (created_at);

COMMENT ON TABLE usage_log_forge_sources IS
    'Source of usage from dev-forge short-lived keys (fk1.); join usage_logs on (request_id, api_key_id)';
