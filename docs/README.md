# Architecture and contracts

Store architecture notes and HTTP/JSON API contracts in this directory.

## Реализованная аутентификация

Аутентификация делегирована Keycloak по OIDC. Frontend получает публичные endpoints через `GET /api/v1/auth/oidc`, проходит login flow в Keycloak и передаёт access token как `Authorization: Bearer <token>`. Backend проверяет подпись по JWKS, issuer, audience, срок действия и realm-роли; при запросе профиль пользователя и роли синхронизируются в PostgreSQL. `GET /api/v1/users/me` возвращает локальный профиль и роли.

Роли `admin`, `service_lawyer` и `user` задаются в `keycloak/realm-export.json` и проверяются backend-ом. `KEYCLOAK_URL` — адрес Keycloak, доступный backend-у; `KEYCLOAK_EXTERNAL_URL` — публичный issuer для OIDC-клиента и проверки `iss`. Проверки кода выполняются командами `go test ./...` и `go vet ./...`.