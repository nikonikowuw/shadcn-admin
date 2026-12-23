-- +goose Up
-- 所有授权相关写入与版本变更在同一事务提交，包含初始化及外键级联。
-- +goose StatementBegin
CREATE FUNCTION bump_authz_cache_version() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE authz_cache_state SET version = version + 1 WHERE singleton_id;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

-- 版本行延迟至提交时加锁，避免与业务行形成相反的锁顺序。
CREATE CONSTRAINT TRIGGER roles_authz_version AFTER INSERT OR UPDATE OR DELETE ON roles
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bump_authz_cache_version();
CREATE CONSTRAINT TRIGGER permissions_authz_version AFTER INSERT OR UPDATE OR DELETE ON permissions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bump_authz_cache_version();
CREATE CONSTRAINT TRIGGER user_roles_authz_version AFTER INSERT OR UPDATE OR DELETE ON user_roles
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bump_authz_cache_version();
CREATE CONSTRAINT TRIGGER role_permissions_authz_version AFTER INSERT OR UPDATE OR DELETE ON role_permissions
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bump_authz_cache_version();
CREATE CONSTRAINT TRIGGER users_authz_version AFTER INSERT OR DELETE ON users
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION bump_authz_cache_version();
CREATE CONSTRAINT TRIGGER user_status_authz_version AFTER UPDATE OF status ON users
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION bump_authz_cache_version();

-- TRUNCATE 不触发行级触发器，也需要在同一事务更新版本。
CREATE TRIGGER roles_authz_truncate AFTER TRUNCATE ON roles
    FOR EACH STATEMENT EXECUTE FUNCTION bump_authz_cache_version();
CREATE TRIGGER permissions_authz_truncate AFTER TRUNCATE ON permissions
    FOR EACH STATEMENT EXECUTE FUNCTION bump_authz_cache_version();
CREATE TRIGGER user_roles_authz_truncate AFTER TRUNCATE ON user_roles
    FOR EACH STATEMENT EXECUTE FUNCTION bump_authz_cache_version();
CREATE TRIGGER role_permissions_authz_truncate AFTER TRUNCATE ON role_permissions
    FOR EACH STATEMENT EXECUTE FUNCTION bump_authz_cache_version();
CREATE TRIGGER users_authz_truncate AFTER TRUNCATE ON users
    FOR EACH STATEMENT EXECUTE FUNCTION bump_authz_cache_version();

-- 调用者先更新并锁住用户行，使禁用/管理端重置和凭据吊销同一事务提交。
-- +goose StatementBegin
CREATE FUNCTION revoke_account_credentials(target_user_id uuid, revoke_api_keys boolean) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE refresh_tokens SET revoked_at = NOW()
    WHERE user_id = target_user_id AND revoked_at IS NULL;

    IF revoke_api_keys THEN
        UPDATE api_keys SET revoked_at = NOW(), updated_at = NOW()
        WHERE user_id = target_user_id AND revoked_at IS NULL;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION revoke_account_credentials(uuid, boolean);
DROP TRIGGER users_authz_truncate ON users;
DROP TRIGGER role_permissions_authz_truncate ON role_permissions;
DROP TRIGGER user_roles_authz_truncate ON user_roles;
DROP TRIGGER permissions_authz_truncate ON permissions;
DROP TRIGGER roles_authz_truncate ON roles;
DROP TRIGGER user_status_authz_version ON users;
DROP TRIGGER users_authz_version ON users;
DROP TRIGGER role_permissions_authz_version ON role_permissions;
DROP TRIGGER user_roles_authz_version ON user_roles;
DROP TRIGGER permissions_authz_version ON permissions;
DROP TRIGGER roles_authz_version ON roles;
DROP FUNCTION bump_authz_cache_version();
