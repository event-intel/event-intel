"""
ETL Pipeline Orchestrator for Business News and Bank Analytics Ingestion.
Coordinates fetching, cleaning, chunking, LLM entity extraction, embedding,
and PostgreSQL storage.
"""

import logging
from typing import Dict, Any, List, Optional
from datetime import datetime, timezone

from .cleaner import clean_text, compute_content_hash, chunk_text
from .fetcher import NewsFetcher, AlfaMagazineParser
from .llm_service import extract_document_metadata, generate_embedding
from .database import (
    get_db_connection,
    upsert_raw_document,
    insert_document_chunk,
    upsert_bank_analytics_report
)

logger = logging.getLogger("etl.pipeline")


class ETLPipeline:
    """Оркестратор конвейера извлечения, обогащения и сохранения новостей и аналитики."""

    def __init__(self, db_conn=None):
        self._conn = db_conn
        self.fetcher = NewsFetcher()
        self.magazine_parser = AlfaMagazineParser()

    def get_connection(self):
        if self._conn is None or self._conn.closed:
            self._conn = get_db_connection()
        return self._conn

    def process_and_store_document(
        self,
        document_id: str,
        title: str,
        raw_text: str,
        source_url: str,
        source_type: str = "news",
        source_name: Optional[str] = None
    ) -> Dict[str, Any]:
        """
        Полный цикл обработки одного документа:
        1. Очистка и дедупликация через хеш.
        2. LLM-анализ: саммари, теги, сущности, коды ОКВЭД, сигналы.
        3. Векторизация документа и семантических чанков.
        4. Запись в raw_documents, document_chunks и (при необходимости) bank_analytics_reports.
        """
        conn = self.get_connection()
        cleaned_text = clean_text(raw_text)
        content_hash = compute_content_hash(title, cleaned_text)

        source_label = source_name or ("Центр аналитики Альфа-Банка" if source_type == "bank_analytics" else "Деловые новости")

        # LLM обогащение
        metadata, tokens_used = extract_document_metadata(title, cleaned_text)
        summary = metadata["summary"]
        keywords = metadata["keywords"]
        category = metadata["category"]
        okved_codes = metadata["okved_codes"]
        entities = metadata["entities"]
        sentiment = metadata["sentiment"]
        urgency = metadata["urgency"]

        # Векторизация заголовка и аннотации
        semantic_header = (
            f"Заголовок: {title}. "
            f"Резюме: {summary}. "
            f"Отрасль: {category}. "
            f"ОКВЭД: {', '.join(okved_codes)}. "
            f"Теги: {', '.join(keywords)}"
        )
        doc_embedding = generate_embedding(semantic_header)

        # Сохранение документа
        saved_id = upsert_raw_document(
            conn=conn,
            document_id=document_id,
            source_type=source_type,
            source_name=source_label,
            title=title,
            summary=summary,
            raw_text=cleaned_text,
            keywords=keywords,
            category=category,
            okved_codes=okved_codes,
            entities=entities,
            sentiment=sentiment,
            urgency=urgency,
            source_url=source_url,
            content_hash=content_hash,
            embedding=doc_embedding
        )

        # Чанкование и сохранение фрагментов для RAG
        chunks = chunk_text(cleaned_text, max_chunk_chars=1000, overlap_chars=120)
        chunk_ids = []
        for ch in chunks:
            ch_text = ch["chunk_text"]
            ch_embedding = generate_embedding(ch_text)
            chunk_id = insert_document_chunk(
                conn=conn,
                document_id=saved_id,
                chunk_index=ch["chunk_index"],
                chunk_text=ch_text,
                embedding=ch_embedding,
                section_title=title,
                metadata={"tokens": ch["char_count"] // 4}
            )
            chunk_ids.append(chunk_id)

        # Если это аналитика банка, также пополняем специализированную таблицу экспертизы
        report_id = None
        if source_type in ("bank_analytics", "macro_report"):
            parsed_mag = self.magazine_parser.parse_analytics_text(title, cleaned_text, source_url)
            report_id = upsert_bank_analytics_report(
                conn=conn,
                report_title=title,
                release_date=datetime.now(timezone.utc).strftime("%Y-%m-%d"),
                topic=parsed_mag["topic"],
                analytics_type=parsed_mag.get("analytics_type", "MACRO_MONETARY"),
                macro_indicators=parsed_mag["macro_indicators"],
                bank_official_stance=parsed_mag["bank_official_stance"],
                recommended_banking_products=parsed_mag["recommended_banking_products"],
                key_findings=parsed_mag.get("key_findings", summary),
                document_id=saved_id,
                embedding=doc_embedding
            )

        logger.info(f"[{source_type.upper()}] Обработан документ '{title}' -> ID: {saved_id}, чанков: {len(chunks)}")
        return {
            "document_id": saved_id,
            "title": title,
            "category": category,
            "okved_codes": okved_codes,
            "chunks_count": len(chunks),
            "bank_report_id": report_id,
            "tokens_consumed": tokens_used
        }

    def process_txt_news_file(self, file_path: str) -> Optional[Dict[str, Any]]:
        """Парсит и сохраняет отдельный новостной файл с расширением .txt."""
        doc = self.fetcher.fetch_from_txt_file(file_path)
        if not doc:
            return None
        return self.process_and_store_document(
            document_id=doc["document_id"],
            title=doc["title"],
            raw_text=doc["raw_text"],
            source_url=doc["source_url"],
            source_type=doc.get("source_type", "news"),
            source_name=doc.get("source_name")
        )

    def process_txt_news_directory(self, dir_path: str) -> List[Dict[str, Any]]:
        """Парсит все файлы новостей с расширением .txt из указанного каталога."""
        docs = self.fetcher.fetch_from_txt_directory(dir_path)
        results = []
        for doc in docs:
            res = self.process_and_store_document(
                document_id=doc["document_id"],
                title=doc["title"],
                raw_text=doc["raw_text"],
                source_url=doc["source_url"],
                source_type=doc.get("source_type", "news"),
                source_name=doc.get("source_name")
            )
            results.append(res)
        return results

    def load_analytics_from_directory(self, dir_path: str = "data/analytics", delete_seeds: bool = True) -> Dict[str, Any]:
        """
        Удаляет статические seed-новости и наполняет bank_analytics_reports реальными отчетами из data/analytics.
        """
        import os
        conn = self.get_connection()

        # 1. Удаление старых seed-записей
        if delete_seeds and conn is not None:
            try:
                with conn.cursor() as cur:
                    cur.execute("DELETE FROM bank_analytics_reports WHERE id::text LIKE 'a0000001-%';")
                conn.commit()
                logger.info("Старые статические seed-новости удалены из bank_analytics_reports.")
            except Exception as e:
                logger.warning(f"Ошибка при очистке старых seed-записей: {e}")
                conn.rollback()

        if not os.path.exists(dir_path):
            dir_path = os.path.join("..", dir_path)

        parsed_reports = []
        if os.path.exists(dir_path):
            for file in sorted(os.listdir(dir_path)):
                if file.endswith(".txt") and not file.startswith("."):
                    file_path = os.path.join(dir_path, file)
                    report = self.magazine_parser.parse_analytics_file(file_path)
                    if report:
                        # Векторизация и сохранение в БД
                        emb_text = f"{report['title']}. {report['key_findings']}. {report['bank_official_stance']}"
                        embedding = generate_embedding(emb_text)
                        
                        report_id = upsert_bank_analytics_report(
                            conn=conn,
                            report_title=report["title"],
                            release_date=report["release_date"],
                            topic=report["topic"],
                            analytics_type=report["analytics_type"],
                            macro_indicators=report["macro_indicators"],
                            bank_official_stance=report["bank_official_stance"],
                            recommended_banking_products=report["recommended_banking_products"],
                            key_findings=report["key_findings"],
                            sector_outlook=report.get("sector_outlook"),
                            embedding=embedding
                        )
                        report["id"] = report_id
                        parsed_reports.append(report)

        return {
            "status": "success",
            "seed_news_deleted": delete_seeds,
            "parsed_reports_count": len(parsed_reports),
            "reports": parsed_reports
        }

    def run_full_sync(self, include_synthetic: bool = True) -> Dict[str, Any]:
        """Запускает опрос источников, внешних лент и загрузку аналитики."""
        results = []

        # 1. Загрузка из внешних RSS (если доступны)
        rss_articles = self.fetcher.fetch_all_configured_rss()
        for doc in rss_articles:
            res = self.process_and_store_document(
                document_id=doc["document_id"],
                title=doc["title"],
                raw_text=doc["raw_text"],
                source_url=doc["source_url"],
                source_type=doc.get("source_type", "news"),
                source_name=doc.get("source_name")
            )
            results.append(res)

        # 2. Загрузка реальных новостей из каталога .txt
        if not results:
            real_news = self.fetcher.fetch_from_txt_directory("data/analytics")
            for doc in real_news:
                res = self.process_and_store_document(
                    document_id=doc["document_id"],
                    title=doc["title"],
                    raw_text=doc["raw_text"],
                    source_url=doc["source_url"],
                    source_type="news",
                    source_name=doc.get("source_name")
                )
                results.append(res)

        return {
            "status": "success",
            "processed_documents_count": len(results),
            "documents": results
        }
