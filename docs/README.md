# Architecture and contracts

Store architecture notes and HTTP/JSON API contracts in this directory.

## Демонстрационная авторизация

Авторизация реализована как локальная заглушка Alpha Business, не предназначенная для production. Отдельный Go-сервис на `:8081` хранит пять заранее созданных аккаунтов и компании в SQLite через GORM; пароли хранятся в виде bcrypt-хешей. `POST /login` выдаёт HS256 JWT с `user_id` и `email`. Основной API принимает этот JWT в `Authorization: Bearer <token>`; общий секрет заглушки намеренно задан в коде только для демонстрации.

JWT middleware находится в `backend/internal/auth`, общие fixtures — в `backend/internal/demodata`, SQLite handlers — в `backend/internal/authstub`. В `authstub` оставлены два теста на login/JWT и защищённый company redirect. Все тесты: `cd backend && go test ./...`.