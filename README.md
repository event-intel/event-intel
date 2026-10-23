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

Авторизация в проекте сейчас является демонстрационной заглушкой, не production-системой. Для ленты и чата требуется ML `agent.AgentService`, доступный по `ML_GRPC_ADDR` (по умолчанию `host.docker.internal:50051`). Запустите PostgreSQL отдельно, примените миграции, затем поднимите основной API и auth-stub:

```sh
docker compose up -d app-db
migrate -path backend/migrations -database 'postgres://postgres:postgres@localhost:5432/event_intel?sslmode=disable' up
docker compose up --build -d company-seeder auth-stub api
```

Основной API слушает `:8080`, backend gRPC `company.CompanyService` для ML — `:50052`, auth-stub — `:8081`. Compose сначала импортирует корпоративные профили и связи из трёх CSV в PostgreSQL, затем auth-stub создаёт пять тестовых пользователей и назначает им `synthetic_u` компаний. SQLite хранит только demo-пользователей, bcrypt hashes и соответствие числовых stub IDs к `synthetic_u`. Middleware проверяет Bearer JWT тем же hardcoded secret, что и auth-stub.

Начальные аккаунты (пароль хранится в SQLite только в bcrypt-виде):

| Email | Пароль для demo | Компании |
| --- | --- | --- |
| `user1@test.com` | `pass1` | ИП Компания 1, ООО Компания 2 |
| `user2@test.com` | `pass2` | АО Компания 3 |
| `user3@test.com` | `pass3` | ИП Компания 4, ООО Компания 5 |
| `user4@test.com` | `pass4` | АО Компания 6, ИП Компания 7, ООО Компания 8 |
| `user5@test.com` | `pass5` | АО Компания 9 |

Backend обращается к ML по protobuf/gRPC для генерации персональной ленты, отправки сообщений, чтения истории чата и получения execution trace. ML может получать профили и граф связей компаний через `company.CompanyService` backend. Контракты находятся в `proto_from_repo/agent.proto` и `proto_from_repo/company.proto`.

Auth-stub покрыт двумя тестами: вход и JWT, а также доступ к назначенной компании и redirect.

### Миграции и локальные данные

`000001_users` создаёт демо-профили пользователей. `000002_insights_chat` создаёт профильные таблицы `companies` с primary key `synthetic_u`, `company_person_links`, `b2b_transactions`, memberships, инсайты и чаты, включая стабильный идентификатор инсайта из ML-контракта. Compose использует отдельные volumes `app-db-data-synthetic-u` и `auth-stub-data-csv`. `company-seeder` импортирует ограниченный начальный набор CSV и запускается до API/auth-stub; его можно повторно запустить вручную: `docker compose run --rm company-seeder`.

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

# user1@test.com связан с компанией U_67 из CSV.
curl -fsS -H "Authorization: Bearer $TOKEN" \
    'http://localhost:8080/api/v1/companies/U_67/insights?limit=20' | jq
```

Неверные credentials возвращают `401`, запрос `/companies/{id}` без JWT — `401`, company другого пользователя — `404`. В login response у компании свой числовой ID auth-stub; `GET /companies/{id}` возвращает redirect с `company_id=synthetic_u`, который используют лента и чат.

Пагинация использует непрозрачный `next_cursor`, который передаётся следующим запросом как `cursor`. Для ленты и истории чата backend преобразует курсор в `offset` gRPC-запроса; порядок элементов задаёт ML-сервис.

## Модель данных

- Пользователь имеет доступ к компаниям через `company_memberships`.
- Инсайт принадлежит одной компании, `ml_insight_id` сохраняет идентификатор ML, `sources` хранит массив источников, а `analysis` — структурированный ответ ML.
- `chat_threads` уникален для пары пользователь-инсайт. Историю сообщений хранит и возвращает ML-сервис; backend хранит thread и проверяет доступ пользователя.
- Публичного API создания инсайтов нет: записи создаются из ответа `GeneratePersonalizedFeed`.

```mermaid
erDiagram
    users {
        UUID id PK
        TEXT email UK
        TIMESTAMPTZ created_at
        TIMESTAMPTZ updated_at
    }
    companies {
        VARCHAR synthetic_u PK
        VARCHAR group_id
        VARCHAR main_okved_code
        NUMERIC revenue_company
        TIMESTAMPTZ created_at
    }
    company_memberships {
        UUID user_id PK, FK
        TEXT company_id PK, FK
        TIMESTAMPTZ created_at
    }
    insights {
        UUID id PK
        TEXT company_id FK
        TEXT ml_insight_id
        TEXT document_id
        TEXT title
        TEXT summary
        JSONB analysis
        JSONB sources
        TIMESTAMPTZ created_at
    }
    chat_threads {
        UUID id PK
        UUID user_id FK
        UUID insight_id FK
        TIMESTAMPTZ created_at
    }
    users ||--o{ company_memberships : "состоит"
    companies ||--o{ company_memberships : "предоставляет доступ"
    companies ||--o{ insights : "получает"
    users ||--o{ chat_threads : "владеет"
    insights ||--o{ chat_threads : "обсуждается в"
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
    participant ML as AgentService (gRPC)

    alt Просмотр ленты
        User->>API: GET /companies/{id}/insights
        API->>DB: Проверить доступ
        API->>ML: GeneratePersonalizedFeed(company, query, limit, offset)
        ML-->>API: BusinessInsight[]
        API->>DB: Сохранить инсайты и ML IDs
        API-->>User: Карточки и next_cursor
    else Открытие чата
        User->>API: POST /insights/{id}/chat
        API->>DB: Проверить доступ и получить или создать thread
        DB-->>API: Один thread для user + insight
        API-->>User: 200 или 201
    else Уточняющий вопрос
        User->>API: POST /chats/{id}/messages
        API->>DB: Проверить владельца и доступ
        API->>ML: SendChatMessage с ml_insight_id и document_id
        ML-->>API: Ответ ассистента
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
