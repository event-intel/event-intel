# Контракты сервисов Event-Intel

Документ фиксирует фактически зарегистрированные HTTP- и gRPC-контракты прототипа. Публичный пользовательский поток проходит через Go backend; HTTP API ML предназначен для внутренней диагностики и запуска ETL.

## Границы сервисов

```mermaid
flowchart LR
    UI[Frontend :3000] -->|login| Auth[Auth stub :8081]
    UI -->|Bearer JWT| API[Go backend :8080]
    API -->|AgentService| ML[ML gRPC :50052]
    ML -->|CompanyService| APIgRPC[Backend gRPC :50051]
    API --> DB[(PostgreSQL + pgvector)]
    ML --> DB
    Worker[ML news worker] --> DB
```

- `auth-stub` выдаёт демонстрационный JWT и список назначенных компаний.
- Backend проверяет JWT и доступ пользователя к компании, хранит инсайты и историю чатов.
- ML получает профиль и граф связей компании, ищет документы, ранжирует их и генерирует ответы.
- В локальном Compose backend и ML используют одну PostgreSQL, хотя доменные таблицы разделены миграциями.

## Backend HTTP API

Адрес: `http://localhost:8080`. Все маршруты `/api/v1/*` требуют `Authorization: Bearer <token>`. `GET /health` публичен.

| Метод и путь | Назначение |
|---|---|
| `GET /health` | Проверка процесса backend. Не проверяет доступность PostgreSQL, ML или LLM. |
| `GET /api/v1/users/me` | `id` и `email` из JWT. |
| `GET /api/v1/companies/{id}` | Профиль компании; `{id}` — `synthetic_u`. Без membership возвращается `404`. |
| `GET /api/v1/companies/{id}/related?limit=15` | Компании группы, связи через физлиц и B2B-контрагенты. |
| `GET /api/v1/companies/{company_id}/insights?q=&cursor=&limit=20` | Персональная лента. `limit`: 1–100, `cursor` непрозрачный. |
| `GET /api/v1/companies/{company_id}/insights?cached=true` | Только сохранённая лента, без обращения к ML. |
| `GET /api/v1/insights/{insight_id}` | Полная карточка сохранённого инсайта. |
| `POST /api/v1/insights/{insight_id}/chat` | Получить или создать чат пользователя по инсайту. |
| `GET /api/v1/chats/{chat_id}/messages?cursor=&limit=50` | История сообщений из PostgreSQL. |
| `POST /api/v1/chats/{chat_id}/messages` | Отправить `{"content":"..."}` и получить сохранённую пару сообщений. |
| `POST /api/v1/chats/{chat_id}/messages/stream` | SSE-вариант: события `delta`, `done`, `error`. Текущий frontend его не использует. |

Краткая карточка ленты содержит `id`, `company_id`, `title`, `summary`, `is_official_alfa`. Полная карточка дополнительно содержит факты события, объяснение релевантности, риски, возможности, позицию банка, действия, продукты, источники, признаки ранжирования и технические метаданные.

### Лента и cache

1. Frontend сначала запрашивает `cached=true`, чтобы быстро показать сохранённые карточки.
2. Затем обычный запрос инициирует актуализацию через ML.
3. Backend сохраняет инсайты и позиции выдачи в `insights` и `personalized_insight_cache`.
4. При ошибке или пустом ответе ML backend возвращает сохранённую выдачу, если она есть.

Cache разделён по компании, пользователю и хэшу поискового запроса. TTL в текущей реализации отсутствует.

### Чат

Один thread создаётся на пару `(user_id, insight_id)`. Backend хранит историю, передаёт ML сам инсайт и последние восемь сообщений, затем сохраняет вопрос и ответ. Лимит применяется к строкам `user` и `assistant` вместе. Публичного API списка всех чатов и API пользовательской оценки инсайта пока нет.

## Auth Stub HTTP API

Адрес: `http://localhost:8081`.

| Метод и путь | Авторизация | Назначение |
|---|---|---|
| `POST /login` | Нет | Принимает `email` и `password`, возвращает JWT и назначенные компании. |
| `GET /companies/{id}` | Bearer JWT | Преобразует числовой demo ID в backend `synthetic_u` и возвращает `redirect_url`. |

Это локальная заглушка, а не production-аутентификация. При старте она создаёт пять демонстрационных пользователей, memberships в PostgreSQL и локальные записи в SQLite. JWT действует 24 часа. Redirect URL содержит токен в query string, что допустимо только для демонстрационного окружения.

## Backend → ML: AgentService

Адрес в Compose: `ml:50052`. Источник контракта: [`agent.proto`](agent.proto).

### `GeneratePersonalizedFeed`

```text
PersonalizedFeedRequest {
  company_id, user_query, top_n, offset
}
```

Ответ содержит профильную информацию, `BusinessInsight[]`, идентификаторы traces и время выполнения. `BusinessInsight` включает факты, интерпретацию для компании, риски, возможности, позицию банка, действия, продуктовые предложения, источники и признаки ранжирования.

### `SendChatMessage`

```text
ChatQueryRequest {
  company_id, insight_id, message, document_id, insight, history[]
}
```

Backend передаёт сохранённый инсайт и недавнюю историю. ML возвращает ответ ассистента и представление диалога; источником истины для истории остаётся PostgreSQL backend.

### `GetExecutionTrace`

Принимает `trace_id` и возвращает одну запись `agent_execution_traces`: компанию, номер шага, роль, модель, JSON входа/выхода, оценку токенов и длительность. Trace в прототипе соответствует генерации одного инсайта, а не полной трассе каждого внутреннего этапа поиска.

## ML → Backend: CompanyService

Адрес в Compose: `backend:50051`. Источник контракта: [`company.proto`](company.proto). Используется стандартный protobuf wire format.

### `GetCompanyProfile`

По `synthetic_u` возвращает ОКВЭД, выручку, регион, признаки банковских продуктов, ВЭД и до десяти основных контрагентов.

### `GetRelatedCompanies`

По `synthetic_u` и `max_counterparties` возвращает:

- компании той же группы;
- компании, связанные через физических лиц;
- B2B-контрагентов с объёмом и числом операций;
- объединённый список связанных ID.

## Внутренний HTTP API ML

Адрес: `http://localhost:8000`. В прототипе эти методы не имеют собственной авторизации и не должны публиковаться наружу.

| Метод и путь | Назначение |
|---|---|
| `GET /health` | Состояние процесса и конфигурации; не readiness-probe зависимостей. |
| `POST /api/ml/etl/sync` | Полный синхронный проход RSS и локальной аналитики. |
| `POST /api/ml/etl/load_analytics?analytics_dir=...` | Загрузка поддерживаемых файлов каталога. |
| `POST /api/ml/etl/parse_documents?path=...&source_type=...` | Загрузка файла или каталога на сервере. |
| `POST /api/ml/feed/personalized` | Прямой запуск персонализации по `company_id`, `query`, `top_n`, `offset`. |
| `POST /api/ml/chat/query` | Прямой unary-ответ по `company_id`, `insight_id`, `message`. |
| `POST /api/ml/chat/stream` | Внутренний SSE chat endpoint для backend. |
| `GET /api/ml/traces/{trace_id}` | Получение одной trace-записи. |

FastAPI также публикует `/docs`, `/redoc` и `/openapi.json`.

## Основной сценарий

```mermaid
sequenceDiagram
    actor User as Пользователь
    participant UI as Frontend
    participant Auth as Auth stub
    participant API as Backend
    participant ML as ML AgentService
    participant DB as PostgreSQL

    User->>UI: Email и пароль
    UI->>Auth: POST /login
    Auth-->>UI: JWT и компании
    UI->>Auth: GET /companies/{demo_id}
    Auth-->>UI: synthetic_u
    UI->>API: GET cached insights + JWT
    API->>DB: Прочитать сохранённую выдачу
    API-->>UI: Карточки, если есть
    UI->>API: GET insights + JWT
    API->>ML: GeneratePersonalizedFeed
    ML->>API: GetCompanyProfile / GetRelatedCompanies
    ML->>DB: Поиск и ранжирование документов
    ML-->>API: BusinessInsight[]
    API->>DB: Сохранить выдачу
    API-->>UI: Актуальные карточки
```

## Ограничения прототипа

- Auth stub, hardcoded JWT secret и открытый ML HTTP API предназначены только для локальной демонстрации.
- Health endpoints проверяют процесс, но не все внешние зависимости.
- Backend хранит cache в PostgreSQL без TTL.
- Пользовательская оценка инсайтов присутствует в модели данных, но endpoint и UI ещё не реализованы.
- Источники и выводы LLM типизированы, но не проходят отдельную автоматическую fact-check проверку.
