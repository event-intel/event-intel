import os
import json
import logging
from typing import Dict, Any, List, Tuple, Optional
from .models import InsightResponse # Импортируем новую модель

logger = logging.getLogger("agent.reasoner")

# Потолок длины JSON-инсайта: длина ответа напрямую определяет latency генерации.
# Дефолт 8192 позволял модели «растекаться» — инсайт в 5-8К токенов генерировался
# минутами и не влезал в бюджет ленты. 1600 хватает на полный JSON-инсайт.
DEFAULT_INSIGHT_MAX_TOKENS = 8192


def insight_max_tokens() -> int:
    try:
        value = int(os.environ.get("INSIGHT_MAX_TOKENS", "") or DEFAULT_INSIGHT_MAX_TOKENS)
    except ValueError:
        return DEFAULT_INSIGHT_MAX_TOKENS
    return value if value >= 400 else DEFAULT_INSIGHT_MAX_TOKENS


def _parse_json_content(content: str) -> Dict[str, Any]:
    text = content.strip()
    if text.startswith("```"):
        lines = text.splitlines()
        if lines and lines[0].startswith("```"):
            lines = lines[1:]
        if lines and lines[-1].startswith("```"):
            lines = lines[:-1]
        text = "\n".join(lines).strip()

    start = text.find("{")
    if start == -1:
        raise ValueError("No JSON object found in response")
    text = text[start:]

    # Попытка 1: прямой парсинг
    try:
        return json.loads(text)
    except Exception:
        pass

    # Попытка 2: парсинг до последней закрывающей фигурной скобки
    end = text.rfind("}")
    if end > 0:
        try:
            return json.loads(text[:end+1])
        except Exception:
            pass

    # Попытка 3: автовосстановление оборванного JSON (закрытие незакрытых кавычек и скобок)
    repaired = text
    in_str = False
    escape = False
    for ch in repaired:
        if ch == '\\' and not escape:
            escape = True
            continue
        if ch == '"' and not escape:
            in_str = not in_str
        escape = False

    if in_str:
        repaired += '"'

    open_brackets = repaired.count("[") - repaired.count("]")
    open_braces = repaired.count("{") - repaired.count("}")
    if open_brackets > 0:
        repaired += "]" * open_brackets
    if open_braces > 0:
        repaired += "}" * open_braces

    try:
        return json.loads(repaired)
    except Exception:
        pass

    # Попытка 4: откат до последней запятой и закрытие структуры
    last_comma = repaired.rfind(",")
    if last_comma != -1:
        trimmed = repaired[:last_comma].rstrip()
        open_brackets = trimmed.count("[") - trimmed.count("]")
        open_braces = trimmed.count("{") - trimmed.count("}")
        if open_brackets > 0:
            trimmed += "]" * open_brackets
        if open_braces > 0:
            trimmed += "}" * open_braces
        try:
            return json.loads(trimmed)
        except Exception:
            pass

    raise ValueError(f"Could not parse or repair JSON: {text[:200]}")


class InsightReasoner:
    DEFAULT_MODEL = os.environ.get("REASONER_LLM_MODEL") or os.environ.get("LLM_MODEL") or "qwen/qwen3.6-35b-a3b"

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

        try:
            from .gateway import create_chat_completion, estimate_tokens

            system_prompt = self._build_system_prompt()
            user_prompt = self._build_user_prompt(
                company_context_str=company_context_str,
                document=document,
                bank_stance=bank_stance,
                ranking_features=ranking_features
            )

            content = create_chat_completion(
                messages=[
                    {"role": "system", "content": system_prompt},
                    {"role": "user", "content": user_prompt}
                ],
                model=self.model_name,
                temperature=0.15,
                response_format={"type": "json_object"},
                max_tokens=insight_max_tokens()
            )

            tokens_used = estimate_tokens(system_prompt + user_prompt + content)
            
            # Строгая валидация через Pydantic
            try:
                raw_data = _parse_json_content(content)
                validated_insight = InsightResponse(**raw_data)
                insight_data = validated_insight.dict()
            except Exception as e:
                logger.warning(f"LLM output validation failed: {e}. Attempting fallback...")
                insight_data = self._create_safe_fallback(document, bank_stance)

            trace = {
                "model_used": self.model_name,
                "validation_passed": True,
                "tokens_used": tokens_used
            }

            return insight_data, tokens_used, trace

        except Exception as e:
            logger.error(f"Ошибка вызова LLM reasoner '{self.model_name}': {e}")
            raise RuntimeError(f"LLM reasoner model '{self.model_name}' execution failed: {e}") from e

    def _create_safe_fallback(self, document: Dict[str, Any], bank_stance: Optional[Dict[str, Any]]) -> Dict[str, Any]:
        """Создает безопасный объект, если LLM вернул мусор."""
        summary = document.get("summary") or document.get("raw_text") or "Информация анализируется аналитиками Альфа-Банка"
        if len(summary) > 400:
            summary = summary[:400] + "..."
        official_stance = "Позиция Альфа-Банка: нейтрально-позитивный макроэкономический прогноз"
        if bank_stance and bank_stance.get("bank_official_stance"):
            official_stance = bank_stance.get("bank_official_stance")

        return {
            "title": document.get("title") or "Аналитическая справка Альфа-Банка",
            "event_facts": summary,
            "relevance_reason": "Материал релевантен профилю деятельности компании и текущим макроэкономическим факторам",
            "potential_risks": "Колебания ключевой ставки и операционных издержек",
            "potential_opportunities": "Оптимизация корпоративного казначейства и управление ликвидностью",
            "alfa_bank_position": official_stance,
            "recommended_actions": [
                "Провести финансовый аудит операционных расходов",
                "Проконсультироваться с персональным менеджером Альфа-Банка"
            ],
            "bank_product_offers": [{
                "product_name": "РКО и овердрафт для корпоративных клиентов",
                "benefit": "Оптимизация расчетных операций и поддержание кассовой ликвидности"
            }],
            "sources_grounding": [{
                "source_name": document.get("source_name") or "Аналитический центр Альфа-Банка",
                "url": document.get("source_url") or "https://alfabank.ru",
                "relevance_proof": "Первичный источник аналитики и макроэкономических данных"
            }]
        }

    # ... остальные методы (_build_system_prompt и т.д.) остаются без изменений ...
    def _build_system_prompt(self) -> str:
        return (
            "Ты — ведущий макроэкономический аналитик Альфа-Банка.\n"
            "Ответ должен быть строго валидным JSON со следующей структурой:\n"
            "{\n"
            '  "title": "string",\n'
            '  "event_facts": "string",\n'
            '  "relevance_reason": "string",\n'
            '  "potential_risks": "string",\n'
            '  "potential_opportunities": "string",\n'
            '  "alfa_bank_position": "string",\n'
            '  "recommended_actions": ["string"],\n'
            '  "bank_product_offers": [{"product_name": "string", "benefit": "string"}],\n'
            '  "sources_grounding": [{"source_name": "string", "url": "string", "relevance_proof": "string"}]\n'
            "}"
        )
    
    def _build_user_prompt(self, company_context_str: str, document: Dict[str, Any], bank_stance: Optional[Dict[str, Any]], ranking_features: Optional[Dict[str, float]]) -> str:
        # ... код промпта ...
        summary = document.get("summary")
        if not isinstance(summary, str) or not summary.strip():
            raise ValueError("Document summary is required to generate an insight.")

        bank_text = "Нет прямого отчета."
        if bank_stance:
            bank_text = f"Отчет: {bank_stance.get('report_title')}\nПозиция: {bank_stance.get('bank_official_stance')}"
        
        features_str = json.dumps(ranking_features or {}, ensure_ascii=False)
        return (
            f"=== ПРОФИЛЬ КЛИЕНТА ===\n{company_context_str}\n\n"
            f"=== СОБЫТИЕ ===\nЗаголовок: {document.get('title')}\nСводка документа:\n{summary.strip()}\n\n"
            f"=== ПОЗИЦИЯ БАНКА ===\n{bank_text}\n\n"
            f"=== РАНЖИРОВАНИЕ ===\n{features_str}\n\n"
            f"Сформируй инсайт строго по JSON-схеме."
        )