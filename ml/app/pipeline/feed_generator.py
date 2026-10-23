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
from typing import Dict, Any, List, Optional, Tuple

from ..clients.company_client import BackendCompanyClient
from ..ai.embedder import Embedder
from ..ai.reasoner import InsightReasoner
from ..search.hybrid_search import HybridSearchEngine
from ..search.reranker import FeatureRanker
from ..search.bank_retriever import BankAnalyticsRetriever
from .context import ClientContextExtractor
from ..database.connection import get_db_connection, get_all_in_memory_documents, load_sql

logger = logging.getLogger("pipeline.agent_generator")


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
        if self._conn is None or (hasattr(self._conn, "closed") and self._conn.closed):
            self._conn = get_db_connection()
            if self._conn:
                self.search_engine.set_connection(self._conn)
                self.bank_retriever.set_connection(self._conn)
        return self._conn

    def fetch_company_profile(self, company_id: str) -> Optional[Dict[str, Any]]:
        """Запрашивает профиль компании у Go-бэкенда через gRPC-клиент."""
        return self.company_client.get_company_profile(company_id)

    def fetch_insight_chat_context(
        self,
        company_id: str,
        insight_id: str
    ) -> Tuple[Dict[str, Any], List[Dict[str, str]]]:
        """Загружает инсайт и историю диалога, принадлежащие компании."""
        conn = self.get_connection()
        if conn is None:
            raise RuntimeError("Хранилище истории чата недоступно.")

        try:
            with conn.cursor() as cur:
                cur.execute(
                    load_sql("fetch_personalized_insight_for_chat.sql"),
                    (insight_id, company_id)
                )
                row = cur.fetchone()
                if row is None:
                    conn.rollback()
                    raise LookupError("Инсайт не найден для указанной компании.")

                columns = [description[0] for description in cur.description]
                insight = dict(zip(columns, row))

                cur.execute(load_sql("fetch_insight_chat_history.sql"), (insight_id,))
                history = [
                    {"question": question, "answer": answer}
                    for question, answer in cur.fetchall()
                ]

            conn.rollback()
            return insight, history
        except LookupError:
            raise
        except Exception as e:
            conn.rollback()
            logger.error(f"Не удалось загрузить контекст чата: {e}")
            raise RuntimeError("Не удалось загрузить контекст чата.") from e

    def save_insight_chat_exchange(
        self,
        insight_id: str,
        question: str,
        answer: str
    ) -> None:
        """Сохраняет завершенную пару вопрос/ответ для инсайта."""
        conn = self.get_connection()
        if conn is None:
            raise RuntimeError("Хранилище истории чата недоступно.")

        try:
            with conn.cursor() as cur:
                cur.execute(
                    load_sql("insert_insight_chat_message.sql"),
                    (insight_id, question, answer)
                )
            conn.commit()
        except Exception as e:
            conn.rollback()
            logger.error(f"Не удалось сохранить историю чата: {e}")
            raise RuntimeError("Не удалось сохранить историю чата.") from e

    def fetch_bank_reports(self) -> List[Dict[str, Any]]:
        """Загружает актуальные аналитические отчеты Альфа-Банка для синергии ранжирования."""
        conn = self.get_connection()
        if conn is not None:
            sql = load_sql("fetch_bank_reports.sql")
            try:
                with conn.cursor() as cur:
                    cur.execute(sql)
                    cols = [desc[0] for desc in cur.description]
                    return [dict(zip(cols, row)) for row in cur.fetchall()]
            except Exception:
                conn.rollback()

        # Если база недоступна, берем из in-memory документов documents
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
        conn = self.get_connection()
        trace_id = str(uuid.uuid4())
        if conn is None:
            return trace_id

        sql = load_sql("insert_agent_trace.sql")
        try:
            with conn.cursor() as cur:
                cur.execute(sql, (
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
        except Exception as e:
            logger.warning(f"Не удалось записать трассировку: {e}")
            conn.rollback()
            return trace_id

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
        """Сохраняет сформированный инсайт в personalized_insights."""
        conn = self.get_connection()
        insight_id = str(uuid.uuid4())
        if conn is None:
            return insight_id
        sql = load_sql("insert_personalized_insight.sql")
        try:
            with conn.cursor() as cur:
                cur.execute(sql, (
                    insight_id,
                    company_id,
                    document_id,
                    insight_data.get("title", "Бизнес-инсайт"),
                    insight_data.get("event_facts", ""),
                    insight_data.get("relevance_reason", ""),
                    insight_data.get("potential_risks", ""),
                    insight_data.get("potential_opportunities", ""),
                    insight_data.get("alfa_bank_position", ""),
                    json.dumps(insight_data.get("recommended_actions", []), ensure_ascii=False),
                    json.dumps(insight_data.get("bank_product_offers", []), ensure_ascii=False),
                    json.dumps(insight_data.get("sources_grounding", []), ensure_ascii=False),
                    relevance_score,
                    json.dumps(ranking_features, ensure_ascii=False),
                    model_used,
                    agent_trace_id
                ))
                conn.commit()
                return insight_id
        except Exception as e:
            logger.error(f"Ошибка сохранения инсайта: {e}")
            conn.rollback()
            return insight_id

    def run_personalized_feed_generation(
        self,
        company_id: str,
        user_query: Optional[str] = None,
        top_n_insights: int = 3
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

        # Шаг 1: Загрузка профиля компании и связей у бэкенда через gRPC
        company = self.fetch_company_profile(company_id)
        if not company:
            return {"status": "error", "message": f"Компания {company_id} не найдена."}

        related_companies = self.company_client.get_related_companies(company_id)
        company_context_str = self.extractor.format_company_context(company)

        # Шаг 2: Гибридный поиск кандидатов (с учетом графа связей из бэкенда)
        candidate_docs = self.search_engine.search(
            company_profile=company,
            user_query=user_query,
            related_companies=related_companies,
            top_k=20
        )

        bank_reports = self.fetch_bank_reports()

        # Шаг 3: Feature Engineering и Ранжирование
        ranked_docs = self.ranker.rank_documents(
            documents=candidate_docs,
            company=company,
            bank_reports=bank_reports,
            top_k=top_n_insights
        )

        insights = []
        traces = []

        # Шаг 4: Агентная генерация для Top новостей
        for idx, doc in enumerate(ranked_docs, start=1):
            doc_id = doc.get("document_id")
            step_start = time.time()

            # Инструмент: поиск экспертизы Альфа-Банка
            bank_stance = self.bank_retriever.retrieve_relevant_bank_stance(
                news_title=doc.get("title", ""),
                news_text=doc.get("raw_text", ""),
                category=doc.get("category", "")
            )

            # Синтез и самопроверка
            insight_data, tokens, trace_meta = self.reasoner.generate_insight(
                company_context_str=company_context_str,
                company_profile=company,
                document=doc,
                bank_stance=bank_stance,
                ranking_features=doc.get("ranking_features")
            )

            step_elapsed = int((time.time() - step_start) * 1000)

            # Сохранение трассировки шага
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

            # Сохранение готового инсайта
            insight_id = self.save_insight_to_db(
                company_id=company_id,
                document_id=doc_id,
                insight_data=insight_data,
                relevance_score=doc.get("relevance_score", 0.0),
                ranking_features=doc.get("ranking_features", {}),
                model_used=trace_meta.get("model_used", "alfa-agent"),
                agent_trace_id=trace_id
            )

            insight_data["id"] = insight_id
            insight_data["document_id"] = doc_id
            insight_data["relevance_score"] = doc.get("relevance_score")
            insight_data["ranking_features"] = doc.get("ranking_features")
            insight_data["trace_id"] = trace_id
            insight_data["messages"] = []

            insights.append(insight_data)
            traces.append(trace_id)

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
