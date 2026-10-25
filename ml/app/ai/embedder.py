"""Generate 1536-dimensional embeddings with the configured OpenAI-compatible API."""

import logging
import os
from typing import List, Optional

logger = logging.getLogger("pipeline.embedder")

EMBEDDING_DIM = 1536
EMBEDDING_MODEL = "text-embedding-3-small"


class Embedder:
    """Generate vectors in the single configured embedding space."""

    def __init__(
        self,
        api_key: Optional[str] = None,
        model_name: str = EMBEDDING_MODEL
    ):
        if model_name != EMBEDDING_MODEL:
            raise ValueError(
                f"Only {EMBEDDING_MODEL} is supported; changing models requires a separate embedding space."
            )

        self.api_key = api_key or os.environ.get("LLM_API_KEY") or os.environ.get("OPENAI_API_KEY")
        self.model_name = model_name
        self.base_url = os.environ.get("LLM_BASE_URL")
        self._client = None
        self._client_initialization_error: Optional[Exception] = None

        if self.api_key:
            try:
                from openai import OpenAI
                self._client = OpenAI(api_key=self.api_key, base_url=self.base_url)
            except Exception as e:
                self._client_initialization_error = e
                logger.exception("Could not initialize the embeddings API client.")

    def embed_text(self, text: str) -> List[float]:
        """Generate one 1536-dimensional vector."""
        vectors = self.embed_batch([text])
        return vectors[0]

    def embed_batch(self, texts: List[str]) -> List[List[float]]:
        """Generate a batch using only the configured external embeddings API."""
        if not texts:
            return []
        if not self.api_key:
            raise RuntimeError(
                "Embedding API credentials are required; set LLM_API_KEY or OPENAI_API_KEY."
            )
        if self._client is None:
            raise RuntimeError(
                f"Could not initialize the embeddings API client for {self.model_name}."
            ) from self._client_initialization_error

        try:
            response = self._client.embeddings.create(
                input=texts,
                model=self.model_name
            )
        except Exception as e:
            logger.error("Embedding API request failed for %s: %s", self.model_name, e)
            raise RuntimeError(
                f"Embedding API request failed for {self.model_name}."
            ) from e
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

        if len(response.data) != len(texts):
            raise RuntimeError(
                f"Embedding API returned {len(response.data)} vectors for {len(texts)} inputs."
            )

        vectors = []
        for item in response.data:
            if len(item.embedding) != EMBEDDING_DIM:
                raise RuntimeError(
                    f"Embedding API returned {len(item.embedding)} dimensions; "
                    f"{self.model_name} must return {EMBEDDING_DIM}."
                )
            vectors.append(list(item.embedding))

        return vectors
