"""
Unified ETL Pipeline Orchestrator for Multi-format Documents (.html, .pdf, .txt).
Parses any document via LLM into a concise unified schema, computes 1536-dim embeddings,
and stores records into the single 'documents' table in PostgreSQL (pgvector).
"""

import os
import logging
import threading
from email.utils import parsedate_to_datetime
from datetime import datetime, timezone
from typing import Dict, Any, List, Optional

from .cleaner import clean_text, compute_content_hash
from .fetcher import DocumentFetcher
from ..ai.doc_extractor import extract_unified_document, generate_embedding
from ..database.connection import (
    connection_lease,
    upsert_document,
    find_document_id_by_content_hash
)

logger = logging.getLogger("etl.pipeline")
_SYNC_LOCK_KEY = 7419202601
_SYNC_MUTEX = threading.Lock()


def _normalize_published_at(value: Optional[str]) -> datetime:
    if not value:
        return datetime.now(timezone.utc)

    try:
        try:
            published_at = datetime.fromisoformat(value.replace("Z", "+00:00"))
        except (AttributeError, TypeError, ValueError):
            published_at = parsedate_to_datetime(value)
    except (AttributeError, TypeError, ValueError, OverflowError):
        logger.warning("Invalid publication date %r; using ingestion time", value)
        return datetime.now(timezone.utc)

    if published_at.tzinfo is None:
        published_at = published_at.replace(tzinfo=timezone.utc)
    return published_at.astimezone(timezone.utc)


class ETLPipeline:
    """Оркестратор унифицированного конвейера парсинга, векторизации и сохранения документов."""

    def __init__(self, db_conn=None):
        self._conn = db_conn
        self.fetcher = DocumentFetcher()

    def process_and_store_document(
        self,
        document_id: str,
        title: str,
        raw_text: str,
        source_url: str = "",
        source_type: str = "news",
        source_name: Optional[str] = None,
        file_type: str = "txt",
        db_conn=None,
        published_at: Optional[str] = None
    ) -> Optional[Dict[str, Any]]:
        """
        Сквозной цикл обработки любого документа (.html, .pdf, .txt):
        1. Извлечение и LLM-нормализация в единую лаконичную схему.
        2. Вычисление эмбеддинга для концентрированного смыслового ядра.
        3. Сохранение в единую таблицу 'documents'.
        """
        cleaned_text = clean_text(raw_text)
        content_hash = compute_content_hash(title, cleaned_text)
        published_at_value = _normalize_published_at(published_at)
        connection_source = db_conn if db_conn is not None else self._conn
        with connection_lease(connection_source) as conn:
            existing_id = find_document_id_by_content_hash(conn, content_hash)
        if existing_id:
            logger.info("Skipping already ingested document %s", existing_id)
            return None

        source_label = source_name or ("Центр макроэкономического анализа Альфа-Банка" if source_type == "bank_analytics" else "Деловые новости")

        # 1. LLM-извлечение единой лаконичной схемы
        unified_data, tokens_used = extract_unified_document(
            title=title,
            raw_text=cleaned_text,
            source_type=source_type,
            source_name=source_label,
            file_type=file_type,
            source_url=source_url
        )

        # 2. Вычисление эмбеддинга по концентрированной выжимке и позиции банка
        semantic_kernel = (
            f"Заголовок: {unified_data['title']}. "
            f"Суть: {unified_data['summary']}. "
            f"Позиция Альфа-Банка: {unified_data['bank_official_stance']}. "
            f"Отрасль: {unified_data['category']} ({unified_data['analytics_type']}). "
            f"Теги: {', '.join(unified_data['keywords'])}"
        )
        embedding = generate_embedding(semantic_kernel)

        # 3. Сохранение в единую таблицу documents
        doc_id = document_id or f"doc_{content_hash[:16]}"
        with connection_lease(connection_source) as conn:
            saved_id = upsert_document(
                conn=conn,
                doc_id=doc_id,
                source_type=unified_data["source_type"],
                source_name=unified_data["source_name"],
                source_url=source_url,
                file_type=file_type,
                title=unified_data["title"],
                summary=unified_data["summary"],
                category=unified_data["category"],
                analytics_type=unified_data["analytics_type"],
                okved_codes=unified_data["okved_codes"],
                entities=unified_data["entities"],
                macro_indicators=unified_data["macro_indicators"],
                bank_official_stance=unified_data["bank_official_stance"],
                recommended_banking_products=unified_data["recommended_banking_products"],
                sentiment=unified_data["sentiment"],
                urgency=unified_data["urgency"],
                keywords=unified_data["keywords"],
                content_hash=content_hash,
                embedding=embedding,
                published_at=published_at_value
            )

        result = dict(unified_data)
        result["id"] = saved_id
        result["content_hash"] = content_hash
        result["published_at"] = published_at_value.isoformat()
        result["tokens_used"] = tokens_used
        return result

    def ingest_file(self, file_path: str, default_source_type: str = "news") -> Optional[Dict[str, Any]]:
        """Парсит и загружает один файл любого поддерживаемого формата (.html, .pdf, .txt)."""
        doc = self.fetcher.fetch_from_file(file_path, default_source_type=default_source_type)
        if not doc:
            return None

        return self.process_and_store_document(
            document_id=doc["document_id"],
            title=doc["title"],
            raw_text=doc["raw_text"],
            source_url=doc["source_url"],
            source_type=doc["source_type"],
            source_name=doc["source_name"],
            file_type=doc["file_type"],
            published_at=doc.get("published_at")
        )

    def load_from_directory(
        self,
        dir_path: str,
        default_source_type: str = "news",
        db_conn=None
    ) -> List[Dict[str, Any]]:
        """Сканирует каталог и загружает все поддерживаемые файлы (.html, .pdf, .txt)."""
        docs = self.fetcher.fetch_from_directory(dir_path, default_source_type=default_source_type)
        results = []
        for doc in docs:
            try:
                res = self.process_and_store_document(
                    document_id=doc["document_id"],
                    title=doc["title"],
                    raw_text=doc["raw_text"],
                    source_url=doc["source_url"],
                    source_type=doc["source_type"],
                    source_name=doc["source_name"],
                    file_type=doc["file_type"],
                    published_at=doc.get("published_at"),
                    db_conn=db_conn
                )
                if res:
                    results.append(res)
            except Exception as e:
                logger.error("Failed to process document %s (%s): %s", doc.get("document_id"), doc.get("title"), e)
        return results

    def load_analytics_from_directory(self, dir_path: str = "data/analytics", db_conn=None) -> Dict[str, Any]:
        """
        Загружает аналитические отчеты любого расширения (.html, .pdf, .txt)
        из data/analytics в единую таблицу 'documents'.
        """
        if not os.path.exists(dir_path):
            dir_path = os.path.join("..", dir_path)

        processed = self.load_from_directory(
            dir_path,
            default_source_type="bank_analytics",
            db_conn=db_conn
        )

        return {
            "status": "success",
            "parsed_reports_count": len(processed),
            "reports": processed
        }

    def run_full_sync(self) -> Dict[str, Any]:
        """Poll configured RSS feeds and scan the local analytics directory."""
        if not _SYNC_MUTEX.acquire(blocking=False):
            return {"status": "skipped", "reason": "A document sync is already running."}

        try:
            with connection_lease(self._conn) as conn:
                database_lock_acquired = False
                if conn is not None:
                    try:
                        with conn.cursor() as cur:
                            cur.execute("SELECT pg_try_advisory_lock(%s)", (_SYNC_LOCK_KEY,))
                            database_lock_acquired = cur.fetchone()[0]
                        conn.commit()
                    except Exception as e:
                        conn.rollback()
                        raise RuntimeError("Could not acquire the document sync lock.") from e

                    if not database_lock_acquired:
                        return {"status": "skipped", "reason": "A document sync is already running."}

                try:
                    results = []
                    rss_articles = self.fetcher.fetch_all_configured_rss()
                    for doc in rss_articles:
                        result = self.process_and_store_document(
                            document_id=doc["document_id"],
                            title=doc["title"],
                            raw_text=doc["raw_text"],
                            source_url=doc["source_url"],
                            source_type=doc.get("source_type", "news"),
                            source_name=doc.get("source_name"),
                            file_type=doc.get("file_type", "html"),
                            published_at=doc.get("published_at"),
                            db_conn=conn
                        )
                        if result:
                            results.append(result)

                    local_results = self.load_analytics_from_directory(
                        os.environ.get("ANALYTICS_DIR", "data/analytics"),
                        db_conn=conn
                    )
                    results.extend(local_results.get("reports", []))

                    return {
                        "status": "success",
                        "processed_documents_count": len(results),
                        "documents": results
                    }
                finally:
                    if database_lock_acquired and conn is not None:
                        try:
                            with conn.cursor() as cur:
                                cur.execute("SELECT pg_advisory_unlock(%s)", (_SYNC_LOCK_KEY,))
                                cur.fetchone()
                            conn.commit()
                        except Exception:
                            logger.exception(
                                "Could not release the sync database lock; discarding connection."
                            )
                            conn.close()
        finally:
            _SYNC_MUTEX.release()
