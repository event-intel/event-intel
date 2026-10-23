# Inter-Service gRPC Architecture Specification

Данный документ описывает протоколы взаимодействия между **Core Bank Backend (Go)** и **ML & Personalization Engine (Python)**.
Сервисы взаимодействуют **полностью по протоколу gRPC (Protobuf)** в обоих направлениях.

---

## 1. Схема межсервисного gRPC-взаимодействия

```
+---------------------------------------------------------------------------------------+
|                                    CORE BACKEND (Go)                                  |
|   - Хранит компании (companies), связи (company_person_links), платежи (b2b_tx)      |
|   - Сервер: CompanyService (gRPC на порту :50051)                                     |
|   - Клиент: AgentServiceClient (gRPC подключение к ml:50052)                          |
+---------------------------------------------------------------------------------------+
       |                                                                   ^
       | 1. rpc GeneratePersonalizedFeed (gRPC :50052)                    | 2. rpc GetCompanyProfile (gRPC :50051)
       | 3. rpc SendChatMessage          (gRPC :50052)                    | 4. rpc GetRelatedCompanies (gRPC :50051)
       | 5. rpc GetChatHistory           (gRPC :50052)                    |
       | 6. rpc GetExecutionTrace        (gRPC :50052)                    |
       v                                                                   |
+---------------------------------------------------------------------------------------+
|                              ML & ANALYTICS CONTAINER (Python)                        |
|   - Сервер: AgentService (gRPC на порту :50052)                                       |
|   - Клиент: CompanyServiceClient (gRPC подключение к backend:50051)                   |
|   - 4-канальный гибридный поиск + Feature Engineering + Multi-step LLM-агент          |
+---------------------------------------------------------------------------------------+
```

---

## 2. Направление 1: Core Backend $\to$ ML Service (gRPC :50052)

ML-сервис запускает gRPC-сервер `AgentService` на порту `:50052` (схема [`docs/agent.proto`](agent.proto)).

### 2.1. `rpc GeneratePersonalizedFeed(PersonalizedFeedRequest) returns (PersonalizedFeedResponse)`
Генерация персональной ленты новостных инсайтов для конкретного клиента банка.

* **gRPC Method:** `/agent.AgentService/GeneratePersonalizedFeed`
* **Request:** `PersonalizedFeedRequest` (`company_id`, `user_query`, `top_n`, `offset`)
* **Response:** `PersonalizedFeedResponse` (`company_id`, `company_name`, `revenue`, `insights`, `trace_ids`, `execution_time_ms`)

### 2.2. `rpc SendChatMessage(ChatQueryRequest) returns (ChatQueryResponse)`
Интерактивный диалог клиента с AI-ассистентом с сохранением контекста компании и экспертизы банка.

* **gRPC Method:** `/agent.AgentService/SendChatMessage`
* **Request:** `ChatQueryRequest` (`company_id`, `insight_id`, `message`, `conversation_id`, `document_id`)
* **Response:** `ChatQueryResponse` (`role`, `content`, `company_id`, `insight_id`, `messages`)

### 2.3. `rpc GetChatHistory(ChatHistoryRequest) returns (ChatHistoryResponse)`
Запрос истории сообщений по инсайту.

* **gRPC Method:** `/agent.AgentService/GetChatHistory`
* **Request:** `ChatHistoryRequest` (`company_id`, `insight_id`, `conversation_id`, `limit`, `offset`)
* **Response:** `ChatHistoryResponse` (`items`, `next_offset`, `has_more`)

### 2.4. `rpc GetExecutionTrace(TraceRequest) returns (TraceResponse)`
Получение аудиторских логов и промежуточных шагов рассуждения агента.

* **gRPC Method:** `/agent.AgentService/GetExecutionTrace`
* **Request:** `TraceRequest` (`trace_id`)
* **Response:** `TraceResponse` (`trace_id`, `step_number`, `agent_role`, `model_name`, `tokens_consumed`, `execution_time_ms`)

---

## 2.5. HTTP REST эндпоинты ML (Внутренние / ETL)

ML-сервис также оставляет активным порт `:8000` (FastAPI) для вспомогательных задач ETL-синхронизации и health check:
- `GET /health`
- `POST /api/ml/etl/sync`
- `POST /api/ml/etl/load_analytics`
- `POST /api/ml/etl/parse_documents`

#### Тело запроса (Request Body):
```json
{
  "company_id": "U_67",
  "query": "Логистика контейнеров и ставка ЦБ",
  "top_n": 3
}
```
| Параметр | Тип | Обязательный | Описание |
|---|---|---|---|
| `company_id` | `string` | Да | Идентификатор компании (`synthetic_u`) |
| `query` | `string` | Нет | Опциональный поисковый запрос пользователя для фильтрации ленты |
| `top_n` | `int` | Нет | Количество возвращаемых инсайтов (по умолчанию 3) |

#### Успешный ответ (Response 200 OK):
```json
{
  "status": "success",
  "company_id": "U_67",
  "company_name": "Торговля оптовая компьютерами и периферийными устройствами",
  "revenue": 18500000000.0,
  "insights_count": 1,
  "insights": [
    {
      "id": "7f8b9c12-3456-4abc-9def-0123456789ab",
      "document_id": "news_cbr_rate_2026_01",
      "title": "Аналитический инсайт: Совет директоров ЦБ РФ сохранил ключевую ставку 14%",
      "event_facts": "Совет директоров Банка России 11 сентября 2026 года принял решение сохранить ключевую ставку на уровне 14,00% годовых.",
      "relevance_reason": "Для бизнеса с годовой выручкой 18.5 млрд руб. данное событие является значимым, поскольку у компании открыты кредитные линии, чувствительные к стоимости заимствований, и структура расчетов требует факторингового покрытия.",
      "potential_risks": "Увеличение расходов на обслуживание кредитного портфеля по плавающим ставкам. Расходы могут возрасти на 3-5%.",
      "potential_opportunities": "Возможность зафиксировать ставки по депозитам с плавающей доходностью и оптимизировать оборотный капитал.",
      "alfa_bank_position": "Для бизнеса сохранение ключевой ставки на уровне 14% — сигнал о том, что период быстрого удешевления кредитов временно приостановлен. Альфа-Банк рекомендует переходить на хеджирование процентных рисков и факторинг.",
      "recommended_actions": [
        "Провести стресс-тестирование денежных потоков с учетом ставки 14%.",
        "Рассмотреть переход на факторинг поставок без регресса.",
        "Зафиксировать валютные курсы через форвардные контракты."
      ],
      "bank_product_offers": [
        {
          "product_name": "Альфа-Факторинг",
          "benefit": "Финансирование дебиторской задолженности без залога до 95% от суммы поставки в день отгрузки."
        },
        {
          "product_name": "Хеджирование процентных рисков",
          "benefit": "Фиксация процентных расходов по кредитам с плавающей ставкой."
        }
      ],
      "sources_grounding": [
        {
          "source_name": "Банк России / Ведомости",
          "url": "https://www.cbr.ru/press/keyrate20260911",
          "relevance_proof": "Официальный пресс-релиз регулятора"
        }
      ],
      "relevance_score": 0.3101,
      "ranking_features": {
        "semantic_similarity": 0.82,
        "okved_affinity": 0.75,
        "counterparty_exposure": 0.40,
        "product_sensitivity": 0.75,
        "bank_synergy": 0.90,
        "recency": 1.0,
        "urgency": 0.8
      },
      "trace_id": "9a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d",
      "messages": []
    }
  ],
  "traces": ["9a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d"],
  "execution_time_ms": 142
}
```

---

### 2.2. `POST /api/ml/chat/query`
Интерактивный диалог клиента с AI-ассистентом с сохранением контекста компании и экспертизы банка.

* **URL:** `http://ml:8000/api/ml/chat/query`
* **Метод:** `POST`

#### Тело запроса:
```json
{
  "company_id": "U_67",
  "insight_id": "7f8b9c12-3456-4abc-9def-0123456789ab",
  "message": "Как нам минимизировать кассовые разрывы при задержках оплат сетями?"
}
```

#### Ответ:
```json
{
  "role": "assistant",
  "content": "Экспертный ответ Альфа-Банка для компании U_67 (Торговля оптовая компьютерами): С учетом высокой выручки и зависимости от оборотного капитала, Альфа-Банк рекомендует подключить факторинг без регресса для дебиторской задолженности...",
  "company_id": "U_67",
  "insight_id": "7f8b9c12-3456-4abc-9def-0123456789ab",
  "messages": [
    {"role": "user", "content": "Что означает для нас сохранение ключевой ставки?"},
    {"role": "assistant", "content": "При действующей кредитной нагрузке ставка сохраняет стоимость заимствований..."},
    {"role": "user", "content": "Как нам минимизировать кассовые разрывы при задержках оплат сетями?"},
    {"role": "assistant", "content": "Экспертный ответ Альфа-Банка для компании U_67..."}
  ]
}
```

`messages` содержит всю сохраненную историю чата по данному инсайту, включая текущую пару
вопрос/ответ. Для первого вопроса массив содержит только эту пару. Каждое сообщение имеет
`role` (`user` или `assistant`) и текст `content`; инсайт передается отдельно.

---

### 2.3. `POST /api/ml/etl/sync`
Ручной запуск сбора и индексации новостей и отчетов аналитики. Автоматический опрос выполняется ML news worker.

* **URL:** `http://ml:8000/api/ml/etl/sync`
* **Метод:** `POST`
* **Тело запроса:** не требуется.
* **Ответ:** `{"status": "success", "processed_documents_count": 5, ...}`

Каждый инсайт создается вместе с пустым чатом: поле `messages` всегда присутствует
и имеет значение `[]`. Сам инсайт не является сообщением чата.

---

### 2.4. `GET /api/ml/traces/{trace_id}`
Получение пошаговых аудиторских логов выполнения агентной логики (трассируемость шагов, затраченные токены, модели).

* **URL:** `http://ml:8000/api/ml/traces/9a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d`
* **Метод:** `GET`
* **Ответ:** Полный снимок промежуточных состояний агента.

---

## 3. Направление 2: ML Service $\to$ Core Backend (gRPC & HTTP REST)

Информация о компаниях, их связях и транзакциях хранится на стороне Go-бэкенда.  
Бэкенд предоставляет gRPC-сервис на порту `:50051` (протокол описан в [`docs/company.proto`](file:///Users/keyra/Downloads/programming/event-intel/docs/company.proto)) и резервный REST API на порту `:8080`.

### 3.1. `rpc GetCompanyProfile(CompanyProfileRequest) returns (CompanyProfileResponse)`
Вызывается ML-пайплайном на старте формирования персонализированного контекста.

* **gRPC Method:** `/company.CompanyService/GetCompanyProfile`
* **HTTP REST эквивалент:** `GET http://backend:8080/api/v1/companies/{synthetic_u}`
* **Запрос:** `{"synthetic_u": "U_67"}`
* **Ответ (CompanyProfileResponse):**
  - `synthetic_u`: уникальный ID компании.
  - `group_id`: ID группы компаний/холдинга.
  - `org_type`: тип организации (`КОММ_ОРГ`).
  - `main_okved_code`: код ОКВЭД (`46.51`).
  - `main_okved_name`: наименование вида деятельности.
  - `revenue_company`: годовая выручка (`18500000000.0`).
  - `has_loan`, `has_deposit`, `has_factoring`, `has_leasing`, `has_guarantee`, `has_rko`: булевы флаги открытых продуктов в Альфа-Банке.
  - `fts_flag`, `fts_country_name`: признаки ВЭД и страна торговли (например, `Китай`).
  - `city`, `region`: география регистрации.
  - `top_counterparty_ids`: массив ID ключевых контрагентов.

---

### 3.2. `rpc GetRelatedCompanies(RelatedCompaniesRequest) returns (RelatedCompaniesResponse)`
Вызывается ML-пайплайном на графовом шаге гибридного поиска для выявления новостей, затрагивающих цепочку создания стоимости.

* **gRPC Method:** `/company.CompanyService/GetRelatedCompanies`
* **HTTP REST эквивалент:** `GET http://backend:8080/api/v1/companies/{synthetic_u}/related?limit=15`
* **Запрос:** `{"synthetic_u": "U_67", "max_counterparties": 15}`
* **Ответ (RelatedCompaniesResponse):**
  - `primary_company_id`: ID исходной компании.
  - `group_id`: ID холдинга.
  - `group_company_ids`: массив компаний из того же холдинга.
  - `shared_person_company_ids`: массив компаний, связанных через общих бенефициаров/физлиц (`SYNTHETIC_F`).
  - `counterparties`: массив объектов контрагентов:
    ```json
    [
      {
        "company_id": "U_144100",
        "relation_type": "supplier",
        "transaction_volume": 16157000.0,
        "transaction_count": 981
      }
    ]
    ```
  - `all_related_ids`: плоский объединенный список всех ассоциированных ID для ускоренной проверки в поисковом индексе.
