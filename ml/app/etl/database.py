"""
Database Access Layer for ETL and ML Storage (PostgreSQL + pgvector).
"""

import os
import json
import logging
from typing import List, Dict, Any, Optional

logger = logging.getLogger("etl.database")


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


def upsert_raw_document(
    conn,
    document_id: str,
    source_type: str,
    source_name: str,
    title: str,
    summary: str,
    raw_text: str,
    keywords: List[str],
    category: str,
    okved_codes: List[str],
    entities: Dict[str, Any],
    sentiment: str,
    urgency: int,
    source_url: str,
    content_hash: str,
    embedding: Optional[List[float]] = None
) -> str:
    """Сохраняет или обновляет запись в таблице raw_documents с дедупликацией."""
    if conn is None:
        return document_id

    with conn.cursor() as cur:
        query = """
        INSERT INTO raw_documents (
            document_id, source_type, source_name, title, summary, raw_text,
            keywords, category, okved_codes, entities, sentiment, urgency,
            source_url, content_hash, embedding
        )
        VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
        ON CONFLICT (document_id) DO UPDATE SET
            title = EXCLUDED.title,
            summary = EXCLUDED.summary,
            keywords = EXCLUDED.keywords,
            category = EXCLUDED.category,
            okved_codes = EXCLUDED.okved_codes,
            entities = EXCLUDED.entities,
            sentiment = EXCLUDED.sentiment,
            urgency = EXCLUDED.urgency,
            embedding = COALESCE(EXCLUDED.embedding, raw_documents.embedding)
        RETURNING document_id;
        """
        cur.execute(query, (
            document_id,
            source_type,
            source_name,
            title,
            summary,
            raw_text,
            keywords,
            category,
            okved_codes,
            json.dumps(entities, ensure_ascii=False),
            sentiment,
            urgency,
            source_url,
            content_hash,
            _format_vector(embedding)
        ))
        res_id = cur.fetchone()[0]
        conn.commit()
        return res_id


def insert_document_chunk(
    conn,
    document_id: str,
    chunk_index: int,
    chunk_text: str,
    embedding: Optional[List[float]] = None,
    section_title: Optional[str] = None,
    metadata: Optional[Dict[str, Any]] = None
) -> int:
    """Сохраняет текстовый фрагмент (чанк) документа для гранулярного RAG."""
    if conn is None:
        return chunk_index

    with conn.cursor() as cur:
        query = """
        INSERT INTO document_chunks (
            document_id, chunk_index, section_title, chunk_text, embedding, metadata
        )
        VALUES (%s, %s, %s, %s, %s, %s)
        RETURNING id;
        """
        cur.execute(query, (
            document_id,
            chunk_index,
            section_title,
            chunk_text,
            _format_vector(embedding),
            json.dumps(metadata or {}, ensure_ascii=False)
        ))
        chunk_id = cur.fetchone()[0]
        conn.commit()
        return chunk_id


def upsert_bank_analytics_report(
    conn,
    report_title: str,
    release_date: str,
    topic: str,
    macro_indicators: Dict[str, Any],
    bank_official_stance: str,
    recommended_banking_products: List[str],
    key_findings: str,
    analytics_type: str = "MACRO_MONETARY",
    document_id: Optional[str] = None,
    sector_outlook: Optional[Dict[str, Any]] = None,
    embedding: Optional[List[float]] = None
) -> str:
    """Сохраняет структурированный аналитический отчет Центра исследований Альфа-Банка без избыточного raw_text."""
    if conn is None:
        return "mock_bank_report_id"

    with conn.cursor() as cur:
        query = """
        INSERT INTO bank_analytics_reports (
            document_id, report_title, release_date, topic, analytics_type,
            macro_indicators, sector_outlook, key_findings, bank_official_stance,
            recommended_banking_products, embedding
        )
        VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
        RETURNING id;
        """
        cur.execute(query, (
            document_id,
            report_title,
            release_date,
            topic,
            analytics_type,
            json.dumps(macro_indicators, ensure_ascii=False),
            json.dumps(sector_outlook or {}, ensure_ascii=False),
            key_findings,
            bank_official_stance,
            recommended_banking_products,
            _format_vector(embedding)
        ))
        report_id = cur.fetchone()[0]
        conn.commit()
        return str(report_id)
