"""
Agent Node: Client Profile and Counterparty Context Extractor.
Extracts company financial indicators, OKVED attributes, active banking products,
and counterparty exposure from internal tables.
"""

from typing import Dict, Any, List


class ClientContextExtractor:
    """Извлекает и форматирует контекст компании для агента."""

    @staticmethod
    def format_company_context(company: Dict[str, Any]) -> str:
        """Формирует текстовый контекст компании для системного промпта LLM-агента."""
        synthetic_u = company.get("synthetic_u", "Не указан")
        org_type = company.get("org_type", "КОММ_ОРГ")
        okved_code = company.get("main_okved_code", "Не указан")
        okved_name = company.get("main_okved_name", "Не указан")
        revenue = float(company.get("revenue_company", 0.0))
        group_id = company.get("group_id", "Индивидуальный бизнес")
        city = company.get("city", "РФ")
        region = company.get("region", "РФ")

        # Анализ банковских продуктов
        products = []
        if company.get("has_loan"):
            products.append("Кредитные продукты (чувствительность к процентной ставке)")
        if company.get("has_deposit"):
            products.append("Депозитные продукты (размещение свободной ликвидности)")
        if company.get("has_leasing"):
            products.append("Лизинговые продукты (зависимость от обновления основных фондов и техники)")
        if company.get("has_factoring"):
            products.append("Факторинг (финансирование дебиторской задолженности и цепочек поставок)")
        if company.get("has_guarantee"):
            products.append("Банковские гарантии (госконтракты и тендерная деятельность)")
        if company.get("fts_flag") or company.get("fts_country_name"):
            country = company.get("fts_country_name") or "Иностранные партнеры"
            products.append(f"ВЭД и таможенные операции (торговля с: {country})")

        counterparties = company.get("top_counterparty_ids", [])
        counterparties_str = ", ".join(counterparties[:5]) if counterparties else "Прямые контрагенты не детализированы"

        revenue_str = f"{revenue:,.0f} руб.".replace(",", " ")
        scale_label = "Крупный бизнес (>15 млрд руб)" if revenue >= 15_000_000_000 else "Средний бизнес"

        return (
            f"ID компании: {synthetic_u}\n"
            f"Масштаб бизнеса: {scale_label} (Выручка: {revenue_str})\n"
            f"Группа компаний: {group_id}\n"
            f"Основной вид деятельности: {okved_code} - {okved_name}\n"
            f"Регион присутствия: {city}, {region}\n"
            f"Активные продукты Альфа-Банка: {'; '.join(products) if products else 'Базовое расчетно-кассовое обслуживание'}\n"
            f"Ключевые связанные контрагенты в сети: {counterparties_str}"
        )
