DROP TABLE IF EXISTS hidden_insights;
DROP INDEX IF EXISTS user_roles_role_idx;
DROP TABLE IF EXISTS user_roles;

ALTER TABLE company_memberships DROP COLUMN IF EXISTS granted_by;
