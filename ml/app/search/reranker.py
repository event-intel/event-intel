"""
Feature Engineering and Ranking Engine for Corporate Client Personalization.
Computes multi-dimensional business feature vectors (OKVED affinity, counterparty exposure,
banking product sensitivity, financial scale, recency, and Alfa-Bank synergy)
to produce an explainable composite relevance score.
"""

import math
from datetime import datetime, timezone
from typing import List, Dict, Any, Tuple


class FeatureRanker:
    """
    Ранжировщик бизнес-новостей на основе feature engineering.
    Рассчитывает релевантность новости конкретному профилю корпоративного клиента.
    """

    # Веса признаков в композитной линейной модели ранжирования
    FEATURE_WEIGHTS = {
        "semantic_similarity": 0.20,
        "okved_affinity": 0.25,
        "counterparty_exposure": 0.20,
        "product_sensitivity": 0.15,
        "bank_synergy": 0.10,
        "recency": 0.05,
        "urgency": 0.05
    }

    def __init__(self, weights: Dict[str, float] = None):
        self.weights = weights or self.FEATURE_WEIGHTS

    def compute_features(
        self,
        document: Dict[str, Any],
        company: Dict[str, Any],
        bank_reports: List[Dict[str, Any]] = None
    ) -> Dict[str, float]:
        """
        Вычисляет 7 признаков релевантности для пары (документ, компания).
        """
        # 1. Семантическое сходство
        f_semantic = float(document.get("vector_similarity", 0.0))

        # 2. Отраслевое соответствие (ОКВЭД)
        company_okved = company.get("main_okved_code", "")
        company_prefix = company_okved.split(".")[0] if company_okved else ""
        doc_okveds = document.get("okved_codes") or []
        doc_category = (document.get("category") or "").lower()

        f_okved = 0.1
        if company_okved and company_okved in doc_okveds:
            f_okved = 1.0
        elif company_prefix and any(code.startswith(company_prefix) for code in doc_okveds):
            f_okved = 0.75
        elif any(term in doc_category for term in ["макро", "финанс", "налог", "ставка"]):
            f_okved = 0.40

        # 3. Графовая экспозиция контрагентов и группы компаний
        f_counterparty = float(document.get("graph_score", 0.0))
        doc_okveds = document.get("okved_codes") or []
        related_okveds = company.get("related_okveds") or []

        # а) Пересечение по отраслям компаний графа связей (контрагенты и группа)
        if any(code in doc_okveds for code in related_okveds):
            f_counterparty = max(f_counterparty, 0.90)
        elif any(any(code.startswith(ro[:2]) for code in doc_okveds) for ro in related_okveds if len(ro) >= 2):
            f_counterparty = max(f_counterparty, 0.75)

        # б) Упоминание связанных отраслевых наименований в тексте
        doc_text = (document.get("title", "") + " " + document.get("summary", "") + " " + (document.get("raw_text") or "")).lower()
        related_names = [n.lower() for n in company.get("related_names", []) if len(n) > 3]
        if any(name in doc_text for name in related_names):
            f_counterparty = max(f_counterparty, 0.95)

        # в) Совпадение по контрагентам в сущностях
        entities = document.get("entities") or {}
        doc_companies = [c.lower() for c in entities.get("companies", [])]
        top_counterparties = [str(cp).lower() for cp in (company.get("top_counterparty_ids") or [])]
        if any(cp in doc_companies for cp in top_counterparties):
            f_counterparty = 1.0

        f_counterparty = min(1.0, max(0.0, f_counterparty))

        # 4. Чувствительность банковских продуктов клиента (Product Sensitivity Matrix)
        f_product = 0.0
        doc_signals = entities.get("metrics") or {}
        doc_lower = (document.get("title", "") + " " + document.get("raw_text", "")).lower()

        is_rate_sensitive = any(w in doc_lower for w in ["ставка", "цб", "процент", "кредит", "депозит"])
        is_fx_sensitive = any(w in doc_lower for w in ["таможн", "пошлин", "вэд", "юан", "валют", "граница", "импорт", "экспорт"])
        is_liquidity_sensitive = any(w in doc_lower for w in ["отсрочк", "дебиторк", "факторинг", "кассов", "неплатеж"])
        is_equipment_sensitive = any(w in doc_lower for w in ["оборудован", "лизинг", "техник", "тягач", "судн"])

        if is_rate_sensitive and company.get("has_loan"):
            f_product += 0.35
        if is_rate_sensitive and company.get("has_deposit"):
            f_product += 0.25
        if is_fx_sensitive and (company.get("fts_flag") or company.get("fts_country_name")):
            f_product += 0.40
        if is_liquidity_sensitive and company.get("has_factoring"):
            f_product += 0.30
        if is_equipment_sensitive and company.get("has_leasing"):
            f_product += 0.30

        f_product = min(1.0, f_product)

        # 5. Синергия с экспертизой Альфа-Банка
        f_bank_synergy = 0.0
        if document.get("source_type") in ("bank_analytics", "macro_report"):
            f_bank_synergy = 0.90
        elif bank_reports:
            # Проверяем, есть ли аналитический отчет банка по сходной теме
            for report in bank_reports:
                topic = report.get("topic", "")
                if topic in doc_lower or report.get("report_title", "").lower() in doc_lower:
                    f_bank_synergy = 0.75
                    break

        # 6. Временное затухание (Recency decay)
        f_recency = 0.5
        pub_at = document.get("published_at")
        if pub_at:
            try:
                if isinstance(pub_at, str):
                    pub_dt = datetime.fromisoformat(pub_at.replace("Z", "+00:00"))
                else:
                    pub_dt = pub_at
                now = datetime.now(timezone.utc)
                delta_days = (now - pub_dt).total_seconds() / 86400.0
                f_recency = math.exp(-max(0.0, delta_days) / 14.0)
            except Exception:
                pass

        # 7. Срочность события (Urgency)
        urgency_raw = document.get("urgency", 2)
        f_urgency = min(1.0, max(0.2, urgency_raw / 5.0))

        return {
            "semantic_similarity": round(f_semantic, 4),
            "okved_affinity": round(f_okved, 4),
            "counterparty_exposure": round(f_counterparty, 4),
            "product_sensitivity": round(f_product, 4),
            "bank_synergy": round(f_bank_synergy, 4),
            "recency": round(f_recency, 4),
            "urgency": round(f_urgency, 4)
        }

    def rank_documents(
        self,
        documents: List[Dict[str, Any]],
        company: Dict[str, Any],
        bank_reports: List[Dict[str, Any]] = None,
        top_k: int = 5
    ) -> List[Dict[str, Any]]:
        """
        Ранжирует список документов кандидатов, рассчитывает итоговый балл релевантности
        и возвращает отсортированный список Top-K документов с детальной разбивкой признаков.
        """
        scored_docs = []

        for doc in documents:
            features = self.compute_features(doc, company, bank_reports)

            # Вычисление взвешенного композитного балла
            total_score = sum(features[name] * self.weights.get(name, 0.0) for name in features)

            # Дополнительный мультипликатор для крупных компаний (>15 млрд руб)
            revenue = float(company.get("revenue_company", 0.0))
            if revenue >= 15_000_000_000 and (features["product_sensitivity"] > 0.3 or features["counterparty_exposure"] > 0.3):
                total_score *= 1.15

            doc_with_rank = dict(doc)
            doc_with_rank["ranking_features"] = features
            doc_with_rank["relevance_score"] = round(total_score, 4)
            scored_docs.append(doc_with_rank)

        # Сортировка по убыванию релевантности
        scored_docs.sort(key=lambda d: d["relevance_score"], reverse=True)
        return scored_docs[:top_k]
