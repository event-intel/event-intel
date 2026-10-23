"""
Database Access Layer for Unified Document Knowledge Base (PostgreSQL + pgvector).
Manages database connections, vector extension registration, in-memory persistence,
and cached SQL query loading from .sql files.
"""

import os
import json
import logging
from functools import lru_cache
from typing import List, Dict, Any, Optional

logger = logging.getLogger("db.connection")

_SQL_DIR = os.path.join(os.path.dirname(__file__), "sql_queries")

# Глобальное хранилище в памяти для автономного режима без запущенного PostgreSQL
_IN_MEMORY_DOCUMENTS: Dict[str, Dict[str, Any]] = {}


@lru_cache(maxsize=32)
def load_sql(query_name: str) -> str:
    """
    Загружает SQL-запрос из .sql файла по имени (с расширением или без).
    Кэширует результат в оперативной памяти.
    """
    filename = query_name if query_name.endswith(".sql") else f"{query_name}.sql"
    file_path = os.path.join(_SQL_DIR, filename)
    if not os.path.exists(file_path):
        raise FileNotFoundError(f"SQL file '{filename}' not found in {_SQL_DIR}")
    with open(file_path, "r", encoding="utf-8") as f:
        return f.read().strip()


def get_db_connection(dsn: Optional[str] = None):
    """
    Создает и настраивает подключение к PostgreSQL с поддержкой pgvector.
    В случае отсутствия psycopg2 или недоступности БД возвращает None для автономного режима.
    """
    try:
        import psycopg2
        from psycopg2.extras import RealDictCursor
    except ImportError:
        logger.warning("Модуль psycopg2 не установлен. Использование автономного режима в памяти.")
        return None

    conn_str = dsn or os.environ.get(
        "DATABASE_URL",
        "postgres://postgres:postgres@localhost:5432/event_intel?sslmode=disable"
    )

    try:
        conn = psycopg2.connect(conn_str)
        try:
            from pgvector.psycopg2 import register_vector
            register_vector(conn)
        except Exception:
            pass
        return conn
    except Exception as e:
        logger.warning(f"Не удалось подключиться к PostgreSQL ({e}). Включен автономный режим.")
        return None


def _format_vector(vec: Optional[List[float]]) -> Optional[str]:
    """Форматирует векторный список в строку pgvector '[x1,x2,...]'."""
    if not vec:
        return None
    return "[" + ",".join(f"{x:.6f}" for x in vec) + "]"


def find_document_id_by_content_hash(conn, content_hash: str) -> Optional[str]:
    """Returns the existing document ID for a content hash, if present."""
    if conn is None:
        for document in _IN_MEMORY_DOCUMENTS.values():
            if document.get("content_hash") == content_hash:
                return document.get("id")
        return None

    try:
        with conn.cursor() as cur:
            cur.execute(load_sql("find_document_by_content_hash.sql"), (content_hash,))
            row = cur.fetchone()
        conn.rollback()
        return row[0] if row else None
    except Exception:
        conn.rollback()
        raise


def upsert_document(
    conn,
    doc_id: str,
    source_type: str,
    source_name: str,
    source_url: str,
    file_type: str,
    title: str,
    summary: str,
    category: str,
    analytics_type: str,
    okved_codes: List[str],
    entities: Dict[str, Any],
    macro_indicators: Dict[str, Any],
    bank_official_stance: str,
    recommended_banking_products: List[str],
    sentiment: str,
    urgency: int,
    keywords: List[str],
    content_hash: str,
    embedding: Optional[List[float]] = None
) -> str:
    """
    Сохраняет или обновляет запись в единой таблице 'documents'.
    При автономном режиме сохраняет документ в оперативной памяти.
    """
    record = {
        "id": doc_id,
        "source_type": source_type,
        "source_name": source_name,
        "source_url": source_url,
        "file_type": file_type,
        "title": title,
        "summary": summary,
        "category": category,
        "analytics_type": analytics_type,
        "okved_codes": okved_codes,
        "entities": entities,
        "macro_indicators": macro_indicators,
        "bank_official_stance": bank_official_stance,
        "recommended_banking_products": recommended_banking_products,
        "sentiment": sentiment,
        "urgency": urgency,
        "keywords": keywords,
        "content_hash": content_hash,
        "embedding": embedding
    }

    if conn is None:
        _IN_MEMORY_DOCUMENTS[doc_id] = record
        return doc_id

    with conn.cursor() as cur:
        query = load_sql("upsert_document.sql")
        cur.execute(query, (
            doc_id,
            source_type,
            source_name,
            source_url,
            file_type,
            title,
            summary,
            category,
            analytics_type,
            okved_codes,
            json.dumps(entities, ensure_ascii=False),
            json.dumps(macro_indicators, ensure_ascii=False),
            bank_official_stance,
            recommended_banking_products,
            sentiment,
            urgency,
            keywords,
            content_hash,
            _format_vector(embedding)
        ))
        result_id = cur.fetchone()[0]
        conn.commit()
        return result_id


def get_all_in_memory_documents() -> List[Dict[str, Any]]:
    """Возвращает все документы, сохраненные в памяти в автономном режиме."""
    return list(_IN_MEMORY_DOCUMENTS.values())
