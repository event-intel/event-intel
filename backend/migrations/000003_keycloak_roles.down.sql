-- 000003_keycloak_roles.down.sql

DROP INDEX IF EXISTS users_keycloak_sub_unique_idx;
ALTER TABLE users DROP COLUMN IF EXISTS keycloak_sub;
ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;

DROP TABLE IF EXISTS hidden_insights;
DROP INDEX IF EXISTS user_roles_role_idx;
DROP TABLE IF EXISTS user_roles;

ALTER TABLE company_memberships DROP COLUMN IF EXISTS granted_by;
