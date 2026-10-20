# Architecture and contracts

Store architecture notes and HTTP/JSON API contracts in this directory.

## Реализованная аутентификация

Добавлены регистрация и вход (`POST /api/v1/auth/register`, `POST /api/v1/auth/login`), выход (`POST /api/v1/auth/logout`) и получение текущего пользователя (`GET /api/v1/users/me`). Пользователи и серверные сессии хранятся в PostgreSQL; пароль защищён Argon2id, токен сессии передаётся в HttpOnly cookie, в базе хранится только его SHA-256-хеш. Для таблиц users и sessions подготовлены отдельные up/down SQL-миграции, запускаемые через golang-migrate, не при старте API.

Использованные инструменты и технологии: Go, chi для HTTP-маршрутизации, pgx для доступа к PostgreSQL, golang-migrate для миграций и `golang.org/x/crypto/argon2` для хеширования паролей. Проверки кода выполняются командами `go test ./...` и `go vet ./...`.