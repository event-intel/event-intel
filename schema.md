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

    DOCUMENTS {
        string id PK "ID документа / хеш"
        string source_type "bank_analytics / news / regulatory / research"
        string source_name "Название источника / Альфа-Банк"
        string file_type "txt / pdf / html"
        string title "Канонический заголовок"
        text summary "Концентрированная выжимка / ключевые выводы"
        string category "Отраслевая принадлежность"
        string analytics_type "Тип макро-события"
        string[] okved_codes "Коды ОКВЭД 2"
        jsonb entities "Компании, страны ВЭД, валюты"
        jsonb macro_indicators "Числовые показатели"
        text bank_official_stance "Позиция Альфа-Банка"
        string[] recommended_banking_products "Продукты банка"
        vector embedding "HNSW вектор семантического ядра"
        tsvector tsv_content "FTS морфологический индекс"
        timestamp published_at "Дата публикации"
    }

    AGENT_EXECUTION_TRACES {
        uuid trace_id PK "ID сессии трассировки"
        uuid insight_id "Ссылка на Insight"
        string company_id "Ссылка на компанию"
        int step_number "Номер шага агента"
        string agent_role "Роль агента"
        string model_name "Разрешенная LLM"
        jsonb input_state "Входной контекст шага"
        jsonb output_state "Результат шага"
        string[] cited_document_ids "Ссылки на документы"
        int tokens_consumed "Израсходованные токены"
        timestamp created_at "Время шага"
    }

    %% ========================================================
    %% МЕЖСЕРВИСНЫЕ ЛОГИЧЕСКИЕ СВЯЗИ
    %% ========================================================
    DOCUMENTS ||--o{ PERSONALIZED_INSIGHTS : "порождает_инсайт"
    PERSONALIZED_INSIGHTS ||--o{ AGENT_EXECUTION_TRACES : "трассируется"
    AGENT_EXECUTION_TRACES }o..o{ COMPANIES : "учитывает_профиль"
```