-- 000003_keycloak_roles.up.sql
-- Роли Keycloak и функции модерации ленты.
CREATE TABLE IF NOT EXISTS user_roles (
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      TEXT NOT NULL CHECK (role IN ('admin', 'service_lawyer', 'user')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role)
);

CREATE INDEX IF NOT EXISTS user_roles_role_idx ON user_roles (role);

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

-- Кто выдал доступ к компании (для аудита admin-действий).
ALTER TABLE company_memberships
    ADD COLUMN IF NOT EXISTS granted_by UUID REFERENCES users(id);
