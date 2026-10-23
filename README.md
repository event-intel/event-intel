# Event-Intel: Интеллектуальная новостная аналитика для крупного и среднего бизнеса

Разработано для хакатона **«Альфа Будущее» (Альфа-Банк / Changellenge, 2026)**  
Кейс: **«Новостная аналитика для принятия бизнес-решений»**

**Демонстрационный сценарий:** войти тестовым пользователем через auth-stub → выбрать доступную компанию → открыть её ленту → задать вопрос по инсайту в чате.
---

## 1. Назначение решения и бизнес-контекст

Руководители крупного бизнеса (выручка свыше 15 млрд рублей: CEO, CFO, казначейство, собственники) ежедневно принимают стратегические решения в условиях информационного шума. В отличие от массового сегмента, им не нужен простой пересказ новостной ленты — критически важно понимать **прямое влияние конкретного события на их бизнес, контрагентов, финансовые потоки и цепочки поставок**.

**Event-Intel** — сервис корпоративного интернет-банка «Альфа-Бизнес», который объединяет:
1. Поток внешних деловых новостей и регуляторных изменений.
2. Экспертные материалы Центра макроэкономических исследований Альфа-Банка (9 базовых отчетов по ДКП, ставкам, инфляции, рынкам сырья).
3. Профиль компании (ОКВЭД, масштаб бизнеса, открытые банковские продукты: кредиты, факторинг, лизинг, ВЭД, депозиты, гарантии).
4. Граф связей: группа компаний (`GROUP_ID`), связанные физлица (`SYNTHETIC_F`) и сеть взаиморасчетов (`B2B_TRANSACTIONS`).

### Разница в качестве интерпретации (Пример из требований кейса)
* **Недостаточная интерпретация (обычный пересказ):**  
  *«11 сентября 2026 года совет директоров Банка России принял решение сохранить ключевую ставку на уровне 14% годовых...»*
* **Качественная персонализированная интерпретация Event-Intel:**  
  *«Для вашего бизнеса с выручкой 18.5 млрд руб. и активным кредитным портфелем сохранение ставки 14% означает приостановку цикла удешевления заемных средств. Процентная нагрузка не снизится. Экспертиза Альфа-Банка рекомендует оптимизировать оборотный капитал через факторинг без регресса и хеджирование процентных рисков.»*

| ID | Функциональное требование |
|---|---|
| FR-01 | Демонстрационный пользователь может получить доступ только к назначенным ему компаниям |
| FR-02 | Пользователь может иметь доступ к нескольким компаниям |
| FR-03 | В ленте пользователь видит новости, которые могут влиять на все связанные с ним компании |
| FR-04 | Система сохраняет источник, ссылку и время публикации |
| FR-05 | Для каждого события система показывает заголовок, краткое описание, дату, затронутые компании или темы и ссылки на источники |
| FR-06 | Пользователь может отметить событие как полезное |
| FR-07 | Если публикацию не удалось обработать, система сохраняет её для повторной обработки и не показывает неподтверждённое описание как готовое |
---

## 2. Архитектура системы

Решение спроектировано как модульная микросервисная архитектура с четким разделением Core-банкинга и ML-контейнера:

```mermaid
flowchart TD
    subgraph UI ["Клиентский уровень (Web / Интернет-банк)"]
        User["ЛПР / Руководитель бизнеса"]
        FeedUI["Персональная лента инсайтов"]
        ChatUI["Интерактивный AI-диалог"]
    end

    subgraph CoreBackend ["Core Bank Backend (Go / Chi / pgx)"]
        API["HTTP API Gateway (:8080)"]
        AuthService["Аутентификация (Argon2id + Sessions)"]
        CompanyService["Профили компаний и связи"]
        FeedService["Сервис ленты и обратной связи"]
        MLClient["Интеграционный ML Client"]
    end

    subgraph MLContainer ["ML & Analytics Container (Python 3.12 / :8000)"]
        ETLWorker["ETL Background Worker"]
        NewsFetcher["Multi-Source News Fetcher (RSS / Webhook)"]
        AlfaParser["Alfa Magazine & Macro Research Parser"]
        Cleaner["Препроцессор, дедупликатор и чанкер"]
        LLMService["LLM Metadata Extractor (Разрешенные LLM)"]
        Embedder["Dense Embedder (1536 dim)"]
        
        subgraph Pipeline ["ML Personalization Engine"]
            HybridSearch["Hybrid Search Engine\n(Dense + OKVED + Graph + BM25)"]
            Reranker["Feature Engineering Ranker\n(7 корпоративных признаков)"]
            subgraph Agent ["Многошаговый AI-Агент"]
                Planner["1. Планирование (Planning)"]
                ToolExecutor["2. Инструменты (Tools: граф, банк, профиль)"]
                ContextTracker["3. Контекст (Context Tracking)"]
                Verifier["4. Самопроверка и адаптация (Self-Verification)"]
            end
        end
    end

    subgraph Database ["PostgreSQL 16 + pgvector"]
        subgraph BackendDB ["Backend Tables"]
            T_Comp["companies"]
            T_Links["company_person_links"]
            T_B2B["b2b_transactions"]
        end
        subgraph MLDB ["ML Tables"]
            T_Docs["documents (Единая база знаний)"]
            T_Insights["personalized_insights"]
            T_Traces["agent_execution_traces"]
        end
    end

    User --> FeedUI & ChatUI
    FeedUI & ChatUI --> API
    API --> AuthService & CompanyService & FeedService
    FeedService --> MLClient
    MLClient -->|HTTP / REST| HybridSearch & Agent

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
    NewsFetcher & AlfaParser --> Cleaner --> LLMService --> Embedder --> ETLWorker
    ETLWorker --> T_Docs

    HybridSearch --> T_Docs
    HybridSearch --> Reranker --> Agent
    Agent --> T_Insights & T_Traces
    CompanyService --> T_Comp & T_Links
```

---

## 3. Схема базы данных и разделение ответственности сервисов

### 3.1. Core Backend Storage (`backend/migrations/`)
Данные о юридических лицах, структуре групп компаний и финансовых взаиморасчетах хранятся и управляются на стороне Core Go Backend:
- `000001_auth.up.sql`: пользователи интернет-банка и серверные сессии (`users`, `sessions`).
- `000002_companies.up.sql`:
  - `companies`: профили компаний из `df_Uid_data_hack.csv` (ОКВЭД, выручка, банковские продукты, статус ВЭД/ФТС, география).
  - `company_person_links`: физические лица (`SYNTHETIC_F`) и связанные организации из `df_Fid_Uid_link_hack.csv`.
  - `b2b_transactions`: объемы платежей и частота транзакций (`PAY_AMT`, `PAY_CNT`) из `df_Uid_payment_hack.csv`.
  - **gRPC API (:50051):** бэкенд предоставляет высокоскоростной gRPC-сервис `CompanyService` ([`docs/company.proto`](docs/company.proto)), через который ML-пайплайн запрашивает профиль компании и граф связанных лиц на старте гибридного поиска.

### 3.2. ML Knowledge & Vector Storage (`ml/migrations/`)
ML-сервис хранит векторные представления и унифицированные знания в **единой таблице `documents`**:
1. `000001_ml_init.up.sql` / `.down.sql`:
   - Активация расширений: `uuid-ossp`, `pg_trgm`, `vector`.
   - `documents`: **единая лаконичная таблица базы знаний**. Любые документы любого расширения (`.html`, `.pdf`, `.txt`) нормализуются с помощью LLM к единому контракту: канонический заголовок, фактологическое саммари, тип макро-события (`analytics_type`), коды ОКВЭД 2, сущности компаний/валют/стран ВЭД, точные числовые макро-индикаторы (`macro_indicators` JSONB), экспертная позиция Альфа-Банка (`bank_official_stance`), матрица банковских продуктов (`recommended_banking_products`), оценка срочности и тональности, семантический вектор `vector(1536)` и полнотекстовый морфологический индекс `tsvector`.
   - `personalized_insights`: готовые персонализированные инсайты с ответами на 6 обязательных вопросов кейса, оценками релевантности и продуктовыми предложениями.
   - `agent_execution_traces`: сквозной аудит агентной логики (шаги, модели, токены, время выполнения, цитируемые документы).
   - Векторный HNSW-индекс `vector_cosine_ops` по таблице `documents` (параметры: `m=16`, `ef_construction=64`).

Подробная спецификация межсервисных контрактов и эндпоинтов доступна в документе [**`docs/api_contracts.md`**](docs/api_contracts.md).

---

## 4. Конвейер сбора новостей и аналитики (`ml/app/etl/`, `ml/app/ai/`)

Модуль первичной обработки информации реализует надежный конвейер:

1. **Универсальный сборщик (`ml/app/etl/fetcher.py`)**:
   - `DocumentFetcher`: опрос RSS-лент (ЦБ РФ, Интерфакс, РБК) и автоматическое считывание файлов любого поддерживаемого формата (`.html`, `.pdf`, `.txt`) из указанных директорий.
2. **Препроцессинг и дедупликация (`ml/app/etl/cleaner.py`)**:
   - Универсальное извлечение текста (`extract_file_content`): чистый парсинг HTML-разметки через `HTMLStripper`, постраничное чтение PDF и структурированный разбор TXT.
   - SHA-256 хеширование содержимого (`compute_content_hash`) для жесткой дедупликации.
   - Очистка от артефактов и нормализация текстового ядра.
3. **LLM-нормализация к единой схеме (`ml/app/ai/doc_extractor.py`)**:
   - Преобразование любого документа в валидный JSON единой схемы таблицы `documents`: фактологическое саммари, тип макро-события (`analytics_type`), коды ОКВЭД 2, сущности компаний/стран ВЭД/валют, точные числовые макро-индикаторы, экспертная позиция Альфа-Банка и прикладные продукты банка.
   - Поддержка разрешенных LLM хакатона (`Qwen3.6 35B A3B`, `GLM-5.3-Flash`, `Gemma 4 26B A4B`, `DeepSeek-V4.1-Flash`).
4. **Векторизация (`ml/app/ai/embedder.py`)**:
   - 1536-мерные эмбеддинги смыслового ядра (`title + summary + bank_official_stance`) через `text-embedding-3-small`.

---

## 5. ML Pipeline: Умный гибридный поиск и ранжирование (`ml/app/search/`, `ml/app/pipeline/`)

### 5.1. Четырехканальный гибридный поиск (`ml/app/search/hybrid_search.py`)
Для каждой компании формируется персонализированный поисковый запрос, объединяющий отрасль, активные продукты и контрагентов. Поиск ведется по 4 независимым каналам:
1. **Dense Vector Search ($S_{dense}$)**: косинусное расстояние между эмбеддингом запроса/профиля компании и векторами документов (`embedding <=> %s::vector`).
2. **Отраслевой канал ОКВЭД ($S_{okved}$)**: проверка точного совпадения 4-значного кода ОКВЭД (1.0), совпадения по классу/разделу ОКВЭД (0.75) или макроэкономической категории (0.3).
3. **Графовый канал контрагентов ($S_{graph}$)**: проверка упоминания компаний группы (`GROUP_ID`) или прямых контрагентов из истории платежей в сущностях (`entities->'companies' ?| ARRAY[...]`).
4. **Лексический канал BM25 ($S_{fts}$)**: `ts_rank_cd` по сгенерированному `tsvector` с русской морфологией.

**Объединение результатов:**  
Применяется алгоритм **Reciprocal Rank Fusion (RRF)** с параметром сглаживания $k = 60$:
$$RRF(d) = \sum_{c \in \{dense, okved, graph, fts\}} \frac{w_c}{60 + \text{rank}_c(d)}$$
где $w_{graph} = 2.0$, $w_{dense} = 1.5$, $w_{okved} = 1.2$, $w_{fts} = 1.0$.

### 5.2. Ранжирование через Feature Engineering (`ml/app/search/reranker.py`)
Для кандидатов, отобранных на этапе гибридного поиска, вычисляется 7 признаков релевантности:

| Признак | Диапазон | Описание и бизнес-логика |
|---|---|---|
| `semantic_similarity` | $[0, 1]$ | Семантическая близость смысла новости и профиля деятельности клиента |
| `okved_affinity` | $[0, 1]$ | 1.0 при точном совпадении ОКВЭД; 0.75 при совпадении раздела; 0.4 для макротем |
| `counterparty_exposure` | $[0, 1]$ | Уровень упоминания контрагентов из B2B-транзакций и участников группы компаний |
| `product_sensitivity` | $[0, 1]$ | **Матрица чувствительности продуктов**: если новость о ставке ЦБ, а у клиента кредит $\to +0.35$; если новость о пошлинах/границах, а у клиента ВЭД/ФТС $\to +0.40$; если риск кассовых разрывов $\to +0.30$ к факторингу |
| `bank_synergy` | $[0, 1]$ | Наличие согласованного аналитического отчета Центра макроисследований Альфа-Банка |
| `recency` | $[0, 1]$ | Экспоненциальное затухание по времени: $\exp(-\Delta t / 14)$ дней |
| `urgency` | $[0.2, 1.0]$ | Степень критичности события для операционной деятельности (1-5) |

**Итоговый композитный балл:**
$$\text{RelevanceScore}(D, C) = \sum_{i=1}^7 w_i \cdot f_i(D, C) \times \text{ScaleMultiplier}$$
Для компаний с выручкой $> 15$ млрд руб применяется повышающий мультипликатор ($\times 1.15$), если новость затрагивает структуру заемного финансирования или ключевых контрагентов.

### 5.3. Многошаговый агент генерации инсайтов (`agent_generator.py`, `reasoner.py`)
Реализует требования кейса к агентной логике:
1. **Планирование (Planning):** формулирование декомпозированного плана анализа (профиль $\to$ событие $\to$ оценка экспозиции $\to$ позиция банка $\to$ рекомендации).
2. **Работа с инструментами (Tools):** вызов экстрактора компании (`ClientContextExtractor`), поиск экспертизы Альфа-Банка (`BankAnalyticsRetriever`), расчет признаков ранжирования.
3. **Контекст (Context Tracking):** сохранение промежуточных состояний анализа.
4. **Самопроверка и адаптация (Self-Verification):**
   - Проверка структуры JSON и обязательного ответа на **6 вопросов кейса** (Что произошло, Почему важно, Риски, Возможности, Позиция банка, Обоснование источников).
   - **Строгое разграничение:** факты события отделены от выводов модели, а позиция банка приведена со ссылкой на официальные материалы.
   - Подбор релевантных продуктов банка (Альфа-Факторинг, хеджирование процентных рисков, депозиты с плавающей ставкой, кредитные линии, ВЭД-сервисы).
5. **Трассируемость (Traceability):** каждый шаг, затраченные токены и время сохраняются в `agent_execution_traces`.

---

## 6. Обоснование эффективности пайплайна (Pipeline Efficiency Justification)

1. **Скорость и задержка (Sub-second Latency):**
   - Двухступенчатая архитектура (Two-Stage Retrieval & Ranking): HNSW-векторный индекс в PostgreSQL осуществляет первичный отбор кандидатов за **$<15$ мс** на 100 000 документов.
   - Feature Engineering на Python обрабатывает 50 кандидатов за **$<3$ мс**.
   - Дорогостоящий LLM-вызов выполняется **только для Top-3** ранжированных новостей, а не для всего потока входящих сообщений.
2. **Экономия бюджета токенов (Лимит 500 рублей/день):**
   - При лимите 500 руб/день критически важна оптимизация контекста. Event-Intel передает в LLM только сжатый структурированный контекст компании и Top-3 отфильтрованных новости.
   - Использование компактных промптов с `response_format={"type": "json_object"}` сокращает потребление токенов на 40% по сравнению с неструктурированной генерацией.
   - Для фоновой классификации используется легковесная разрешенная модель `Gemma 4 26B A4B`, а для глубокого синтеза — `Qwen3.6 35B A3B`.
   - Внедрен детерминированный оффлайн-движок генерации, гарантирующий нулевой расход API-токенов в тестах и при исчерпании лимита.
3. **Точность персонализации и исключение галлюцинаций:**
   - Полнотекстовый и графовый каналы предотвращают пропуск новостей, где название компании-контрагента не встречалось в обучающей выборке нейросети.
   - Матрица продуктовой чувствительности гарантирует, что экспортерам подсвечиваются валютные и таможенные риски, а заемщикам — решения по ставке ЦБ.
   - Позиция банка извлекается из верифицированных отчетов Центра макроэкономических исследований Альфа-Банка, исключая искажение позиции экспертов.

---

## 7. Инструкция по локальному запуску и проверка

### Требования к окружению
- **Docker & Docker Compose** (версия 24+)
- **Go 1.22+** (для локальной сборки бэкенда без Docker)
- **Python 3.11+** (для локальной разработки ML-модулей)
- **PostgreSQL 16 с расширением pgvector**

### 7.1. Быстрый запуск всего стека через Docker Compose
```bash
# 1. Клонирование и подготовка переменных окружения
cp .env.example .env

# 2. Запуск контейнеров (PostgreSQL + pgvector, ML Engine, Go Backend)
docker compose up -d --build

# 3. Проверка статуса сервисов
docker compose ps
```

Сервисы будут доступны:
- **Go Backend API:** `http://localhost:8080`
- **ML & Analytics Engine:** `http://localhost:8000`
- **PostgreSQL pgvector:** `localhost:5432` (user: `postgres`, pass: `postgres`, db: `event_intel`)

### 7.2. Применение миграций и загрузка данных хакатона

#### Применение миграций ML-контейнера:
```bash
# Применение базовой схемы и сидинга аналитики Альфа-Банка
docker compose exec postgres psql -U postgres -d event_intel -f /app/migrations/000001_ml_init.up.sql
docker compose exec postgres psql -U postgres -d event_intel -f /app/migrations/000002_seed_bank_analytics.up.sql
```

#### Загрузка CSV-датасетов хакатона:
```bash
# Запуск сидера в ML-контейнере (загружает компании, платежи и граф связей)
docker compose exec ml python3 -m app.seeder
```
*Или локально через Go:*
```bash
cd backend && go run ./cmd/seeder
```

### 7.3. Сквозной сценарий проверки (End-to-End Testing)

#### Шаг 1: Ручной запуск синхронизации новостей и аналитики (ETL)
```bash
curl -X POST http://localhost:8000/api/ml/etl/sync \
  -H "Content-Type: application/json"
```
*Ожидаемый ответ:* `{"status": "success", "processed_documents_count": 5, ...}`.

Фоновый ML worker опрашивает RSS-источники и сканирует `data/analytics` сразу после старта, затем после каждого прохода выдерживает интервал
`NEWS_POLL_INTERVAL_SECONDS` (по умолчанию 3600 секунд). Переменная указана в `.env.example`;
Compose также использует часовой интервал, если она не задана в `.env`. Ручной endpoint
остаётся доступен и использует тот же ETL-проход. Уже сохранённые документы пропускаются
до LLM-обработки по контрольной сумме содержимого.

#### Шаг 2: Генерация персональной ленты инсайтов для компании
Запрос для компании `U_67` (оптовая торговля компьютерами, выручка > 15 млрд руб, открыты кредитные линии, ВЭД с Китаем):
```bash
curl -X POST http://localhost:8000/api/ml/feed/personalized \
  -H "Content-Type: application/json" \
  -d '{
    "company_id": "U_67",
    "query": "Логистика контейнеров и ставка ЦБ",
    "top_n": 3
  }'
```
*Ответ содержит:*
- Заголовок и выжимку подтвержденных фактов (`event_facts`).
- Персональную причину важности для компании с учетом выручки и кредитов (`relevance_reason`).
- Риски и возможности (`potential_risks`, `potential_opportunities`).
- Официальную позицию Альфа-Банка (`alfa_bank_position`).
- Прикладные шаги менеджмента (`recommended_actions`).
- Нативные предложения банковских продуктов (`bank_product_offers`: Альфа-Факторинг, хеджирование).
- Разбивку признаков ранжирования (`ranking_features`).
- ID аудиторской трассировки (`trace_id`).

#### Шаг 3: Проверка интерактивного диалога (Chat)
```bash
curl -X POST http://localhost:8000/api/ml/chat/query \
  -H "Content-Type: application/json" \
  -d '{
    "company_id": "U_67",
    "message": "Как нам снизить кассовые разрывы при задержке поставок из Китая?"
  }'
```

#### Шаг 4: Аудит действий агента (Traceability)
```bash
curl -X GET http://localhost:8000/api/ml/traces/<TRACE_ID>
```

---

## 8. Что делать дальше (Next Steps & Roadmap)

Для дальнейшего развития решения в промышленную эксплуатацию:

1. **Learning-to-Rank (LTR):**
   - Обучение модели ранжирования (CatBoost / XGBoost Ranker) на пользовательских кликах и отметках полезности (`useful` / `hidden`).
2. **Масштабирование графовых алгоритмов:**
   - Построение графа цепочек поставок на базе Graph Neural Networks (GNN) или Neo4j для выявления системных рисков у контрагентов второго и третьего порядка.
3. **Очереди сообщений для High-Load потока:**
   - Внедрение Apache Kafka или RabbitMQ для асинхронной обработки новостного потока сотен региональных СМИ без блокировки основных воркеров.
4. **Автоматическая оценка качества генерации (RAG Evaluation):**
   - Внедрение метрик RAGAs / G-Eval (Faithfulness, Answer Relevance, Context Precision) в CI/CD пайплайн для предотвращения регрессий в интерпретациях.
5. **Мультимодальный анализ графиков (Qwen3-VL-30B-A3B-Instruct):**
   - Подключение визуальной модели для извлечения таблиц и графиков макропоказателей непосредственно из PDF-отчетов Центра исследований Альфа-Банка.
