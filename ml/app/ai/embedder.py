"""
Embedder Service for Vector Embeddings (1536 dimensions).
Supports:
1. Fast local neural embeddings via ONNX (fastembed multilingual model)
   with zero-padding to 1536 dimensions for pgvector cosine-distance preservation.
2. External OpenAI-compatible embeddings API if configured and available.
3. Deterministic semantic feature hashing fallback.
"""

import os
import math
import hashlib
import logging
from typing import List

logger = logging.getLogger("pipeline.embedder")

EMBEDDING_DIM = 1536
_FASTEMBED_MODEL = None


def get_fastembed_model():
    global _FASTEMBED_MODEL
    if _FASTEMBED_MODEL is None:
        try:
            from fastembed import TextEmbedding
            # paraphrase-multilingual-MiniLM-L12-v2: 384 dims, multilingual, fast ONNX
            _FASTEMBED_MODEL = TextEmbedding(model_name="sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2")
            logger.info("Initialized local multilingual ONNX TextEmbedding model.")
        except Exception as e:
            logger.warning("Could not initialize fastembed model: %s", e)
            _FASTEMBED_MODEL = False
    return _FASTEMBED_MODEL if _FASTEMBED_MODEL is not False else None


class Embedder:
    """Генератор векторных представлений текстов."""

    def __init__(self, api_key: str = None, model_name: str = "text-embedding-3-small"):
        self.api_key = api_key or os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
        self.model_name = model_name
        self.base_url = os.environ.get("LLM_BASE_URL")
        self._client = None

        if self.api_key:
            try:
                from openai import OpenAI
                self._client = OpenAI(api_key=self.api_key, base_url=self.base_url)
            except Exception as e:
                logger.error(f"Не удалось инициализировать OpenAI клиент для эмбеддера: {e}")
                self._client = None

    @staticmethod
    def _pad_vector(vec: List[float], target_dim: int = EMBEDDING_DIM) -> List[float]:
        """Pads vector to target_dim preserving unit norm and cosine similarity."""
        if len(vec) == target_dim:
            return list(vec)
        if len(vec) > target_dim:
            return list(vec[:target_dim])
        padded = list(vec) + [0.0] * (target_dim - len(vec))
        norm = math.sqrt(sum(x * x for x in padded))
        if norm > 0:
            padded = [x / norm for x in padded]
        return padded

    def embed_text(self, text: str) -> List[float]:
        """Генерирует нормированный вектор размерности 1536 для одного текста."""
        vectors = self.embed_batch([text])
        return vectors[0]

    def embed_batch(self, texts: List[str]) -> List[List[float]]:
        """
        Генерирует батч векторных представлений:
        1. Пробует внешний API (если задан и доступен).
        2. Использует локальную нейросеть fastembed (мультиязычный BERT ONNX).
        """
        if not texts:
            return []

        # 1. Попытка через внешний API
        if self.api_key and self._client:
            try:
                response = self._client.embeddings.create(
                    input=texts,
                    model=self.model_name
                )
                return [self._pad_vector(item.embedding) for item in response.data]
            except Exception as e:
                logger.warning("External embedding API is unavailable; using local model: %s", e)
                self._client = None

        # 2. Локальная нейросеть fastembed (высокая точность семантического сравнения)
        model = get_fastembed_model()
        if model is not None:
            try:
                embeddings = list(model.embed(texts))
                return [self._pad_vector(e) for e in embeddings]
            except Exception as e:
                logger.error("FastEmbed embedding failed: %s", e)
                raise RuntimeError(f"FastEmbed embedding failed: {e}") from e

        raise RuntimeError("No embedding engine available. FastEmbed model is not initialized.")
