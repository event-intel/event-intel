"""
Text preprocessing, normalization, deduplication, and chunking for ETL pipeline.
"""

import re
import hashlib
from typing import List, Dict, Any


def clean_text(text: str) -> str:
    """Очищает текст от HTML-тегов, системных артефактов и нормализует пробелы."""
    if not text:
        return ""
    # Удаление HTML тегов
    text = re.sub(r"<[^>]+>", " ", text)
    # Удаление служебных ссылок
    text = re.sub(r"http\S+", "", text)
    # Нормализация кавычек и дефисов
    text = text.replace("«", '"').replace("»", '"').replace("“", '"').replace("”", '"')
    text = text.replace("—", "-").replace("–", "-")
    # Удаление повторяющихся спецсимволов и пустых строк
    text = re.sub(r"[ \t]+", " ", text)
    text = re.sub(r"\n\s*\n+", "\n\n", text)
    return text.strip()


def compute_content_hash(title: str, text: str) -> str:
    """Генерирует уникальный дедупликационный SHA-256 хеш содержимого."""
    normalized_content = f"{title.strip().lower()}:::{clean_text(text).lower()}"
    return hashlib.sha256(normalized_content.encode("utf-8")).hexdigest()


def chunk_text(
    text: str,
    max_chunk_chars: int = 1200,
    overlap_chars: int = 150
) -> List[Dict[str, Any]]:
    """
    Разбивает длинный текст или аналитический отчет на семантические фрагменты (чанки)
    с сохранением границ предложений и перекрытием.
    """
    cleaned = clean_text(text)
    if not cleaned:
        return []

    if len(cleaned) <= max_chunk_chars:
        return [{
            "chunk_index": 0,
            "chunk_text": cleaned,
            "char_count": len(cleaned)
        }]

    # Разбивка на предложения
    sentence_delimiters = re.compile(r"(?<=[.!?…])\s+")
    sentences = sentence_delimiters.split(cleaned)

    chunks = []
    current_sentences: List[str] = []
    current_length = 0
    chunk_index = 0

    for sentence in sentences:
        s_len = len(sentence)
        if current_length + s_len > max_chunk_chars and current_sentences:
            chunk_content = " ".join(current_sentences).strip()
            chunks.append({
                "chunk_index": chunk_index,
                "chunk_text": chunk_content,
                "char_count": len(chunk_content)
            })
            chunk_index += 1

            # Оставляем перекрытие из последних предложений
            overlap_sentences: List[str] = []
            overlap_len = 0
            for prev_s in reversed(current_sentences):
                if overlap_len + len(prev_s) <= overlap_chars:
                    overlap_sentences.insert(0, prev_s)
                    overlap_len += len(prev_s)
                else:
                    break

            current_sentences = overlap_sentences
            current_length = sum(len(s) for s in current_sentences)

        current_sentences.append(sentence)
        current_length += s_len

    if current_sentences:
        chunk_content = " ".join(current_sentences).strip()
        chunks.append({
            "chunk_index": chunk_index,
            "chunk_text": chunk_content,
            "char_count": len(chunk_content)
        })

    return chunks


def compute_jaccard_similarity(text1: str, text2: str) -> float:
    """Вычисляет коэффициент Жаккара по токенам для быстрой дедупликации дублирующихся новостей."""
    tokens1 = set(re.findall(r"\w{4,}", text1.lower()))
    tokens2 = set(re.findall(r"\w{4,}", text2.lower()))
    if not tokens1 or not tokens2:
        return 0.0
    intersection = tokens1.intersection(tokens2)
    union = tokens1.union(tokens2)
    return len(intersection) / len(union)
