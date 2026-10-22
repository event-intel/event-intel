-- 000003_keycloak_roles.up.sql
-- Переход на OIDC через Keycloak. Добавляем:
-- 1) keycloak_sub в users (внешний идентификатор субъекта из JWT, sub claim)
-- 2) Таблицу ролей user_roles, синхронизируемую из JWT realm_access.roles
-- 3) Таблицу hidden_insights для модерации ленты (роль service_lawyer)

-- 1. users.keycloak_sub -------------------------------------------------------
-- password_hash делаем nullable: пользователи, созданные через Keycloak, не имеют локального пароля.
ALTER TABLE users
    ALTER COLUMN password_hash DROP NOT NULL;

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS keycloak_sub TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS users_keycloak_sub_unique_idx
    ON users (keycloak_sub)
    WHERE keycloak_sub IS NOT NULL;

-- 2. user_roles ---------------------------------------------------------------
CREATE TABLE IF NOT EXISTS user_roles (
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      TEXT NOT NULL CHECK (role IN ('admin', 'service_lawyer', 'user')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role)
);

CREATE INDEX IF NOT EXISTS user_roles_role_idx ON user_roles (role);

-- 3. hidden_insights ----------------------------------------------------------
-- Запись в этой таблице означает, что insight скрыт из общей ленты модератором
-- (ролью service_lawyer). Физически мы не удаляем строку, чтобы:
--   - сохранять историю модерации (кто, когда, по какой причине скрыл)
--   - иметь возможность восстановить
-- Скрытый инсайт не попадает в выдачу GET /companies/{id}/insights и не доступен
-- по GET /insights/{id} для обычных пользователей, но виден admin и service_lawyer.
CREATE TABLE IF NOT EXISTS hidden_insights (
    insight_id  UUID NOT NULL REFERENCES insights(id) ON DELETE CASCADE,
    hidden_by   UUID NOT NULL REFERENCES users(id),
    reason      TEXT NOT NULL CHECK (btrim(reason) <> ''),
    hidden_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (insight_id)
);

-- 4. company_memberships.created_by_admin ------------------------------------
-- Кто выдал доступ к компании (для аудита admin-действий).
ALTER TABLE company_memberships
    ADD COLUMN IF NOT EXISTS granted_by UUID REFERENCES users(id);
