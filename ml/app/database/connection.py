"""
Database Access Layer for Unified Document Knowledge Base (PostgreSQL + pgvector).
Manages database connections, vector extension registration, in-memory persistence,
and cached SQL query loading from .sql files.
"""

import os
import json
import logging
import math
import threading
import atexit
from contextlib import contextmanager
from datetime import datetime, timezone
from functools import lru_cache
from typing import List, Dict, Any, Optional

logger = logging.getLogger("db.connection")

_SQL_DIR = os.path.join(os.path.dirname(__file__), "sql_queries")

# Глобальное хранилище в памяти для автономного режима без запущенного PostgreSQL
_IN_MEMORY_DOCUMENTS: Dict[str, Dict[str, Any]] = {}
_POOL_LOCK = threading.Lock()
_CONNECTION_POOL = None
_POOL_SLOTS = None
_POOL_WAIT_TIMEOUT = None


class ConnectionPoolExhausted(RuntimeError):
    """Raised when no pooled connection becomes available before the configured timeout."""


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


get_thread_connection = get_db_connection


def _database_dsn() -> str:
    return os.environ.get(
        "DATABASE_URL",
        "******localhost:5432/event_intel?sslmode=disable"
    )


def _vector_connection_factory(psycopg2):
    class VectorConnection(psycopg2.extensions.connection):
        def __init__(self, *args, **kwargs):
            super().__init__(*args, **kwargs)
            try:
                from pgvector.psycopg2 import register_vector
                register_vector(self)
            except Exception:
                pass

    return VectorConnection


def _get_connection_pool():
    global _CONNECTION_POOL, _POOL_SLOTS, _POOL_WAIT_TIMEOUT

    if _CONNECTION_POOL is not None:
        return _CONNECTION_POOL

    with _POOL_LOCK:
        if _CONNECTION_POOL is not None:
            return _CONNECTION_POOL

        try:
            max_connections = int(os.environ.get("DB_POOL_MAX_CONNECTIONS", "10"))
            wait_timeout = float(os.environ.get("DB_POOL_WAIT_TIMEOUT_SECONDS", "5"))
            if max_connections < 1 or not math.isfinite(wait_timeout) or wait_timeout <= 0:
                raise ValueError

            import psycopg2
            from psycopg2.pool import ThreadedConnectionPool
        except ImportError:
            logger.warning("Модуль psycopg2 не установлен. Использование автономного режима в памяти.")
            return None
        except ValueError as e:
            raise ValueError(
                "DB_POOL_MAX_CONNECTIONS and DB_POOL_WAIT_TIMEOUT_SECONDS must be positive values"
            ) from e

        try:
            _CONNECTION_POOL = ThreadedConnectionPool(
                1,
                max_connections,
                _database_dsn(),
                connection_factory=_vector_connection_factory(psycopg2)
            )
        except psycopg2.Error as e:
            logger.warning("Could not initialize PostgreSQL connection pool: %s", e)
            return None
        _POOL_SLOTS = threading.BoundedSemaphore(max_connections)
        _POOL_WAIT_TIMEOUT = wait_timeout
        return _CONNECTION_POOL


@contextmanager
def connection_lease(existing_connection=None):
    """Yield a dedicated pooled connection for one operation, or an injected connection."""
    if existing_connection is not None:
        yield existing_connection
        return

    pool = _get_connection_pool()
    if pool is None:
        yield None
        return
    import psycopg2

    if not _POOL_SLOTS.acquire(timeout=_POOL_WAIT_TIMEOUT):
        raise ConnectionPoolExhausted(
            f"No database connection became available within {_POOL_WAIT_TIMEOUT:g} seconds"
        )

    conn = None
    discard = False
    try:
        try:
            conn = pool.getconn()
        except psycopg2.Error as e:
            logger.warning("Could not establish PostgreSQL connection; using in-memory mode: %s", e)
            yield None
            return

        yield conn
    finally:
        try:
            if conn is not None:
                if conn.closed:
                    discard = True
                else:
                    try:
                        conn.rollback()
                    except Exception:
                        logger.exception("Could not reset pooled connection; discarding it")
                        discard = True
                pool.putconn(conn, close=discard)
        finally:
            _POOL_SLOTS.release()


def close_connection_pool():
    """Close all pooled connections during process shutdown."""
    global _CONNECTION_POOL, _POOL_SLOTS, _POOL_WAIT_TIMEOUT
    with _POOL_LOCK:
        if _CONNECTION_POOL is not None:
            _CONNECTION_POOL.closeall()
        _CONNECTION_POOL = None
        _POOL_SLOTS = None
        _POOL_WAIT_TIMEOUT = None


atexit.register(close_connection_pool)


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
    embedding: Optional[List[float]] = None,
    published_at: Optional[datetime] = None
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
        "embedding": embedding,
        "published_at": published_at or datetime.now(timezone.utc)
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
            _format_vector(embedding),
            record["published_at"]
        ))
        result_id = cur.fetchone()[0]
        conn.commit()
        return result_id


def get_all_in_memory_documents() -> List[Dict[str, Any]]:
    """Возвращает все документы, сохраненные в памяти в автономном режиме."""
    return list(_IN_MEMORY_DOCUMENTS.values())
