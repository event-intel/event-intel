В синтаксисе Mermaid ER-диаграмм (`erDiagram`) стрелки вида `..>` не поддерживаются — они используются в диаграммах классов (`classDiagram`). В ER-диаграммах связи задаются строго через пары символов кардинальности: `||`, `|o`, `}|`, `}o` через сплошную `--` или пунктирную `..` линию.

Ниже исправленный валидный Mermaid-код, где межсервисные связи записаны корректным синтаксисом неидентифицирующей связи `}o..o{` («ноль-или-много к нулю-или-многим» через пунктир):

```mermaid
erDiagram
    %% ========================================================
    %% 1. CORE BANK DATABASE (PostgreSQL / Go Backend)
    %% ========================================================

    COMPANIES {
        string synthetic_u PK "Уникальный ID компании"
        string group_id "ID группы компаний"
        string org_type "Тип организации"
        string okfs_name "Форма собственности"
        int company_age_gradation "Возраст компании"
        string eco_mark_label "Стадия развития бизнеса"
        string main_okved_code "Код ОКВЭД"
        string main_okved_name "Наименование ОКВЭД"
        numeric revenue_company "Выручка"
        string cl_type "Тип клиента"
        boolean has_loan "Наличие кредитов"
        boolean has_factoring "Наличие факторинга"
        boolean has_leasing "Наличие лизинга"
        boolean has_deposit "Наличие депозита"
        boolean has_rko "Наличие РКО"
        boolean fts_flag "Наличие данных в ФТС"
        string fts_country_name "Страна ВЭД"
        string city "Город регистрации"
        string region "Регион регистрации"
    }

    COMPANY_PERSON_LINKS {
        string synthetic_f PK "Уникальный ID физлица"
        string synthetic_u PK, FK "ID компании"
        string city_name "Город проживания"
        string rc_name "Регион проживания"
    }

    B2B_TRANSACTIONS {
        string payer_id PK, FK "Компания-плательщик"
        string beneficiary_id PK, FK "Компания-получатель"
        numeric pay_amt "Суммарный объем платежей"
        int pay_cnt "Количество транзакций"
    }

    PERSONALIZED_INSIGHTS {
        uuid id PK "Уникальный ID инсайта"
        string company_id FK "Ссылка на компанию"
        string event_id "ID события"
        text event_facts "Подтвержденные факты"
        text relevance_reason "Связь с компанией"
        text potential_risks "Риски"
        text potential_opportunities "Возможности"
        text alfa_bank_position "Экспертиза Альфа-Банка"
        text[] recommended_actions "Рекомендованные шаги"
        jsonb bank_product_offers "Продукты банка"
        timestamp created_at "Время формирования"
    }

    CHAT_MESSAGES {
        uuid id PK "ID сообщения"
        uuid insight_id FK "Ссылка на инсайт"
        string role "Роль: user / assistant"
        text content "Текст реплики"
        jsonb prompt_tokens_usage "Использованные токены"
        timestamp created_at "Время отправки"
    }

    %% Связи внутри Core DB
    COMPANIES ||--o{ COMPANY_PERSON_LINKS : "связана_через_физлиц"
    COMPANIES ||--o{ B2B_TRANSACTIONS : "плательщик"
    COMPANIES ||--o{ B2B_TRANSACTIONS : "получатель"
    COMPANIES ||--o{ PERSONALIZED_INSIGHTS : "получает_инсайты"
    PERSONALIZED_INSIGHTS ||--o{ CHAT_MESSAGES : "контекст_диалога"

    %% ========================================================
    %% 2. ML KNOWLEDGE & VECTOR DATABASE (PostgreSQL / Python)
    %% ========================================================

    RAW_DOCUMENTS {
        string document_id PK "ID документа / события"
        string source_type "NEWS / ALFA_ANALYTICS"
        string title "Заголовок новости или отчета"
        string source_url "Ссылка на первоисточник"
        timestamp published_at "Дата публикации"
        text raw_text "Полный исходный текст"
    }

    DOCUMENT_CHUNKS {
        bigserial id PK "ID текстового чанка"
        string document_id FK "Ссылка на документ"
        int chunk_index "Порядковый номер фрагмента"
        text chunk_text "Содержимое текстового чанка"
        vector embedding "Векторное представление"
        jsonb named_entities "Извлеченные сущности"
        jsonb metadata "Теги"
    }

    AGENT_EXECUTION_TRACES {
        uuid trace_id PK "ID сессии трассировки"
        uuid insight_id "Логическая ссылка на Core Insight"
        string company_id "Логическая ссылка на компанию"
        int step_number "Номер агентного шага"
        string agent_role "Роль агента"
        string model_name "Разрешенная LLM"
        jsonb input_state "Входной контекст шага"
        jsonb output_state "Результат шага"
        bigint[] cited_chunk_ids "Ссылки на чанки"
        int tokens_consumed "Израсходованные токены"
        timestamp created_at "Время шага"
    }

    %% Связи внутри ML DB
    RAW_DOCUMENTS ||--o{ DOCUMENT_CHUNKS : "разбит_на_фрагменты"
    DOCUMENT_CHUNKS ||--o{ AGENT_EXECUTION_TRACES : "цитируется_в_трассировке"

    %% ========================================================
    %% МЕЖСЕРВИСНЫЕ ЛОГИЧЕСКИЕ СВЯЗИ
    %% ========================================================
    PERSONALIZED_INSIGHTS }o..o{ RAW_DOCUMENTS : "анализирует"
    AGENT_EXECUTION_TRACES }o..o{ PERSONALIZED_INSIGHTS : "трассирует"
    AGENT_EXECUTION_TRACES }o..o{ COMPANIES : "учитывает_профиль"

```