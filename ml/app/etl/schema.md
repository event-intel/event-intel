# Схема базы данных: Хранение документов, новостей и аналитики (PostgreSQL + pgvector)

Для работы системы используется реляционная база данных PostgreSQL со специализированным расширением **pgvector**, которое позволяет хранить векторные эмбеддинги и выполнять семантический поиск прямо в SQL.

---

## 1. Активация расширения

Перед созданием таблиц необходимо убедиться, что в базе данных активировано расширение для работы с векторами:

CREATE EXTENSION IF NOT EXISTS vector;

---

## 2. Таблица documents_metadata

Таблица хранит метаданные, краткие выжимки (саммари), ключевые слова, ссылки на первоисточники и векторные представления как для внешних новостей, так и для внутренней аналитики банка.

### Описание полей таблицы:

- **id** (`SERIAL PRIMARY KEY`): Уникальный идентификатор записи (автоинкремент).
- **source_type** (`VARCHAR(20) NOT NULL`): Тип источника информации (`news` — внешняя новость, `bank_analytics` — аналитика банка).
- **title** (`TEXT NOT NULL`): Заголовок документа или новости.
- **summary** (`TEXT NOT NULL`): Краткая смысловая выжимка (саммари), сформированная LLM.
- **keywords** (`TEXT[]`): Массив ключевых слов и тегов для быстрой фильтрации.
- **category** (`VARCHAR(100)`): Отрасль или тематика (например, "Макроэкономика", "Логистика", "Банковский сектор").
- **source_url** (`TEXT NOT NULL`): Прямая ссылка на первоисточник (URL новости или путь к PDF-файлу).
- **created_at** (`TIMESTAMP DEFAULT CURRENT_TIMESTAMP`): Дата и время добавления записи в базу.
- **embedding** (`VECTOR(1536)`): Векторное представление текста (размерность 1536 подходит для моделей эмбеддингов вроде text-embedding-3-small).

---

## 3. SQL-скрипт создания таблицы и индексов

```sql
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE documents_metadata (
    id SERIAL PRIMARY KEY,
    source_type VARCHAR(20) NOT NULL,
    title TEXT NOT NULL,
    summary TEXT NOT NULL,
    keywords TEXT[],
    category VARCHAR(100),
    source_url TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    embedding VECTOR(1536)
);

CREATE INDEX ON documents_metadata USING ivfflat (embedding vector_cosine_ops) WITH (lists = 100);
```