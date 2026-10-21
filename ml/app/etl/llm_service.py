"""
LLM Service for Document Enrichment and Entity Extraction.
Supports approved hackathon LLMs (Qwen3.6, GLM-5.3, Gemma 4, DeepSeek-V4.1)
with token accounting, strict JSON output, and offline fallback.
"""

import os
import re
import json
import logging
from typing import Dict, Any, Tuple

from ..pipeline.embedder import Embedder

logger = logging.getLogger("etl.llm")

# Список разрешенных моделей хакатона
ALLOWED_MODELS = [
    "Qwen3.6-35B-A3B",
    "GLM-5.3-Flash",
    "Gemma-4-26B-A4B",
    "DeepSeek-V4.1-Flash",
    "Qwen3-VL-30B-A3B-Instruct",
    "Kimi-K2.6"
]

DEFAULT_MODEL = os.environ.get("LLM_MODEL", "Qwen3.6-35B-A3B")
EMBEDDING_MODEL = os.environ.get("EMBEDDING_MODEL", "text-embedding-3-small")

embedder = Embedder(model_name=EMBEDDING_MODEL)


def load_prompt(filename: str = "prompt_analyze_doc.txt") -> str:
    """Загружает текст системного промпта из каталога prompts."""
    prompt_path = os.path.join(os.path.dirname(__file__), "prompts", filename)
    if not os.path.exists(prompt_path):
        prompt_path = os.path.join(os.path.dirname(__file__), filename)
    with open(prompt_path, "r", encoding="utf-8") as f:
        return f.read()


def extract_document_metadata(title: str, raw_text: str, model_name: str = DEFAULT_MODEL) -> Tuple[Dict[str, Any], int]:
    """
    Отправляет документ в LLM для извлечения фактов, ключевых слов, кодов ОКВЭД и сущностей.
    Возвращает (metadata_dict, tokens_consumed).
    """
    api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
    base_url = os.environ.get("LLM_BASE_URL")

    # Если API ключ настроен и не тестовый
    if api_key and not api_key.startswith("mock_"):
        try:
            from openai import OpenAI
            client = OpenAI(api_key=api_key, base_url=base_url)
            system_instruction = load_prompt("prompt_analyze_doc.txt")
            user_content = f"Заголовок: {title}\n\nТекст события:\n{raw_text[:4000]}"

            response = client.chat.completions.create(
                model=model_name,
                messages=[
                    {"role": "system", "content": system_instruction},
                    {"role": "user", "content": user_content}
                ],
                temperature=0.1,
                response_format={"type": "json_object"}
            )

            content = response.choices[0].message.content
            tokens_used = response.usage.total_tokens if response.usage else 500
            data = json.loads(content)
            return _normalize_metadata(data, title, raw_text), tokens_used
        except Exception as e:
            logger.warning(f"Ошибка вызова LLM ({e}), переключение на локальный резервный экстрактор.")

    # Локальный детерминированный экстрактор при отсутствии API или исчерпании лимита 500 руб
    return _offline_rule_based_extraction(title, raw_text), 0


def _normalize_metadata(data: Dict[str, Any], title: str, raw_text: str) -> Dict[str, Any]:
    """Гарантирует наличие всех обязательных полей и их типов."""
    return {
        "summary": data.get("summary") or title,
        "keywords": data.get("keywords") or ["бизнес", "экономика"],
        "category": data.get("category") or "Экономика",
        "okved_codes": data.get("okved_codes") or [],
        "entities": data.get("entities") or {"companies": [], "countries": [], "currencies": ["RUB"], "metrics": {}},
        "sentiment": data.get("sentiment") or "neutral",
        "urgency": int(data.get("urgency", 2)),
        "macro_signals": data.get("macro_signals") or {
            "rate_change": False,
            "supply_chain_disruption": False,
            "fx_fluctuation": False,
            "regulatory_change": False
        }
    }


def _offline_rule_based_extraction(title: str, raw_text: str) -> Dict[str, Any]:
    """
    Резервный лингвистический экстрактор на регулярных выражениях и словарях ОКВЭД.
    Обеспечивает 100% автономную работоспособность конвейера при обрыве сети.
    """
    text_lower = f"{title} {raw_text}".lower()

    # Определение ОКВЭД
    okved_codes = []
    if any(k in text_lower for k in ["компьютер", "ит", "программн", "периферийн", "сервер"]):
        okved_codes.append("46.51")
    if any(k in text_lower for k in ["логистик", "перевозк", "транспорт", "жд", "контейнер"]):
        okved_codes.append("52.29")
    if any(k in text_lower for k in ["металл", "сталь", "прокат", "чугун"]):
        okved_codes.append("24.10")
    if any(k in text_lower for k in ["зерн", "пшениц", "урожай", "растениевод"]):
        okved_codes.append("01.11")
    if any(k in text_lower for k in ["ритейл", "торговл", "розниц", "магазин"]):
        okved_codes.append("47.11")

    # Определение макросигналов
    has_rate = any(k in text_lower for k in ["ключевая ставка", "цб рф", "банк россии", "процентная ставка", "14%"])
    has_logistics = any(k in text_lower for k in ["тариф", "доставка", "контейнер", "задержк", "порт", "вэд"])
    has_fx = any(k in text_lower for k in ["юан", "доллар", "валют", "курс", "экспорт", "импорт"])
    has_reg = any(k in text_lower for k in ["пошлин", "минпромторг", "правительств", "налог", "субсиди"])

    category = "Макроэкономика"
    if "логистик" in text_lower or "перевозк" in text_lower:
        category = "Логистика и транспорт"
    elif "металл" in text_lower:
        category = "Металлургия"
    elif "агро" in text_lower or "урожай" in text_lower:
        category = "Агропромышленность"
    elif "ритейл" in text_lower or "отсрочк" in text_lower:
        category = "Ритейл и e-commerce"

    keywords = ["бизнес", "экономика", category.lower()]
    if has_rate:
        keywords.extend(["ключевая ставка", "кредитование"])
    if has_logistics:
        keywords.extend(["цепочки поставок", "логистика"])
    if has_fx:
        keywords.extend(["вэд", "валютные расчеты"])

    # Извлечение метрик
    metrics = {}
    pct_match = re.findall(r"(\d+[\.,]?\d*)\s*%", title + " " + raw_text)
    if pct_match:
        try:
            metrics["primary_rate"] = float(pct_match[0].replace(",", "."))
        except ValueError:
            pass

    return {
        "summary": raw_text[:250].strip() + ("..." if len(raw_text) > 250 else ""),
        "keywords": list(dict.fromkeys(keywords)),
        "category": category,
        "okved_codes": okved_codes,
        "entities": {
            "companies": re.findall(r'[«"]([А-Яа-яA-Za-z0-9_\-\s]{3,30})[»"]', raw_text)[:5],
            "countries": [c for c in ["Китай", "Турция", "РФ", "ОАЭ", "Индия"] if c.lower() in text_lower],
            "currencies": [cur for cur in ["RUB", "CNY", "USD", "EUR", "AED"] if cur.lower() in text_lower or (cur == "RUB" and "рубл" in text_lower)],
            "metrics": metrics
        },
        "sentiment": "negative" if any(w in text_lower for w in ["спад", "убыток", "штраф", "задержк", "ужесточ"]) else "positive" if any(w in text_lower for w in ["рост", "субсид", "льгот", "прибыль"]) else "neutral",
        "urgency": 4 if has_rate or has_logistics else 2,
        "macro_signals": {
            "rate_change": has_rate,
            "supply_chain_disruption": has_logistics,
            "fx_fluctuation": has_fx,
            "regulatory_change": has_reg
        }
    }


def generate_embedding(text: str) -> list:
    """Генерирует векторное представление размерности 1536."""
    return embedder.embed_text(text)
