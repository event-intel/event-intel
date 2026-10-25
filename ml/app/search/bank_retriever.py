"""
Agent Node: Alfa-Bank Macroeconomic Research Knowledge Retriever.
Queries official analytical research and expert stances of Alfa-Bank from the unified 'documents' table.
"""

import logging
from typing import List, Dict, Any, Optional

from ..database.connection import connection_lease, get_all_in_memory_documents, load_sql

logger = logging.getLogger("agent.bank_retriever")


class BankAnalyticsRetriever:
    """Извлекает позиции Центра макроэкономических исследований Альфа-Банка из единой таблицы documents."""

    def __init__(self, db_conn=None):
        self._conn = db_conn

    def retrieve_relevant_bank_stance(
        self,
        news_title: str,
        news_text: str,
        category: str = "",
        query_vector: Optional[List[float]] = None
    ) -> Optional[Dict[str, Any]]:
        """
        Ищет наиболее релевантную экспертизу Альфа-Банка по теме новости в единой таблице documents.
        """
        combined_text = f"{news_title} {news_text}".lower()

        # Поиск по ключевым словам и темам
        atype = "MACRO_KEY_RATE"
        if any(w in combined_text for w in ["ставка", "цб", "14%", "дкп"]):
            atype = "MACRO_KEY_RATE"
        elif any(w in combined_text for w in ["инфляци", "цены", "ипц"]):
            atype = "MACRO_INFLATION"
        elif any(w in combined_text for w in ["бонд", "облигац", "офз", "доходност"]):
            atype = "FIXED_INCOME_DEBT"
        elif any(w in combined_text for w in ["золот", "сталь", "металл", "commodities"]):
            atype = "COMMODITIES_METALS"
        elif any(w in combined_text for w in ["труд", "зарплат", "безработиц", "кадр", "потреблен"]):
            atype = "LABOR_CONSUMPTION"
        elif any(w in combined_text for w in ["ввп", "рост экономики", "инвестиц"]):
            atype = "GDP_MACRO_STAT"

        with connection_lease(self._conn) as conn:
            if conn is None:
                return self._retrieve_in_memory(atype)

            sql = load_sql("retrieve_bank_stance.sql")
            try:
                with conn.cursor() as cur:
                    cur.execute(sql, (atype, category or atype, news_title[:30] if news_title else atype))
                    row = cur.fetchone()
                    if row:
                        cols = [desc[0] for desc in cur.description]
                        return dict(zip(cols, row))
            except Exception as e:
                logger.warning("Ошибка поиска экспертизы банка: %s", e, exc_info=True)
                conn.rollback()
            return None

    @staticmethod
    def _retrieve_in_memory(atype: str) -> Optional[Dict[str, Any]]:
        """Find matching bank analytics when PostgreSQL is unavailable."""
        # Автономный поиск в памяти
        for doc in get_all_in_memory_documents():
            if doc.get("source_type") == "bank_analytics" and doc.get("analytics_type") == atype:
                return {
                    "id": doc.get("id"),
                    "report_title": doc.get("title"),
                    "bank_official_stance": doc.get("bank_official_stance"),
                    "macro_indicators": doc.get("macro_indicators", {}),
                    "recommended_banking_products": doc.get("recommended_banking_products", [])
                }
        return None
