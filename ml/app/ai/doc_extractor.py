"""
LLM Service for Unified Document Extraction and Knowledge Enrichment.
Supports approved hackathon LLMs (Qwen3.6, GLM-5.3, Gemma 4, DeepSeek-V4.1)
with token accounting and strict JSON output according to the unified documents schema.
Raises an explicit error whenever the model or API key is unavailable.
"""

import os
import json
import logging
from typing import Dict, Any, Tuple, Optional, List

from .embedder import Embedder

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


def extract_unified_document(
    title: str,
    raw_text: str,
    source_type: str = "news",
    source_name: str = "",
    file_type: str = "txt",
    source_url: str = "",
    model_name: str = DEFAULT_MODEL
) -> Tuple[Dict[str, Any], int]:
    """
    Отправляет входящий сырой текст (.txt, .pdf, .html) в LLM для структурирования
    по единой унифицированной схеме таблицы 'documents'.
    Возвращает (unified_dict, tokens_consumed).
    При недоступности модели или ошибке API выбрасывает исключение RuntimeError.
    """
    api_key = os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
    base_url = os.environ.get("LLM_BASE_URL")

    if not api_key:
        raise RuntimeError(
            f"LLM model '{model_name}' is unavailable: "
            "LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
        )

    try:
        from openai import OpenAI
        client = OpenAI(api_key=api_key, base_url=base_url)
        system_instruction = load_prompt("prompt_analyze_doc.txt")
        user_content = (
            f"Тип файла: {file_type}\n"
            f"Исходный заголовок: {title}\n"
            f"Источник: {source_name or source_type}\n\n"
            f"Текст документа:\n{raw_text[:4500]}"
        )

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
        normalized = _normalize_unified_schema(data, title, raw_text, source_type, source_name, file_type, source_url)
        return normalized, tokens_used
    except Exception as e:
        logger.error(f"Ошибка вызова LLM '{model_name}': {e}")
        raise RuntimeError(f"LLM model '{model_name}' execution failed: {e}") from e


def _normalize_unified_schema(
    data: Dict[str, Any],
    title: str,
    raw_text: str,
    source_type: str,
    source_name: str,
    file_type: str,
    source_url: str
) -> Dict[str, Any]:
    """Гарантирует строгое соответствие контракту единой таблицы documents."""
    doc_title = data.get("title") or title
    summary = data.get("summary") or raw_text[:350]

    # Определяем источник
    s_name = data.get("source_name") or source_name
    if not s_name:
        s_name = "Центр макроэкономического анализа Альфа-Банка" if source_type == "bank_analytics" else "Деловые новости"

    return {
        "title": doc_title.strip(),
        "summary": summary.strip(),
        "source_type": data.get("source_type") or source_type,
        "source_name": s_name,
        "source_url": source_url,
        "file_type": file_type,
        "category": data.get("category") or "Макроэкономика",
        "analytics_type": data.get("analytics_type") or "MACRO_KEY_RATE",
        "okved_codes": data.get("okved_codes") or ["46.72"],
        "entities": data.get("entities") or {"companies": [], "countries": ["РФ"], "currencies": ["RUB"]},
        "macro_indicators": data.get("macro_indicators") or {},
        "bank_official_stance": data.get("bank_official_stance") or "Альфа-Банк рекомендует регулярный мониторинг структуры фондирования и хеджирование процентных рисков.",
        "recommended_banking_products": data.get("recommended_banking_products") or ["WORKING_CAPITAL_CREDIT", "RKO_CASH_MANAGEMENT"],
        "sentiment": data.get("sentiment") or "neutral",
        "urgency": int(data.get("urgency", 2)),
        "keywords": data.get("keywords") or ["бизнес", "экономика", "банки"]
    }


def generate_embedding(text: str) -> List[float]:
    """Генерирует векторное представление размерности 1536 через активную модель эмбеддингов."""
    return embedder.embed_text(text)
