# Event-intel
## Цель и пользовательский сценарий
**Пользователи:** Сотрудники, влияющие на принятие решений и имеющие доступ к интернет-банку компании

**Задача:** создавать индивидуальную новостную ленту с событиями, влияющими на компанию, с которой (которыми) связан сотрудник.

**Демонстрационный сценарий:** войти тестовым пользователем через auth-stub → выбрать доступную компанию → открыть её ленту → задать вопрос по инсайту в чате.

## Границы MVP
**За рамками:**
- Проверка документов и юридических данных компании при регистрации выполняется внешним сервисом.
- Публикация и доступность новостей обеспечиваются внешними СМИ и агрегаторами.


TODO

## Требования и критерии приёмки
**Основные функциональные требования:**

| ID | Функциональное требование |
|---|---|
| FR-01 | Демонстрационный пользователь может получить доступ только к назначенным ему компаниям |
| FR-02 | Пользователь может иметь доступ к нескольким компаниям |
| FR-03 | В ленте пользователь видит новости, которые могут влиять на все связанные с ним компании |
| FR-04 | Система сохраняет источник, ссылку и время публикации |
| FR-05 | Для каждого события система показывает заголовок, краткое описание, дату, затронутые компании или темы и ссылки на источники |
| FR-06 | Пользователь может отметить событие как полезное |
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

Авторизация в проекте сейчас является демонстрационной заглушкой, не production-системой. Запустите PostgreSQL отдельно, примените миграции, затем поднимите основной API и auth-stub:

```sh
docker compose up -d app-db
migrate -path backend/migrations -database 'postgres://postgres:postgres@localhost:5432/event_intel?sslmode=disable' up
docker compose up --build -d api auth-stub
```

Основной API слушает `:8080`, auth-stub — `:8081`. Auth-stub использует SQLite (`AUTH_STUB_SQLITE_PATH`) и при запуске создаёт пять тестовых пользователей и компании; он также заполняет их UUID-связи и доступы в PostgreSQL для работы feed/chat. Middleware основного API проверяет Bearer JWT тем же hardcoded secret, что и auth-stub.

Начальные аккаунты (пароль хранится в SQLite только в bcrypt-виде):

| Email | Пароль для demo | Компании |
| --- | --- | --- |
| `user1@test.com` | `pass1` | ООО Ромашка, ИП Иванов |
| `user2@test.com` | `pass2` | АО Технологии |
| `user3@test.com` | `pass3` | ООО Север, ООО Вектор |
| `user4@test.com` | `pass4` | ИП Петров, ООО Орбита, АО Прогресс |
| `user5@test.com` | `pass5` | ООО Маяк |

`ANSWER_GENERATOR=stub` включает единственную доступную сейчас реализацию ответов в чате. Она всегда возвращает текст «Демонстрационный ответ: интеграция с ML пока не подключена» и не является аналитикой. Контракт сетевой ML-интеграции пока не реализован.

Auth-stub покрыт двумя тестами: вход и JWT, а также доступ к назначенной компании и redirect.

### Миграции и локальные данные

`000001_users` создаёт демонстрационные профили основного API. `000002_insights_chat` добавляет компании и членство пользователей, инсайты, личные чаты и сообщения. Compose использует новый volume `app-db-data-auth-stub` для чистой схемы.

При старте auth-stub автоматически создаёт demo-профили и их компании в PostgreSQL. Например, `user1@test.com` связан с UUID `aaaaaaaa-0000-0000-0000-000000000001` (ООО Ромашка).

После этого отдельная идемпотентная команда добавляет только явно помеченные демонстрационные инсайты. Она не запускается вместе с API:

```sh
cd backend
go run ./cmd/seeder -company-id aaaaaaaa-0000-0000-0000-000000000001
```

### Лента и чаты

Все endpoints основного API требуют Bearer JWT. Компании и memberships тестовых пользователей создаются auth-stub при старте.

```sh
# Пять аккаунтов: user1@test.com/pass1 ... user5@test.com/pass5.
LOGIN=$(curl -fsS -X POST 'http://localhost:8081/login' \
    -H 'Content-Type: application/json' \
    -d '{"email":"user1@test.com","password":"pass1"}')
TOKEN=$(printf '%s' "$LOGIN" | jq -r '.token')
printf '%s' "$LOGIN" | jq '{token_issued:(.token != null),companies}'

# Получить выбранную company и redirect для main service.
curl -fsS -H "Authorization: Bearer $TOKEN" 'http://localhost:8081/companies/1' | jq

# Проверить, что основной API принял JWT.
curl -fsS -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/v1/users/me' | jq

# user1@test.com связан с UUID company_id ниже.
cd backend && go run ./cmd/seeder -company-id aaaaaaaa-0000-0000-0000-000000000001 && cd ..
curl -fsS -H "Authorization: Bearer $TOKEN" \
    'http://localhost:8080/api/v1/companies/aaaaaaaa-0000-0000-0000-000000000001/insights?limit=20' | jq
```

Неверные credentials возвращают `401`, запрос `/companies/{id}` без JWT — `401`, company другого пользователя — `404`. Токен содержит UUID пользователя из PostgreSQL, а auth-stub выдаёт собственный числовой SQLite ID компании и сопоставляет его с UUID для `redirect_url`.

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
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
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
    participant Stub as Auth stub
    participant DB as PostgreSQL

    User->>Stub: POST /login (email/password)
    Stub-->>User: JWT + assigned companies

    User->>API: Запрос + Authorization: Bearer token
    API->>API: Проверить HS256 JWT и срок действия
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
