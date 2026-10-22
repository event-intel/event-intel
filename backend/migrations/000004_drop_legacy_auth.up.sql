-- 000004_drop_legacy_auth.up.sql
-- Удаление самописной аутентификации.
-- Сессии теперь хранятся в Keycloak, пароли — там же.
-- Локальная таблица users остаётся как профиль (имя, email, timestamps) + keycloak_sub.

DROP TABLE IF EXISTS sessions;

-- Удаляем колонку пароля из users: пароли больше не проверяются локально.
ALTER TABLE users DROP COLUMN IF EXISTS password_hash;
