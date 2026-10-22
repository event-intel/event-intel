# Event-intel
## Цель и пользовательский сценарий
**Пользователи:** Сотрудники, влияющие на принятие решений и имеющие доступ к интернет-банку компании

**Задача:** создавать индивидуальную новостную ленту с событиями, влияющими на компанию, с которой (которыми) связан сотрудник.

**Один из основных сценариев:** зарегистрировать компанию → привязать аккаунт пользователя к компании → получить персональную ленту → открыть краткое описание и первоисточник → отметить полезность.

## Границы MVP
**За рамками:**
- Проверка документов и юридических данных компании при регистрации выполняется внешним сервисом.
- Публикация и доступность новостей обеспечиваются внешними СМИ и агрегаторами.


TODO

## Требования и критерии приёмки
**Основные функциональные требования:**

| ID | Функциональное требование |
|---|---|
| FR-01 | Компанию может регистрировать только пользователь, имеющий аккаунт в системе |
| FR-02 | Пользователь может иметь роли сотрудников в разных компаниях |
| FR-03 | В ленте пользователь видит новости, которые могут влиять на все связанные с ним компании |
| FR-04 | Система сохраняет источник, ссылку и время публикации |
| FR-05 | Для каждого события система показывает заголовок, краткое описание, дату, затронутые компании или темы и ссылки на источники |
| FR-06 | Пользователь может отметить событие как полезное или скрыть его |
| FR-07 | Если публикацию не удалось обработать, система сохраняет её для повторной обработки и не показывает неподтверждённое описание как готовое |

**Основные нефункциональные требования :**

TODO
## Архитектура
| Компонент | Ответственность |
|---|---|
| Сборщик | Получение публикаций, повторные попытки |
| Обработчик | Нормализация и объединение публикаций |
| AI-модуль | Краткое изложение, темы, извлечение сущностей, Подбор событий по профилю |
| API | Профили, лента, обратная связь |
| Хранилище и очередь | Данные, задания, статусы обработки |

**Минимальные сущности:**
- Source
- Article
- Event, UserProfile
- Feedback
  
Article — публикация; Event — событие, объединяющее публикации.

## Технологический стек

- **Язык:** Go.
- **HTTP API:** `chi`.
- **База данных:** PostgreSQL.
- **Доступ к БД:** `pgx`.
- **Миграции:** `golang-migrate`.
- **Архитектура:** модульный монолит с одним Go-модулем (`go.mod`).
- **Фоновые задачи:** отдельный worker в том же репозитории.

Код разделён на пакеты по областям ответственности: пользователи, источники новостей, публикации, события и лента.

## Локальный запуск API

Скопируйте `.env.example` в `.env`, запустите PostgreSQL и загрузите переменные окружения. При установленном CLI `golang-migrate` миграции запускаются отдельно, до старта API:

Compose-конфигурация Keycloak использует `start-dev` и демонстрационные учётные данные из realm export; это только локальный стенд, не используйте эти пароли и настройки в production.

```sh
cp .env.example .env
set -a; . ./.env; set +a
migrate -path backend/migrations -database "$DATABASE_URL" up
cd backend
go run ./cmd/server
```

Backend принимает access token Keycloak в заголовке `Authorization: Bearer`. `KEYCLOAK_URL` — адрес, доступный backend-у для запроса JWKS; `KEYCLOAK_EXTERNAL_URL` — публичный адрес realm-а, который должен совпадать с `iss` в токене. API слушает `HTTP_ADDR` (по умолчанию `:8080`).

`ANSWER_GENERATOR=stub` включает единственную доступную сейчас реализацию ответов в чате. Она всегда возвращает текст «Демонстрационный ответ: интеграция с ML пока не подключена» и не является аналитикой. Контракт сетевой ML-интеграции пока не реализован.

Auth unit-тесты запускаются командой `cd backend && go test ./internal/auth`. PostgreSQL integration test для синхронизации пользователя можно запустить на отдельной тестовой БД, указав `TEST_DATABASE_URL`: `cd backend && TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/event_intel_test?sslmode=disable' go test ./internal/auth -run TestPostgresRepositoryUpsertUserFromKeycloak`. Тест создаёт и удаляет собственную schema; не указывайте production database.

### Миграции и локальные данные

Миграция `000002_insights_chat` добавляет компании и членство пользователей, инсайты, личные чаты и сообщения. Управление компаниями и членством пока остаётся внешней зависимостью: production API не доверяет `user_id` из запроса и проверяет таблицу `company_memberships`, но публичных методов её заполнения в этом MVP нет.

Для локальной разработки компанию и доступ можно создать явно, используя UUID существующего пользователя:

```sql
INSERT INTO companies (id, name)
VALUES ('11111111-1111-1111-1111-111111111111', 'Локальная демонстрационная компания');

INSERT INTO company_memberships (user_id, company_id)
VALUES ('<USER_UUID>', '11111111-1111-1111-1111-111111111111');
```

После этого отдельная идемпотентная команда добавляет только явно помеченные демонстрационные инсайты. Она не запускается вместе с API:

```sh
cd backend
go run ./cmd/seeder -company-id 11111111-1111-1111-1111-111111111111
```

### Лента и чаты

За исключением OIDC-конфигурации, API требует access token Keycloak. Недоступные ресурсы и ресурсы другой компании/пользователя возвращаются как `404`.

#### Ручная проверка авторизации

1. Из корня проекта запустите стенд: `docker compose up --build -d`.
2. Примените миграции к локальной БД, если ещё не применяли: `migrate -path backend/migrations -database 'postgres://postgres:postgres@localhost:5432/event_intel?sslmode=disable' up`. API не запускает миграции автоматически.
3. Откройте [Keycloak Admin Console](http://localhost:8081/admin/). Данные администратора master realm заданы в `compose.yaml`: `admin` / `admin`. В переключателе realm выберите `event-intel`.
4. Пользователи для тестов заранее заданы в [realm-export.json](keycloak/realm-export.json). Логин и пароль совпадают:

| Логин | Роли |
| --- | --- |
| `user@event-intel` | `user` |
| `lawyer@event-intel` | `service_lawyer`, `user` |
| `admin@event-intel` | `admin`, `user` |

У demo-пользователей заранее заполнены обязательные `firstName` и `lastName`; без них политика User Profile Keycloak возвращает `invalid_grant: Account is not fully set up` при password grant.

5. Чтобы проверить вход в браузере, откройте [Keycloak Account Console](http://localhost:8081/realms/event-intel/account/) и войдите одним из тестовых пользователей. В Admin Console откройте `Users`, выберите пользователя и вкладку `Sessions`, чтобы посмотреть его активные сессии и завершить их.
6. Для проверки API возьмите access token командой ниже и вызовите `GET /api/v1/users/me`: без токена ожидается `401`, с валидным токеном — `200` с профилем и ролями. Для проверки role guard вызовите `GET /api/v1/feed/moderation/hidden`: обычному `user` ожидается `403`, `service_lawyer` и `admin` должны пройти аутентификацию и проверку роли.

Keycloak импортирует realm-файл при первом старте на пустой БД. Данные Keycloak хранятся в Docker volume, поэтому повторный `docker compose up` не переимпортирует изменённый файл автоматически.

```sh
# Получить публичные OIDC endpoints для frontend-клиента.
curl 'http://localhost:8080/api/v1/auth/oidc'

# Только для локальной проверки: получить access token через password grant.
# В production используйте стандартный OIDC Authorization Code flow.
TOKEN=$(curl -s -X POST 'http://localhost:8081/realms/event-intel/protocol/openid-connect/token' \
    -H 'Content-Type: application/x-www-form-urlencoded' \
    -d 'grant_type=password' \
    -d 'client_id=event-intel-api' \
    -d 'username=user@event-intel' \
    -d 'password=user@event-intel' | jq -r '.access_token')

# Текущий профиль и роли.
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/users/me'

# Лента: новые инсайты первыми; limit=20 по умолчанию, максимум 100.
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/companies/11111111-1111-1111-1111-111111111111/insights?limit=20'

# Полный инсайт, включая analysis и sources.
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/insights/<INSIGHT_UUID>'

# Получить или создать личный чат: 201 при создании, 200 при повторном вызове.
curl -X POST -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/insights/<INSIGHT_UUID>/chat'

# Отправить вопрос и атомарно сохранить вопрос и демонстрационный ответ.
curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"content":"Как это может повлиять на оборотный капитал?"}' \
  'http://localhost:8080/api/v1/chats/<CHAT_UUID>/messages'

# История чата.
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/chats/<CHAT_UUID>/messages?limit=50'
```

Пагинация использует непрозрачный `next_cursor`, который передаётся следующим запросом как `cursor`. Лента отсортирована по `published_at DESC, id DESC`. История сообщений выдаётся от старых к новым по `created_at ASC, id ASC`; курсор двигается вперёд, после последнего сообщения текущей страницы.

## Модель данных

- Пользователь имеет доступ к компаниям через `company_memberships`.
- Инсайт принадлежит одной компании, а `sources` хранит массив источников; `analysis` хранит структурированный объект.
- `chat_threads` уникален для пары пользователь-инсайт. Сообщения и чат доступны только владельцу при сохранённом доступе к компании инсайта.
- Публичного API создания инсайтов нет: записи предназначены для будущей ML-интеграции и локальной seed-команды.

```mermaid
erDiagram
    users {
        UUID id PK
        TEXT email UK
        TEXT keycloak_sub UK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    user_roles {
        UUID user_id PK, FK
        TEXT role PK
        TIMESTAMPTZ created_at
    }
    companies {
        UUID id PK
        TEXT name
        TIMESTAMPTZ created_at
    }
    company_memberships {
        UUID user_id PK, FK
        UUID company_id PK, FK
        TIMESTAMPTZ created_at
    }
    insights {
        UUID id PK
        UUID company_id FK
        TEXT title
        TEXT summary
        JSONB analysis
        JSONB sources
        TIMESTAMPTZ published_at
        TIMESTAMPTZ created_at
    }
    chat_threads {
        UUID id PK
        UUID user_id FK
        UUID insight_id FK
        TIMESTAMPTZ created_at
    }
    chat_messages {
        UUID id PK
        UUID thread_id FK
        TEXT role
        TEXT content
        TIMESTAMPTZ created_at
    }

    users ||--o{ user_roles : "имеет"
    users ||--o{ company_memberships : "состоит"
    companies ||--o{ company_memberships : "предоставляет доступ"
    companies ||--o{ insights : "получает"
    users ||--o{ chat_threads : "владеет"
    insights ||--o{ chat_threads : "обсуждается в"
    chat_threads ||--o{ chat_messages : "содержит"
```

## UML-схемы

### Аутентификация и доступ

```mermaid
sequenceDiagram
    actor User as Пользователь
    participant API as Go API
    participant KC as Keycloak
    participant DB as PostgreSQL

    User->>KC: OIDC login
    KC-->>User: Access token

    User->>API: Запрос + Authorization: Bearer token
    API->>KC: Загрузить JWKS (с кешированием)
    KC-->>API: Публичные ключи
    API->>API: Проверить подпись, issuer, audience, срок и роли
    API->>DB: Синхронизировать профиль и роли
    API->>DB: Проверить company_memberships
    alt Доступ есть
        API-->>User: Результат запроса
    else Нет сессии или доступа
        API-->>User: 401 или 404
    end
```

### Лента и личный чат

```mermaid
sequenceDiagram
    actor User as Пользователь
    participant API as Go API
    participant DB as PostgreSQL
    participant Stub as StubAnswerGenerator

    alt Просмотр ленты
        User->>API: GET /companies/{id}/insights
        API->>DB: Проверить доступ и получить инсайты по cursor
        DB-->>API: Карточки без analysis
        API-->>User: published_at DESC, id DESC
    else Открытие чата
        User->>API: POST /insights/{id}/chat
        API->>DB: Проверить доступ и получить или создать thread
        DB-->>API: Один thread для user + insight
        API-->>User: 200 или 201
    else Уточняющий вопрос
        User->>API: POST /chats/{id}/messages
        API->>DB: Проверить владельца, доступ и загрузить историю
        API->>Stub: Инсайт, история, новый вопрос
        Stub-->>API: Демонстрационный ответ
        API->>DB: Транзакция: user + assistant
        API-->>User: Пара сообщений, 201
    end
```

## API-контракты
## Локальный запуск
## Первый спринт: задачи и ответственные
- *Разработка компонента сборщика и обработчика новостей из источников бизнес-событий* keyra88 & 20moonlight01 (+ реализация VladimirHeizenberg ?) 
- *Разработка и реализация AI модели, для рекомендательных систем* : keyra88 & 20moonlight01
- *Тестирование модели, генерация тестировочных данных и предложения по оптимизации* : VladimirHeizenberg & YanaBg по согласованию
- *Реализация API компонента* : согласование с документацией, предоставленном разработчиками keyra88 & 20moonlight01 , реализация : VladimirHeizenberg & YanaBg по согласованию
- *Реализация хранилища и очереди для ленты событий* : VladimirHeizenberg & YanaBg по согласованию
- *Тестирование API модулей и ленты событи* : keyra88 & 20moonlight01
- *Нагрузочное тестирование хранилища, интеграционные тесты* : по согласованию

## Открытые вопросы: ответственный и срок решения
Добавляйте свои варианты
