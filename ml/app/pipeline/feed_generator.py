"""
End-to-End ML Pipeline: Hybrid Search + Feature Ranking + Multi-step Agentic RAG.
Orchestrates client context retrieval, hybrid search, feature engineering,
Alfa-Bank knowledge integration, self-verification, and database persistence.
"""

import os
import time
import json
import uuid
import logging
from concurrent.futures import ThreadPoolExecutor, as_completed, TimeoutError as FuturesTimeoutError
from typing import Dict, Any, List, Optional, Tuple

from ..clients.company_client import BackendCompanyClient
from ..ai.embedder import Embedder
from ..ai.reasoner import InsightReasoner
from ..search.hybrid_search import HybridSearchEngine
from ..search.reranker import FeatureRanker
from ..search.bank_retriever import BankAnalyticsRetriever
from .context import ClientContextExtractor
from ..database.connection import get_thread_connection, get_all_in_memory_documents, load_sql

logger = logging.getLogger("pipeline.agent_generator")

# Жёсткий потолок LLM-генераций на один запрос: каждая генерация — отдельный
# вызов LLM (10-90с). Раньше Go запрашивал top_n=21 → 21 вызов подряд → 504.
DEFAULT_MAX_TOP_N_INSIGHTS = 5

# Бюджет всего запроса ленты на стороне ML (сек). Документы, не успевшие
# сгенерироваться до дедлайна, пропускаются: лучше вернуть 3 из 5 инсайтов
# вовремя, чем все 5 — но после таймаута Go (504, лента вообще не показывается).
DEFAULT_FEED_BUDGET_SECONDS = 70.0


def feed_budget_seconds() -> float:
    try:
        value = float(os.environ.get("FEED_GENERATION_BUDGET", "") or DEFAULT_FEED_BUDGET_SECONDS)
    except ValueError:
        return DEFAULT_FEED_BUDGET_SECONDS
    return value if value >= 10.0 else 10.0


class CompanyNotFoundError(Exception):
    """Компании нет в БД бэкенда — НЕ то же самое, что «нет документов».
    Отдельный тип позволяет gRPC-слою вернуть NOT_FOUND, а фронтенду —
    показать «компания не найдена» вместо пустой ленты."""


class TracePersistenceError(RuntimeError):
    """Raised when an execution trace cannot be persisted."""


def make_insight_id(company_id: str, document_id: str) -> str:
    company_id = company_id.strip()
    document_id = document_id.strip()
    if not company_id or not document_id:
        raise ValueError("company_id and document_id are required for insight identity")
    identity = f"event-intel:insight:{company_id}:{document_id}"
    return str(uuid.uuid5(uuid.NAMESPACE_URL, identity))


class PersonalizedInsightPipeline:
    """
    Основной пайплайн персонализации корпоративных новостных инсайтов.
    Реализует требования хакатона Альфа-Банка:
    - Запрос профиля компании и графа связанных лиц у Core Go Backend через gRPC
    - Гибридный поиск (векторный + ОКВЭД + граф контрагентов + BM25)
    - Ранжирование по признакам (Feature Engineering: чувствительность продуктов, масштаб, затухание)
    - Агентная логика (Планирование -> Инструменты -> Контекст -> Самопроверка)
    - Обязательный аудит и трассировка (Agent Execution Traces)
    """

    def __init__(self, db_conn=None):
        self._conn = db_conn
        self.company_client = BackendCompanyClient()
        self.embedder = Embedder()
        self.search_engine = HybridSearchEngine(self._conn, self.embedder)
        self.ranker = FeatureRanker()
        self.extractor = ClientContextExtractor()
        self.bank_retriever = BankAnalyticsRetriever(self._conn)
        self.reasoner = InsightReasoner()

    def get_connection(self):
        # Строго thread-local: экземпляр пайплайна один (создан в server.py /
        # grpc_server.py), а вызовы приходят из разных потоков gRPC-пула.
        # Разделяемый self._conn вызывал гонки транзакций между воркерами.
        conn = get_thread_connection()
        if conn is not None and conn is not self._conn:
            # Только для обратной совместимости отладочных обращений к self._conn.
            self._conn = conn
        return conn

    def fetch_company_profile(self, company_id: str) -> Optional[Dict[str, Any]]:
        """Запрашивает профиль компании у Go-бэкенда через gRPC-клиент."""
        return self.company_client.get_company_profile(company_id)

    def fetch_bank_reports(self) -> List[Dict[str, Any]]:
        """Загружает актуальные аналитические отчеты Альфа-Банка для синергии ранжирования."""
        with connection_lease(self._conn) as conn:
            if conn is None:
                return self._bank_reports_in_memory()

            try:
                with conn.cursor() as cur:
                    cur.execute(load_sql("fetch_bank_reports.sql"))
                    cols = [desc[0] for desc in cur.description]
                    return [dict(zip(cols, row)) for row in cur.fetchall()]
            except Exception as e:
                logger.warning("Could not load bank reports from PostgreSQL: %s", e, exc_info=True)
                conn.rollback()

            return self._bank_reports_in_memory()

    @staticmethod
    def _bank_reports_in_memory() -> List[Dict[str, Any]]:
        return [
            {
                "id": doc.get("id"),
                "report_title": doc.get("title"),
                "topic": doc.get("analytics_type"),
                "macro_indicators": doc.get("macro_indicators", {}),
                "bank_official_stance": doc.get("bank_official_stance"),
                "recommended_banking_products": doc.get("recommended_banking_products", [])
            }
            for doc in get_all_in_memory_documents()
            if doc.get("source_type") == "bank_analytics"
        ][:10]

    def record_trace(
        self,
        company_id: str,
        insight_id: Optional[str],
        user_query: Optional[str],
        step_number: int,
        agent_role: str,
        model_name: str,
        input_state: Dict[str, Any],
        output_state: Dict[str, Any],
        tokens_consumed: int,
        execution_time_ms: int,
        cited_document_ids: List[str] = None
    ) -> str:
        """Сохраняет пошаговую трассировку выполнения агентной логики в таблицу agent_execution_traces."""
        trace_id = str(uuid.uuid4())
        try:
            with connection_lease(self._conn) as conn:
                if conn is None:
                    raise TracePersistenceError(
                        "Database is unavailable; execution trace was not saved."
                    )

                with conn.cursor() as cur:
                    cur.execute(load_sql("insert_agent_trace.sql"), (
                        trace_id,
                        insight_id,
                        company_id,
                        user_query,
                        step_number,
                        agent_role,
                        model_name,
                        json.dumps(input_state, ensure_ascii=False),
                        json.dumps(output_state, ensure_ascii=False),
                        cited_document_ids or [],
                        tokens_consumed,
                        execution_time_ms
                    ))
                    conn.commit()
                    return trace_id
        except TracePersistenceError:
            raise
        except Exception as e:
            logger.error("Не удалось записать трассировку: %s", e, exc_info=True)
            raise TracePersistenceError("Execution trace could not be saved.") from e

    def save_insight_to_db(
        self,
        company_id: str,
        document_id: str,
        insight_data: Dict[str, Any],
        relevance_score: float,
        ranking_features: Dict[str, float],
        model_used: str,
        agent_trace_id: str
    ) -> str:
        """ML не сохраняет инсайты в свою БД, они возвращаются по gRPC и персистятся в Backend DB."""
        return str(uuid.uuid4())

    def run_personalized_feed_generation(
        self,
        company_id: str,
        user_query: Optional[str] = None,
        top_n_insights: int = 3,
        offset: int = 0
    ) -> Dict[str, Any]:
        """
        Сквозной запуск пайплайна формирования персональной ленты инсайтов:
        1. Профиль компании -> Контекст.
        2. Гибридный поиск -> Пул кандидатов.
        3. Ранжирование по признакам -> Top-K самых влиятельных новостей.
        4. Агентная генерация инсайтов и позиций банка по каждой ключевой новости.
        5. Полная трассировка всех шагов.
        """
        start_time = time.time()
        if top_n_insights <= 0:
            raise ValueError("top_n_insights must be positive")
        if offset < 0:
            raise ValueError("offset must be non-negative")

        max_top_n = DEFAULT_MAX_TOP_N_INSIGHTS
        try:
            max_top_n = int(os.environ.get("MAX_TOP_N_INSIGHTS", "") or DEFAULT_MAX_TOP_N_INSIGHTS)
        except ValueError:
            pass
        if max_top_n < 1:
            max_top_n = DEFAULT_MAX_TOP_N_INSIGHTS
        if top_n_insights > max_top_n:
            logger.info("top_n_insights %d capped to %d to keep latency within budget", top_n_insights, max_top_n)
            top_n_insights = max_top_n
        window_size = offset + top_n_insights

        # Шаг 1: Загрузка профиля компании и связей у бэкенда через gRPC
        company = self.fetch_company_profile(company_id)
        if not company:
            raise CompanyNotFoundError(f"Компания {company_id} не найдена.")

        related_companies = self.company_client.get_related_companies(company_id)
        company_context_str = self.extractor.format_company_context(company)

        # Шаг 2: Гибридный поиск кандидатов (с учетом графа связей из бэкенда)
        candidate_docs = self.search_engine.search(
            company_profile=company,
            user_query=user_query,
            related_companies=related_companies,
            top_k=max(20, window_size)
        )

        bank_reports = self.fetch_bank_reports()

        # Шаг 3: Feature Engineering и Ранжирование
        ranked_docs = self.ranker.rank_documents(
            documents=candidate_docs,
            company=company,
            bank_reports=bank_reports,
            top_k=window_size
        )[offset:window_size]

        insights = []
        traces = []
        failed_docs = []

        # Шаг 4: Агентная генерация для Top новостей (параллельно через ThreadPoolExecutor)
        from concurrent.futures import ThreadPoolExecutor

        def _process_one_doc(item):
            idx, doc = item
            doc_id = doc.get("document_id")
            if not isinstance(doc_id, str) or not doc_id.strip():
                raise ValueError("document_id is required for insight identity")
            step_start = time.time()

            bank_stance = self.bank_retriever.retrieve_relevant_bank_stance(
                news_title=doc.get("title", ""),
                news_text=doc.get("raw_text") or doc.get("summary", ""),
                category=doc.get("category", "")
            )

            insight_data, tokens, trace_meta = self.reasoner.generate_insight(
                company_context_str=company_context_str,
                company_profile=company,
                document=doc,
                bank_stance=bank_stance,
                ranking_features=doc.get("ranking_features")
            )

            step_elapsed = int((time.time() - step_start) * 1000)

            trace_id = self.record_trace(
                company_id=company_id,
                insight_id=None,
                user_query=user_query,
                step_number=idx,
                agent_role="personalization_agent",
                model_name=trace_meta.get("model_used", "alfa-agent"),
                input_state={"document_id": doc_id, "ranking_score": doc.get("relevance_score")},
                output_state={"insight_title": insight_data.get("title"), "verified": trace_meta.get("verification_passed")},
                tokens_consumed=tokens,
                execution_time_ms=step_elapsed,
                cited_document_ids=[doc_id]
            )

            insight_id = make_insight_id(company_id, doc_id)
            insight_data["id"] = insight_id
            insight_data["document_id"] = doc_id
            insight_data["relevance_score"] = doc.get("relevance_score")
            insight_data["ranking_features"] = doc.get("ranking_features")
            insight_data["trace_id"] = trace_id
            insight_data["messages"] = []
            return insight_data, trace_id

        def _safe_process_one_doc(item):
            # Отказ одного документа (сбой LLM, битый JSON) не должен ронять
            # весь запрос ленты — пропускаем и отдаём остальные.
            try:
                return _process_one_doc(item)
            except Exception as e:
                doc_id = item[1].get("document_id") if len(item) > 1 else "?"
                logger.error("Insight generation failed for document %s: %s", doc_id, e)
                failed_docs.append(str(doc_id))
                return None

        if ranked_docs:
            workers = min(len(ranked_docs), 4)
            budget = feed_budget_seconds()
            executor = ThreadPoolExecutor(max_workers=workers)
            futures = {
                executor.submit(_safe_process_one_doc, item): item
                for item in enumerate(ranked_docs, start=1)
            }
            results_by_index: Dict[int, Optional[Tuple[Dict[str, Any], str]]] = {}
            timed_out = False
            try:
                # as_completed с общим дедлайном: результаты собираем по мере готовности,
                # порядок итоговой ленты восстанавливаем по исходному ранжированию.
                for future in as_completed(futures, timeout=budget):
                    idx = futures[future][0]
                    results_by_index[idx] = future.result()
            except FuturesTimeoutError:
                timed_out = True
                for future, item in futures.items():
                    if item[0] not in results_by_index:
                        doc_id = item[1].get("document_id") if len(item) > 1 else "?"
                        failed_docs.append(str(doc_id))
                logger.warning(
                    "Feed budget %.0fs exhausted: %d/%d documents skipped to keep the response bounded",
                    budget, len(failed_docs), len(ranked_docs)
                )
            finally:
                # Не ждём зависшие генерации: их результаты уже не попадут в ответ.
                executor.shutdown(wait=False, cancel_futures=True)

            for idx in sorted(results_by_index):
                item = results_by_index[idx]
                if item is None:
                    continue
                ins, tr = item
                insights.append(ins)
                traces.append(tr)

        if failed_docs and not timed_out:
            logger.warning("Feed generation: %d/%d documents failed and were skipped: %s",
                           len(failed_docs), len(ranked_docs), failed_docs)

        total_elapsed_ms = int((time.time() - start_time) * 1000)

        return {
            "status": "success",
            "company_id": company_id,
            "company_name": company.get("main_okved_name"),
            "revenue": company.get("revenue_company"),
            "insights_count": len(insights),
            "insights": insights,
            "traces": traces,
            "execution_time_ms": total_elapsed_ms
        }