"""
Agent Node: Alfa-Bank Macroeconomic Research Knowledge Retriever.
Queries the official analytical publications, forecasts, and expert stances of Alfa-Bank.
"""

import logging
from typing import List, Dict, Any, Optional

logger = logging.getLogger("agent.bank_retriever")


class BankAnalyticsRetriever:
    """Извлекает позиции Центра макроэкономических исследований Альфа-Банка."""

    def __init__(self, db_conn=None):
        self._conn = db_conn

    def set_connection(self, conn):
        self._conn = conn

    def retrieve_relevant_bank_stance(
        self,
        news_title: str,
        news_text: str,
        category: str = "",
        query_vector: Optional[List[float]] = None
    ) -> Optional[Dict[str, Any]]:
        """
        Ищет наиболее релевантный отчет Альфа-Банка по теме новости (ставка, инфляция, сырье и т.д.).
        """
        if not self._conn:
            return None

        combined_text = f"{news_title} {news_text}".lower()

        # Поиск по ключевым словам и темам
        topic_clause = "macro_strategy"
        if any(w in combined_text for w in ["ставка", "цб", "14%"]):
            topic_clause = "key_rate"
        elif any(w in combined_text for w in ["инфляци", "цены", "индекс потребительских"]):
            topic_clause = "inflation"
        elif any(w in combined_text for w in ["бонд", "облигац", "офз", "доходност"]):
            topic_clause = "bonds"
        elif any(w in combined_text for w in ["золот", "драгметалл"]):
            topic_clause = "commodities_gold"
        elif any(w in combined_text for w in ["нефть", "металл", "пшениц", "зерн", "commodities"]):
            topic_clause = "commodities_general"
        elif any(w in combined_text for w in ["труд", "зарплат", "безработиц", "кадр"]):
            topic_clause = "labor_market"
        elif any(w in combined_text for w in ["потреблен", "розниц", "ритейл", "спрос"]):
            topic_clause = "consumption"
        elif any(w in combined_text for w in ["ввп", "рост экономики"]):
            topic_clause = "gdp_growth"

        sql = """
        SELECT
            id,
            report_title,
            release_date,
            topic,
            macro_indicators,
            sector_outlook,
            bank_official_stance,
            recommended_banking_products,
            full_text
        FROM bank_analytics_reports
        WHERE topic = %s OR report_title ILIKE '%%' || %s || '%%'
        ORDER BY release_date DESC
        LIMIT 1;
        """

        try:
            with self._conn.cursor() as cur:
                cur.execute(sql, (topic_clause, category or topic_clause))
                row = cur.fetchone()
                if row:
                    columns = [desc[0] for desc in cur.description]
                    return dict(zip(columns, row))
        except Exception as e:
            logger.warning(f"Ошибка при поиске аналитики Альфа-Банка: {e}")
            if self._conn:
                self._conn.rollback()

        return None
