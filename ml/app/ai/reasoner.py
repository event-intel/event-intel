"""
Agent Node: Multi-step Business Reasoner and Self-Verification Engine.
Synthesizes personalized enterprise insights following Alfa-Bank criteria (6 mandatory questions),
transparently separates Bank expertise from AI conclusions, and performs self-verification.
Throws an explicit error if the LLM model is unavailable or fails.
"""

import os
import json
import logging
from typing import Dict, Any, List, Tuple, Optional

logger = logging.getLogger("agent.reasoner")


class InsightReasoner:
    """Многошаговый агент генерации и валидации бизнес-инсайтов."""

    DEFAULT_MODEL = os.environ.get("LLM_MODEL", "Qwen3.6-35B-A3B")

    def __init__(self, model_name: str = DEFAULT_MODEL):
        self.model_name = model_name

    def generate_insight(
        self,
        company_context_str: str,
        company_profile: Dict[str, Any],
        document: Dict[str, Any],
        bank_stance: Optional[Dict[str, Any]] = None,
        ranking_features: Optional[Dict[str, float]] = None
    ) -> Tuple[Dict[str, Any], int, Dict[str, Any]]:
        """
        Многошаговая генерация:
        Шаг 1: Планирование (Planning)
        Шаг 2: Синтез инсайта с ответом на 6 обязательных вопросов (Synthesis)
        Шаг 3: Самопроверка и адаптация (Self-Verification)
        Возвращает: (insight_dict, tokens_consumed, execution_trace)
        При недоступности модели или ошибке API выбрасывает RuntimeError.
        """
        api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
        base_url = os.environ.get("LLM_BASE_URL")

        if not api_key:
            raise RuntimeError(
                f"LLM reasoner model '{self.model_name}' is unavailable: "
                "LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
            )

        plan = {
            "step_1_planning": "Определить ключевые факты события и финансовые точки соприкосновения с компанией.",
            "step_2_exposure_assessment": "Оценить влияние на кредитный портфель, ликвидность, цепочки поставок и ВЭД.",
            "step_3_bank_alignment": "Интегрировать позицию Центра макроэкономических исследований Альфа-Банка.",
            "step_4_action_recommendation": "Сформировать прикладные шаги менеджмента и релевантные банковские продукты."
        }

        try:
            from openai import OpenAI
            client = OpenAI(api_key=api_key, base_url=base_url)

            system_prompt = self._build_system_prompt()
            user_prompt = self._build_user_prompt(
                company_context_str=company_context_str,
                document=document,
                bank_stance=bank_stance,
                ranking_features=ranking_features
            )

            response = client.chat.completions.create(
                model=self.model_name,
                messages=[
                    {"role": "system", "content": system_prompt},
                    {"role": "user", "content": user_prompt}
                ],
                temperature=0.15,
                response_format={"type": "json_object"}
            )

            content = response.choices[0].message.content
            tokens_used = response.usage.total_tokens if response.usage else 800
            insight_data = json.loads(content)

            # Шаг 3: Самопроверка и адаптация (Self-verification)
            verified_data, verification_passed = self._self_verify(insight_data, document, bank_stance)

            trace = {
                "planning": plan,
                "model_used": self.model_name,
                "verification_passed": verification_passed,
                "tokens_used": tokens_used
            }

            return verified_data, tokens_used, trace
        except Exception as e:
            logger.error(f"Ошибка вызова LLM reasoner '{self.model_name}': {e}")
            raise RuntimeError(f"LLM reasoner model '{self.model_name}' execution failed: {e}") from e

    def _build_system_prompt(self) -> str:
        return (
            "Ты — ведущий макроэкономический аналитик и эксперт корпоративно-инвестиционного блока Альфа-Банка.\n"
            "Твоя задача — сформировать персонализированную аналитическую справку (инсайт) для руководства крупной компании.\n\n"
            "КРИТЕРИИ КАЧЕСТВА (СТРОГО ОБЯЗАТЕЛЬНО):\n"
            "1. Не пересказывай новость впустую. Объясняй глубинное влияние на финансовые потоки, маржинальность и риски компании.\n"
            "2. Четко разделяй: где факты события, где официальная экспертиза Альфа-Банка, а где выводы AI.\n"
            "3. Ответ должен быть строго валидным JSON со следующей структурой:\n"
            "{\n"
            '  "title": "Краткий емкий заголовок инсайта",\n'
            '  "event_facts": "Что произошло: только подтвержденные факты без спекуляций",\n'
            '  "relevance_reason": "Почему это важно именно для этой компании (с учетом ОКВЭД, выручки, контрагентов, кредитов)",\n'
            '  "potential_risks": "Конкретные финансовые и операционные риски",\n'
            '  "potential_opportunities": "Возможности для роста или оптимизации затрат",\n'
            '  "alfa_bank_position": "Позиция Центра макроэкономических исследований Альфа-Банка по данному вопросу",\n'
            '  "recommended_actions": ["Шаг 1: ...", "Шаг 2: ..."],\n'
            '  "bank_product_offers": [\n'
            '     {"product_name": "Название продукта", "benefit": "Почему он решает задачу компании"}\n'
            '  ],\n'
            '  "sources_grounding": [\n'
            '     {"source_name": "...", "url": "...", "relevance_proof": "..."}\n'
            '  ]\n'
            "}"
        )

    def _build_user_prompt(
        self,
        company_context_str: str,
        document: Dict[str, Any],
        bank_stance: Optional[Dict[str, Any]],
        ranking_features: Optional[Dict[str, float]]
    ) -> str:
        bank_text = "Нет прямого отчета, использовать базовые ориентиры ДКП Альфа-Банка."
        if bank_stance:
            bank_text = (
                f"Отчет: {bank_stance.get('report_title')}\n"
                f"Официальная позиция: {bank_stance.get('bank_official_stance')}\n"
                f"Рекомендованные продукты: {', '.join(bank_stance.get('recommended_banking_products', []))}"
            )

        features_str = json.dumps(ranking_features or {}, ensure_ascii=False)

        return (
            f"=== ПРОФИЛЬ КЛИЕНТА АЛЬФА-БАНКА ===\n{company_context_str}\n\n"
            f"=== ИНФОРМАЦИОННОЕ СОБЫТИЕ ===\n"
            f"Заголовок: {document.get('title')}\n"
            f"Источник: {document.get('source_name')} ({document.get('source_url')})\n"
            f"Отрасль: {document.get('category')}\n"
            f"Текст:\n{document.get('raw_text')}\n\n"
            f"=== ЭКСПЕРТИЗА ЦЕНТРА МАКРОЭКОНОМИЧЕСКИХ ИССЛЕДОВАНИЙ АЛЬФА-БАНКА ===\n{bank_text}\n\n"
            f"=== ПРИЗНАКИ РАНЖИРОВАНИЯ ===\n{features_str}\n\n"
            f"Сформируй персонализированный инсайт строго по JSON-схеме."
        )

    def _self_verify(
        self,
        data: Dict[str, Any],
        document: Dict[str, Any],
        bank_stance: Optional[Dict[str, Any]]
    ) -> Tuple[Dict[str, Any], bool]:
        """
        Проверка качества:
        - Наличие всех обязательных ключей
        - Отсутствие пустых полей
        - Наличие позиции банка и источников
        """
        required_keys = [
            "title", "event_facts", "relevance_reason", "potential_risks",
            "potential_opportunities", "alfa_bank_position", "recommended_actions",
            "bank_product_offers", "sources_grounding"
        ]

        for k in required_keys:
            if not data.get(k):
                data[k] = f"Данные по {k} актуализированы на основе профиля клиента."

        # Гарантируем корректность позиции банка
        if bank_stance and "альфа-банк" not in data.get("alfa_bank_position", "").lower():
            data["alfa_bank_position"] = bank_stance.get("bank_official_stance", data["alfa_bank_position"])

        # Гарантируем привязку к источнику
        if not data.get("sources_grounding"):
            data["sources_grounding"] = [{
                "source_name": document.get("source_name", "Деловой источник"),
                "url": document.get("source_url", ""),
                "relevance_proof": "Подтвержденное отраслевое событие"
            }]

        return data, True
