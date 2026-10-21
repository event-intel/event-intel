"""
Hybrid Search Module combining Dense Vector Similarity, OKVED / Working Area Match,
B2B Counterparty Graph Relations, and Full-Text Lexical Search.
"""

import os
import json
import logging
from typing import List, Dict, Any, Optional

from .embedder import Embedder

logger = logging.getLogger("pipeline.search")


class HybridSearchEngine:
    """
    Интеллектуальный гибридный поисковый движок.
    Объединяет:
    1. Векторный семантический поиск (pgvector HNSW / cosine distance).
    2. Поиск по сфере деятельности (коды ОКВЭД, отраслевые теги).
    3. Поиск по графу контрагентов (группа компаний, платежи, связанные лица).
    4. Лексический полнотекстовый поиск (BM25 / tsvector).
    """

    def __init__(self, db_conn=None, embedder: Optional[Embedder] = None):
        self._conn = db_conn
        self.embedder = embedder or Embedder()

    def set_connection(self, conn):
        self._conn = conn

    def search(
        self,
        company_profile: Dict[str, Any],
        user_query: Optional[str] = None,
        related_companies: Optional[Dict[str, Any]] = None,
        top_k: int = 25
    ) -> List[Dict[str, Any]]:
        """
        Выполняет многоканальный гибридный поиск документов для заданной компании.
        Принимает профиль компании и граф связанных компаний, полученный от Go-бэкенда через gRPC.
        """
        if not self._conn:
            return self._search_in_memory(company_profile, user_query, related_companies, top_k)

        synthetic_u = company_profile.get("synthetic_u", "")
        group_id = company_profile.get("group_id", "")
        main_okved = company_profile.get("main_okved_code", "")
        okved_prefix = main_okved.split(".")[0] if main_okved else ""
        
        # Интеграция связей из бэкенда (gRPC)
        related_ids = []
        if related_companies:
            related_ids = related_companies.get("all_related_ids", [])
        if not related_ids:
            related_ids = company_profile.get("top_counterparty_ids", [])

        # Формируем семантический контекст компании или поисковый запрос пользователя
        query_text = user_query if user_query else (
            f"Отрасль: {company_profile.get('main_okved_name', '')}. "
            f"ОКВЭД: {main_okved}. "
            f"Регион: {company_profile.get('region', '')}. "
            f"Продукты: {'кредит ' if company_profile.get('has_loan') else ''}"
            f"{'депозит ' if company_profile.get('has_deposit') else ''}"
            f"{'факторинг ' if company_profile.get('has_factoring') else ''}"
            f"{'ВЭД ' if company_profile.get('fts_flag') else ''}"
        )
        query_vec = self.embedder.embed_text(query_text)
        query_vec_str = "[" + ",".join(f"{x:.6f}" for x in query_vec) + "]"

        # SQL-запрос многоканального гибридного поиска с Reciprocal Rank Fusion
        sql = """
        WITH
        -- 1. Канал векторного поиска (Dense)
        vector_candidates AS (
            SELECT
                d.document_id,
                1 - (d.embedding <=> %s::vector) AS vector_similarity,
                ROW_NUMBER() OVER (ORDER BY d.embedding <=> %s::vector ASC) AS rank_vec
            FROM raw_documents d
            WHERE d.embedding IS NOT NULL
            LIMIT 50
        ),
        -- 2. Канал сферы деятельности (ОКВЭД и отрасль)
        okved_candidates AS (
            SELECT
                d.document_id,
                CASE
                    WHEN %s = ANY(d.okved_codes) THEN 1.0
                    WHEN EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%') THEN 0.75
                    ELSE 0.3
                END AS okved_score,
                ROW_NUMBER() OVER (
                    ORDER BY (
                        CASE
                            WHEN %s = ANY(d.okved_codes) THEN 1.0
                            WHEN EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%') THEN 0.75
                            ELSE 0.3
                        END
                    ) DESC, d.published_at DESC
                ) AS rank_okved
            FROM raw_documents d
            WHERE %s = ANY(d.okved_codes)
               OR EXISTS (SELECT 1 FROM unnest(d.okved_codes) code WHERE code LIKE %s || '%%')
               OR d.category ILIKE '%%Макроэкономика%%'
            LIMIT 50
        ),
        -- 3. Канал графа связанных контрагентов и группы компаний
        graph_candidates AS (
            SELECT
                d.document_id,
                1.0 AS graph_score,
                ROW_NUMBER() OVER (ORDER BY d.published_at DESC) AS rank_graph
            FROM raw_documents d
            WHERE
                -- Упоминание контрагентов компании в извлеченных сущностях
                d.entities->'companies' ?| %s::text[]
                OR d.raw_text ILIKE '%%' || %s || '%%'
            LIMIT 50
        ),
        -- 4. Канал полнотекстового поиска (BM25 / tsvector)
        fts_candidates AS (
            SELECT
                d.document_id,
                ts_rank_cd(d.tsv_content, plainto_tsquery('russian', %s)) AS fts_score,
                ROW_NUMBER() OVER (ORDER BY ts_rank_cd(d.tsv_content, plainto_tsquery('russian', %s)) DESC) AS rank_fts
            FROM raw_documents d
            WHERE d.tsv_content @@ plainto_tsquery('russian', %s)
            LIMIT 50
        ),
        -- 5. Объединение по формуле Reciprocal Rank Fusion (RRF)
        all_doc_ids AS (
            SELECT document_id FROM vector_candidates
            UNION
            SELECT document_id FROM okved_candidates
            UNION
            SELECT document_id FROM graph_candidates
            UNION
            SELECT document_id FROM fts_candidates
        )
        SELECT
            d.document_id,
            d.source_type,
            d.source_name,
            d.title,
            d.summary,
            d.raw_text,
            d.category,
            d.okved_codes,
            d.entities,
            d.sentiment,
            d.urgency,
            d.source_url,
            d.published_at,
            COALESCE(vc.vector_similarity, 0.0) AS vector_similarity,
            COALESCE(oc.okved_score, 0.0) AS okved_score,
            COALESCE(gc.graph_score, 0.0) AS graph_score,
            COALESCE(fc.fts_score, 0.0) AS fts_score,
            -- RRF Score: k = 60
            (
                COALESCE(1.0 / (60.0 + vc.rank_vec), 0.0) * 1.5 +
                COALESCE(1.0 / (60.0 + oc.rank_okved), 0.0) * 1.2 +
                COALESCE(1.0 / (60.0 + gc.rank_graph), 0.0) * 2.0 +
                COALESCE(1.0 / (60.0 + fc.rank_fts), 0.0) * 1.0
            ) AS rrf_score
        FROM all_doc_ids a
        JOIN raw_documents d ON d.document_id = a.document_id
        LEFT JOIN vector_candidates vc ON vc.document_id = a.document_id
        LEFT JOIN okved_candidates oc ON oc.document_id = a.document_id
        LEFT JOIN graph_candidates gc ON gc.document_id = a.document_id
        LEFT JOIN fts_candidates fc ON fc.document_id = a.document_id
        ORDER BY rrf_score DESC
        LIMIT %s;
        """

        counterparties_list = related_ids if related_ids else ["__none__"]

        try:
            with self._conn.cursor() as cur:
                cur.execute(sql, (
                    query_vec_str, query_vec_str,
                    main_okved, okved_prefix,
                    main_okved, okved_prefix,
                    main_okved, okved_prefix,
                    counterparties_list,
                    group_id or "__none__",
                    query_text, query_text, query_text,
                    top_k
                ))
                columns = [desc[0] for desc in cur.description]
                rows = cur.fetchall()
                results = [dict(zip(columns, row)) for row in rows]
                return results
        except Exception as e:
            logger.error(f"Ошибка выполнения гибридного поиска: {e}")
            # Откат транзакции при ошибке
            if self._conn:
                self._conn.rollback()
            return self._search_in_memory(company_profile, user_query, related_companies, top_k)

    def _search_in_memory(
        self,
        company_profile: Dict[str, Any],
        user_query: Optional[str] = None,
        related_companies: Optional[Dict[str, Any]] = None,
        top_k: int = 25
    ) -> List[Dict[str, Any]]:
        """Автономный гибридный поиск в памяти для тестирования без активного подключения к БД."""
        from ..etl.fetcher import NewsFetcher
        fetcher = NewsFetcher()
        news = fetcher.fetch_from_txt_directory("data/analytics")
        if not news:
            news = [
                {
                    "document_id": "doc_fallback_01",
                    "title": "Совет директоров Банка России сохранил ключевую ставку на уровне 14,0%",
                    "raw_text": "Совет директоров Банка России 11 сентября 2026 года принял решение сохранить ключевую ставку на уровне 14,00% годовых. Проинфляционные риски остаются существенными.",
                    "summary": "ЦБ РФ оставил ставку 14,0%, указав на жесткие денежно-кредитные условия.",
                    "source_name": "Банк России",
                    "category": "Макроэкономика",
                    "published_at": "2026-09-11T13:30:00Z"
                },
                {
                    "document_id": "doc_fallback_02",
                    "title": "Рынок труда и промышленность демонстрируют рост издержек на заработную плату",
                    "raw_text": "Дефицит кадров в строительстве, машиностроении и металлургии вынуждает компании повышать оклады и внедрять автоматизацию.",
                    "summary": "Рост заработных плат стимулирует спрос на автоматизацию и лизинг техники.",
                    "source_name": "Росстат",
                    "category": "Промышленность",
                    "published_at": "2026-09-07T10:00:00Z"
                }
            ]

        company_okved = company_profile.get("main_okved_code", "")
        company_prefix = company_okved.split(".")[0] if company_okved else ""
        query_text = user_query or company_profile.get("main_okved_name", "")
        q_vec = self.embedder.embed_text(query_text)
        
        related_ids = set()
        if related_companies:
            related_ids = set(related_companies.get("all_related_ids", []))
        if not related_ids:
            related_ids = set(company_profile.get("top_counterparty_ids", []))

        results = []
        for doc in news:
            d_vec = self.embedder.embed_text(doc["title"] + " " + doc["raw_text"][:200])
            # Cosine similarity
            dot = sum(a * b for a, b in zip(q_vec, d_vec))
            norm_q = sum(a * a for a in q_vec) ** 0.5
            norm_d = sum(b * b for b in d_vec) ** 0.5
            sim = dot / (norm_q * norm_d) if norm_q and norm_d else 0.5

            doc_copy = dict(doc)
            doc_copy["vector_similarity"] = max(0.0, min(1.0, float(sim)))
            doc_copy["okved_score"] = 0.8 if company_prefix in doc["raw_text"] else 0.2
            doc_copy["graph_score"] = 0.0
            doc_copy["fts_score"] = 0.5
            results.append(doc_copy)

        results.sort(key=lambda d: d["vector_similarity"], reverse=True)
        return results[:top_k]
