-- 框架标识改为全局 RSA 密钥对（framework_auth.private_key）+ fk1. 加密 Key，分组不再保存密钥。
ALTER TABLE groups
    DROP COLUMN IF EXISTS framework_tag_secret;
