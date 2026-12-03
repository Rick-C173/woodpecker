-- 对话模型选择（一期）：模型服务归属用户
-- owner_user_id IS NULL = 管理员全局服务；非空 = 用户私有服务（仅 purpose=chat，服务层强制）。
ALTER TABLE model_services
    ADD COLUMN owner_user_id BIGINT REFERENCES users(id) ON DELETE CASCADE;

CREATE INDEX idx_model_services_owner ON model_services(owner_user_id);
