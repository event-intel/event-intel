"""
Unified Hybrid Search Engine with Reciprocal Rank Fusion (RRF).
Executes parallel multi-channel candidate retrieval across the single 'documents' table:
1. Dense Vector Search (HNSW Cosine Similarity via pgvector).
2. Industry & OKVED Match (Direct OKVED 2 code & category alignment).
3. Counterparty Graph & Entity Matching (B2B network links & company entities).
4. Full-Text Search (Russian linguistic tsvector / BM25).
"""

import logging
from typing import List, Dict, Any, Optional

from ..ai.embedder import Embedder
from ..database.connection import connection_lease, get_all_in_memory_documents, load_sql

logger = logging.getLogger("pipeline.search")


class HybridSearchEngine:
    """Многоканальный гибридный поисковый движок по единой таблице documents."""

    def __init__(self, db_conn=None, embedder: Optional[Embedder] = None):
        self._conn = db_conn
        self.embedder = embedder or Embedder()

    def search(
        self,
        company_profile: Dict[str, Any],
        user_query: Optional[str] = None,
        related_companies: Optional[Dict[str, Any]] = None,
        top_k: int = 20
    ) -> List[Dict[str, Any]]:
        """
        Выполняет многоканальный гибридный поиск по единой таблице documents.
        """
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

        # SQL-запрос многоканального гибридного поиска с Reciprocal Rank Fusion по единой таблице documents
        sql = load_sql("hybrid_search.sql")

        counterparties_list = related_ids if related_ids else ["__none__"]

        group_id_val = group_id or "__none__"

        with connection_lease(self._conn) as conn:
            if conn is None:
                return self._search_in_memory(company_profile, user_query, related_companies, top_k)

            try:
                with conn.cursor() as cur:
                    cur.execute(sql, (
                        query_vec_str, query_vec_str,
                        main_okved, okved_prefix,
                        main_okved, okved_prefix,
                        main_okved, okved_prefix,
                        counterparties_list, counterparties_list, group_id_val,
                        counterparties_list, counterparties_list, group_id_val,
                        query_text, query_text, query_text,
                        top_k
                    ))
                    columns = [desc[0] for desc in cur.description]
                    rows = cur.fetchall()
                    return [dict(zip(columns, row)) for row in rows]
            except Exception as e:
                logger.error("Ошибка выполнения гибридного поиска: %s", e, exc_info=True)
                conn.rollback()
                return self._search_in_memory(company_profile, user_query, related_companies, top_k)

    def _search_in_memory(
        self,
        company_profile: Dict[str, Any],
        user_query: Optional[str] = None,
        related_companies: Optional[Dict[str, Any]] = None,
        top_k: int = 20
    ) -> List[Dict[str, Any]]:
        """Автономный гибридный поиск в памяти по единой коллекции документов."""
        docs = get_all_in_memory_documents()
        if not docs:
            # Загружаем из каталога data/analytics
            from ..etl.pipeline import ETLPipeline
            p = ETLPipeline()
            res = p.load_analytics_from_directory("data/analytics")
            docs = res.get("reports", [])
            if not docs:
                docs = get_all_in_memory_documents()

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
        for doc in docs:
            searchable = f"{doc.get('title', '')} {doc.get('summary', '')} {doc.get('bank_official_stance', '')}"
            d_vec = self.embedder.embed_text(searchable[:300])

            # Косинусное сходство
            dot = sum(a * b for a, b in zip(q_vec, d_vec))
            norm_q = sum(a * a for a in q_vec) ** 0.5
            norm_d = sum(b * b for b in d_vec) ** 0.5
            sim = dot / (norm_q * norm_d) if norm_q and norm_d else 0.5

            doc_copy = dict(doc)
            doc_copy["document_id"] = doc.get("id") or doc.get("document_id")
            doc_copy["vector_similarity"] = max(0.0, min(1.0, float(sim)))
            doc_copy["okved_score"] = 0.9 if company_prefix in " ".join(doc.get("okved_codes", [])) else 0.3
            doc_okveds = set(doc.get("okved_codes", []))
            related_okveds = set(company_profile.get("related_okveds", []))
            has_graph_match = bool(doc_okveds & related_okveds) or any(
                any(code.startswith(ro[:2]) for code in doc_okveds) for ro in related_okveds if len(ro) >= 2
            )
            doc_copy["graph_score"] = 0.85 if has_graph_match else 0.0
            doc_copy["fts_score"] = 0.5
            doc_copy["rrf_score"] = (
                doc_copy["vector_similarity"] * 0.4 +
                doc_copy["okved_score"] * 0.3 +
                doc_copy["graph_score"] * 0.3
            )
            results.append(doc_copy)

        results.sort(key=lambda d: d["vector_similarity"], reverse=True)
        return results[:top_k]
