"""
Embedder Service for Vector Embeddings (1536 dimensions).
Generates embeddings using the specified embedding model via API.
Throws an explicit error if the model or API is unavailable.
"""

import os
import logging
from typing import List

logger = logging.getLogger("pipeline.embedder")

EMBEDDING_DIM = 1536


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

    def embed_text(self, text: str) -> List[float]:
        """Генерирует нормированный вектор размерности 1536 для одного текста."""
        vectors = self.embed_batch([text])
        return vectors[0]

    def embed_batch(self, texts: List[str]) -> List[List[float]]:
        """
        Генерирует батч векторных представлений.
        Если модель недоступна или произошла ошибка — выбрасывает исключение RuntimeError.
        """
        if not texts:
            return []

        if not self.api_key or not self._client:
            raise RuntimeError(
                f"Embedding model '{self.model_name}' is unavailable: "
                "LLM_API_KEY or OPENAI_API_KEY environment variable is not configured."
            )

        try:
            response = self._client.embeddings.create(
                input=texts,
                model=self.model_name
            )
            return [item.embedding for item in response.data]
        except Exception as e:
            logger.error(f"Ошибка вызова модели эмбеддингов '{self.model_name}': {e}")
            raise RuntimeError(f"Embedding model '{self.model_name}' execution failed: {e}") from e
